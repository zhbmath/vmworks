package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zhbmath/vmworks/internal/protocol"
)

const maxVMsPerNode = 500

func hasBinary(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// collectHost 采集主机信息；platform 是启动时探测到的虚拟化平台（pve / libvirt / none）。
func collectHost(version, platform string) protocol.HostInfo {
	hn, _ := os.Hostname()
	h := protocol.HostInfo{
		Hostname:     hn,
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		CPUCores:     runtime.NumCPU(),
		AgentVersion: version,
		Kernel:       kernelVersion(),
		MemTotalMB:   memTotalMB(),
		Platform:     platform,
	}
	total, free := diskUsage("/var/lib/libvirt")
	if platform == platformPVE {
		total, free = diskUsage("/var/lib/vz")
	}
	if total == 0 {
		total, free = diskUsage("/")
	}
	h.DiskTotalGB, h.DiskFreeGB = total, free
	h.UptimeSec, h.Load1 = loadInfo()
	h.Libvirt = hasBinary("virsh")
	if _, err := os.Stat("/dev/kvm"); err == nil {
		h.KVM = true
	}
	return h
}

// collectHeartbeat 采集心跳数据。
func collectHeartbeat(platform string) protocol.Heartbeat {
	dir := "/var/lib/libvirt"
	if platform == platformPVE {
		dir = "/var/lib/vz"
	}
	_, free := diskUsage(dir)
	if free == 0 {
		_, free = diskUsage("/")
	}
	_, load1 := loadInfo()
	return protocol.Heartbeat{
		TS:         time.Now().Unix(),
		Load1:      load1,
		MemUsedMB:  memUsedMB(),
		MemTotalMB: memTotalMB(),
		DiskFreeGB: free,
		VMsRunning: runningVMCount(platform),
	}
}

// collectInventory 采集完整清单。PVE 节点走 qm 工具栈，其余沿用 libvirt / virsh。
func collectInventory(ctx context.Context, platform, version string) protocol.Inventory {
	host := collectHost(version, platform)
	inv := protocol.Inventory{TS: time.Now().Unix(), Host: host, Hypervisor: platform}
	switch platform {
	case platformPVE:
		vms, err := listPVEVMs(ctx)
		if err != nil {
			inv.Hypervisor = "error"
			inv.Error = err.Error()
		} else {
			inv.VMs = vms
		}
	case platformLibvirt:
		vms, err := listVMs(ctx)
		if err != nil {
			inv.Hypervisor = "error"
			inv.Error = err.Error()
		} else {
			inv.VMs = vms
		}
	}
	// 网络与存储即使在虚拟化平台不可用时也照常探测（纯内核网桥 / 本地目录 / LVM / NFS）
	inv.Ifaces = collectIfaces(ctx, vmNetOwner(ctx, inv.VMs))
	inv.Bridges = collectBridges(ctx, inv.VMs, inv.Ifaces)
	// PVE 的存储由 pvesm 管理；采集失败时退回通用探测
	if platform == platformPVE {
		inv.Pools = pvePools(ctx)
	}
	if len(inv.Pools) == 0 {
		inv.Pools = append(stdPools(ctx), collectPools(ctx)...)
	}
	// 可直通设备：PCI（显卡等）与 USB，供前端「添加硬件」挑选
	inv.PCIDevices = collectPCIDevices(ctx)
	inv.USBDevices = collectUSBDevices(ctx)
	return inv
}

// listVMs 通过 virsh 列出全部虚拟机。
func listVMs(parent context.Context) ([]protocol.VM, error) {
	ctx, cancel := context.WithTimeout(parent, 60*time.Second)
	defer cancel()

	out, err := runVirsh(ctx, "list", "--all", "--name")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(out, "\n") {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		names = append(names, name)
		if len(names) >= maxVMsPerNode {
			break
		}
	}

	vms := make([]protocol.VM, len(names))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Add(1)
		go func(i int, name string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			vms[i] = vmDetail(ctx, name)
		}(i, name)
	}
	wg.Wait()

	// 去掉采集失败的条目（名字保留，便于前端展示）。
	live := make([]protocol.VM, 0, len(vms))
	for _, v := range vms {
		if v.Name != "" {
			live = append(live, v)
		}
	}
	return live, nil
}

func vmDetail(ctx context.Context, name string) protocol.VM {
	v := protocol.VM{Name: name}
	info, err := runVirsh(ctx, "dominfo", name)
	if err != nil {
		return v
	}
	kv := parseKV(info)
	v.UUID = kv["UUID"]
	v.State = kv["State"]
	if n, err := strconv.Atoi(kv["CPU(s)"]); err == nil {
		v.VCPUs = n
	}
	mem := kv["Max memory"]
	if mem == "" {
		mem = kv["Used memory"]
	}
	if mb := parseKiBToMB(mem); mb > 0 {
		v.MemoryMB = mb
	}
	v.Autostart = strings.EqualFold(kv["Autostart"], "enable")
	if d := domainXMLOf(ctx, name); d != nil {
		v.Disks = d.disks()
		if len(v.Disks) > 32 {
			v.Disks = v.Disks[:32]
		}
		v.Networks = d.networks()
		v.QGA = d.hasQGA()
		v.VNCPort = vncPortFromXML(d)
		v.HostDevs = resolveHostDevs(ctx, d.hostdevs())
	}
	// qga 已配置且虚机在运行时，先 ping 判断 agent 是否真的在运行，再顺带探测系统名称与版本
	if v.QGA && strings.HasPrefix(strings.ToLower(v.State), "running") {
		if qgaPing(ctx, name, 2*time.Second) {
			v.QGARunning = true
			if info, _ := qgaOSInfo(ctx, name, 3*time.Second); info != "" {
				v.OS = info
			}
			// guest-info 顺带拿到 guest 内 qemu-guest-agent 的版本，供控制台展示
			v.QGAVersion = qgaVersion(ctx, name, 3*time.Second)
		}
	}
	if v.VNCPort <= 0 {
		v.VNCPort = vmVNCPort(ctx, name)
	}
	v.IP = vmIP(ctx, name)
	return v
}

// vncPortFromXML 从 dumpxml 的 graphics 里取 VNC 端口（autoport 时为 -1）。
func vncPortFromXML(d *domainXML) int {
	for _, g := range d.Graphics {
		if strings.EqualFold(g.Type, "vnc") && g.Port > 0 {
			if g.Port < 5900 {
				return g.Port + 5900
			}
			return g.Port
		}
	}
	return 0
}

func vmIP(ctx context.Context, name string) string {
	iface, err := runVirsh(ctx, "domifaddr", name)
	if err == nil {
		if ip := firstIPv4(iface); ip != "" {
			return ip
		}
	}
	iface, err = runVirsh(ctx, "domifaddr", name, "--source", "arp")
	if err != nil {
		return ""
	}
	return firstIPv4(iface)
}

func vmVNCPort(ctx context.Context, name string) int {
	out, err := runVirsh(ctx, "domdisplay", "--type", "vnc", name)
	if err != nil {
		return 0
	}
	out = strings.TrimSpace(out)
	idx := strings.LastIndex(out, ":")
	if idx < 0 {
		return 0
	}
	p, err := strconv.Atoi(strings.TrimSpace(out[idx+1:]))
	if err != nil {
		return 0
	}
	// libvirt 有时返回的是显示号（如 :1），换算成 TCP 端口 5901
	if p > 0 && p < 5900 {
		p += 5900
	}
	return p
}

func vmState(ctx context.Context, name string) string {
	info, err := runVirsh(ctx, "dominfo", name)
	if err != nil {
		return ""
	}
	return parseKV(info)["State"]
}

func runningVMCount(platform string) int {
	if platform == platformPVE {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		return pveRunningCount(ctx)
	}
	if !hasBinary("virsh") {
		return 0
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, err := runVirsh(ctx, "list", "--name", "--state-running")
	if err != nil {
		return 0
	}
	n := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

func runVirsh(ctx context.Context, args ...string) (string, error) {
	full := append([]string{"-c", "qemu:///system"}, args...)
	cmd := exec.CommandContext(ctx, "virsh", full...)
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if ok := asExitError(err, &ee); ok {
			msg := strings.TrimSpace(string(ee.Stderr))
			if msg != "" {
				return strings.TrimSpace(string(out)), fmt.Errorf("virsh %s: %s", args[0], msg)
			}
		}
		return strings.TrimSpace(string(out)), fmt.Errorf("virsh %s: %w", args[0], err)
	}
	return string(out), nil
}

func parseKV(text string) map[string]string {
	kv := make(map[string]string, 16)
	for _, line := range strings.Split(text, "\n") {
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if key != "" && val != "" {
			kv[key] = val
		}
	}
	return kv
}

func parseKiBToMB(v string) int64 {
	fields := strings.Fields(v)
	if len(fields) == 0 {
		return 0
	}
	n, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return 0
	}
	unit := ""
	if len(fields) > 1 {
		unit = strings.ToLower(fields[1])
	}
	switch {
	case strings.HasPrefix(unit, "k"):
		return n / 1024
	case strings.HasPrefix(unit, "m"):
		return n
	case strings.HasPrefix(unit, "g"):
		return n * 1024
	default:
		return n / (1024 * 1024)
	}
}

func firstIPv4(text string) string {
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		for _, f := range fields {
			if strings.Contains(f, "/") && strings.Count(f, ".") == 3 {
				ip := f[:strings.Index(f, "/")]
				if strings.HasPrefix(ip, "127.") {
					continue
				}
				return ip
			}
		}
	}
	return ""
}
