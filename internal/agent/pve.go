package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zhbmath/vmworks/internal/protocol"
)

/* ---------------- PVE（Proxmox VE）纳管 ---------------- */

// pveVM 是 `qm list` 一行解析出的概要。
type pveVM struct {
	VMID   int
	Name   string
	Status string
	MemMB  int64
	BootGB float64
}

// runPVE 执行一条 PVE 命令行工具（qm / pvesm 等）。
func runPVE(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			msg := strings.TrimSpace(string(ee.Stderr))
			if msg != "" {
				return strings.TrimSpace(string(out)), fmt.Errorf("%s %s: %s", name, args[0], msg)
			}
		}
		return strings.TrimSpace(string(out)), fmt.Errorf("%s %s: %w", name, args[0], err)
	}
	return string(out), nil
}

// listPVEVMs 用 qm 列出 PVE 上的全部虚机，并逐台补全配置细节。
func listPVEVMs(parent context.Context) ([]protocol.VM, error) {
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()

	out, err := runPVE(ctx, "qm", "list")
	if err != nil {
		return nil, err
	}
	list := parseQMList(out)
	if len(list) > maxVMsPerNode {
		list = list[:maxVMsPerNode]
	}
	vms := make([]protocol.VM, len(list))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, item := range list {
		wg.Add(1)
		go func(i int, item pveVM) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			vms[i] = pveVMDetail(ctx, item)
		}(i, item)
	}
	wg.Wait()
	return vms, nil
}

// pveVMDetail 读取单台虚机的配置与运行态信息。
func pveVMDetail(ctx context.Context, item pveVM) protocol.VM {
	cfg := map[string]string{}
	if out, err := runPVE(ctx, "qm", "config", strconv.Itoa(item.VMID)); err == nil {
		cfg = parseQMConfig(out)
	}
	v := pveVMFromConfig(item.VMID, item.Status, cfg)
	if v.MemoryMB == 0 && item.MemMB > 0 {
		v.MemoryMB = item.MemMB
	}
	if strings.EqualFold(v.State, "running") {
		if v.QGA && pveAgentPing(ctx, item.VMID) {
			v.QGARunning = true
			if info, _ := pveAgentOSInfo(ctx, item.VMID); info != "" {
				v.OS = info
			}
			v.QGAVersion = pveAgentVersion(ctx, item.VMID)
		}
		if v.IP == "" && v.QGA {
			v.IP = pveAgentIP(ctx, item.VMID)
		}
		// 没装 / 没启用 qemu-guest-agent 时，用宿主机邻居表按 MAC 兜底找 IP
		if v.IP == "" {
			for _, nic := range v.NICs {
				if ip := neighborIP(ctx, nic.MAC); ip != "" {
					v.IP = ip
					break
				}
			}
		}
	}
	if v.VNCPort == 0 {
		v.VNCPort = pveVNCPort(ctx, item.VMID)
	}
	// 直通设备：hostpciN 形如 `0000:01:00,pcie=1,x-vga=1`，补全 PCI 型号 / vendor:device
	v.HostDevs = resolveHostDevs(ctx, pveHostDevs(cfg))
	return v
}

// pveHostDevs 从 `qm config` 里解析 hostpciN（PCI 直通，多为显卡），按序号返回。
func pveHostDevs(cfg map[string]string) []protocol.HostDev {
	type item struct {
		idx int
		dev protocol.HostDev
	}
	var items []item
	for k, raw := range cfg {
		if !strings.HasPrefix(k, "hostpci") {
			continue
		}
		idx, err := strconv.Atoi(strings.TrimPrefix(k, "hostpci"))
		if err != nil {
			continue
		}
		dev, ok := parsePVEHostDev(raw)
		if !ok {
			continue
		}
		items = append(items, item{idx: idx, dev: dev})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].idx < items[j].idx })
	out := make([]protocol.HostDev, 0, len(items))
	for _, it := range items {
		out = append(out, it.dev)
	}
	return out
}

// parsePVEHostDev 解析单个 hostpciN 的值：PCI 地址、mapping=xxx 或 vendor:device。
func parsePVEHostDev(raw string) (protocol.HostDev, bool) {
	first := strings.TrimSpace(strings.SplitN(strings.TrimSpace(raw), ",", 2)[0])
	if first == "" {
		return protocol.HostDev{}, false
	}
	dev := protocol.HostDev{Type: "pci", Driver: "vfio"}
	switch {
	case strings.HasPrefix(first, "mapping="):
		dev.Address = strings.TrimPrefix(first, "mapping=")
	case isVendorDevice(first):
		// 形如 10de:2684 的 vendor:device 直通，拆成厂商 ID 与设备 ID
		parts := strings.SplitN(first, ":", 2)
		dev.VendorID = strings.ToLower(parts[0])
		dev.DeviceID = strings.ToLower(parts[1])
	case strings.Contains(first, ":"):
		dev.Address = normalizePCIAddr(first)
	default:
		dev.Address = first
	}
	return dev, true
}

// isVendorDevice 判断是否为 `10de:2684` 形式的 PCI vendor:device。
func isVendorDevice(s string) bool {
	parts := strings.Split(s, ":")
	if len(parts) != 2 || len(parts[0]) != 4 || len(parts[1]) != 4 {
		return false
	}
	for _, p := range parts {
		if _, err := strconv.ParseUint(p, 16, 32); err != nil {
			return false
		}
	}
	return true
}

// normalizePCIAddr 把 `01:00`、`0000:01:00` 这类写法补成 `0000:01:00.0`。
func normalizePCIAddr(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, ":") {
		return s
	}
	parts := strings.Split(s, ":")
	if len(parts) == 2 { // bus:slot[.fn]
		s = "0000:" + s
	}
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// pveSetHardware 修改 PVE 虚机硬件：vCPU（cores）、内存（MB）、磁盘卷。
func pveSetHardware(ctx context.Context, vmid int, req protocol.VMHardware) protocol.VMHardwareResp {
	if pveVMState(ctx, vmid) == "running" {
		return protocol.VMHardwareResp{ExitCode: 1, Output: "虚机正在运行，请先彻底关机再修改硬件"}
	}
	cfgText, _ := runPVE(ctx, "qm", "config", strconv.Itoa(vmid))
	cfg := parseQMConfig(cfgText)
	args := []string{"set", strconv.Itoa(vmid)}
	if req.VCPUs > 0 {
		args = append(args, "--cores", strconv.Itoa(req.VCPUs))
	}
	if req.MemoryMB > 0 {
		args = append(args, "--memory", strconv.FormatInt(req.MemoryMB, 10))
	}
	// 磁盘路径：按当前配置里 scsi/virtio/sata/ide 的序号顺序替换
	keys := pveDiskEntries(cfg)
	if len(req.Disks) > 0 {
		for i, path := range req.Disks {
			path = strings.TrimSpace(path)
			if path == "" || i >= len(keys) {
				continue
			}
			if !strings.Contains(path, ":") {
				path = strings.TrimSuffix(keys[i].storage+":", ":") + path
			}
			args = append(args, "--"+keys[i].key, path)
		}
	}
	// 摘除磁盘：从配置里删键，需要时再释放底层卷
	var freeVols []string
	for _, p := range req.DisksRemove {
		dk, volid := pveDiskEntryFor(cfg, p)
		if dk.key == "" {
			continue
		}
		args = append(args, "--delete", dk.key)
		// 同步删除，避免新增磁盘 / 设备时又选中同一个槽位
		delete(cfg, dk.key)
		if containsString(req.RemoveDiskFiles, p) && volid != "" {
			freeVols = append(freeVols, volid)
		}
	}
	// 新增磁盘：qm set --scsiN <storage>:<size>
	for _, a := range req.DisksAdd {
		key := pveNextDiskKey(cfg)
		if key == "" {
			return protocol.VMHardwareResp{ExitCode: 1, Output: "磁盘槽位已用尽，无法新增磁盘"}
		}
		if a.SizeGB <= 0 {
			return protocol.VMHardwareResp{ExitCode: 1, Output: "PVE 新增磁盘需要填写磁盘大小（GB）"}
		}
		storage := strings.TrimSpace(req.Storage)
		if storage == "" {
			storage = pveDiskStorage(cfg)
		}
		args = append(args, "--"+key, fmt.Sprintf("%s:%d", storage, a.SizeGB))
		cfg[key] = fmt.Sprintf("%s:%d", storage, a.SizeGB)
	}
	// 直通设备：PCI 走 hostpciN，USB 走 usbN
	if req.HostDevs != nil {
		pciDevs, usbDevs := splitHostDevs(req.HostDevs)
		cur := pveHostDevEntries(cfg)
		want := make(map[string]bool, len(pciDevs))
		for _, h := range pciDevs {
			k := hostDevKey(h)
			if k == "" {
				return protocol.VMHardwareResp{ExitCode: 1, Output: "直通设备需要填写 PCI 地址或 vendor:device"}
			}
			want[k] = true
		}
		kept := make(map[string]bool, len(cur))
		for _, it := range cur {
			k := hostDevKey(it.dev)
			if want[k] && !kept[k] {
				kept[k] = true
				continue
			}
			args = append(args, "--delete", it.key)
			delete(cfg, it.key)
		}
		for _, h := range pciDevs {
			k := hostDevKey(h)
			if kept[k] {
				continue
			}
			kept[k] = true
			key := pveNextHostDevKey(cfg)
			if key == "" {
				return protocol.VMHardwareResp{ExitCode: 1, Output: "直通设备槽位已用尽，无法新增"}
			}
			arg, err := pveHostDevArg(h)
			if err != nil {
				return protocol.VMHardwareResp{ExitCode: 1, Output: err.Error()}
			}
			args = append(args, "--"+key, arg)
			cfg[key] = arg
		}
		args = pveSyncUSBDevs(args, cfg, usbDevs)
	}
	// 图形接口：VNC 用标准显卡，SPICE 用 qxl
	if req.Graphics != nil {
		switch strings.ToLower(strings.TrimSpace(req.Graphics.Type)) {
		case "vnc":
			args = append(args, "--vga", "std")
		case "spice":
			args = append(args, "--vga", "qxl")
		default:
			return protocol.VMHardwareResp{ExitCode: 1, Output: "图形接口只支持 vnc / spice"}
		}
	}
	// 网卡：按 MAC 对齐，带 MAC 的改网桥 / 型号，MAC 为空的追加，缺失的删除
	if req.NICs != nil {
		cur := pveNetEntries(cfg)
		wantMAC := make(map[string]protocol.NIC, len(req.NICs))
		for _, n := range req.NICs {
			if mac := strings.ToLower(strings.TrimSpace(n.MAC)); mac != "" {
				wantMAC[mac] = n
			}
		}
		if len(cur) > 0 && len(wantMAC) == 0 {
			return protocol.VMHardwareResp{ExitCode: 1, Output: "没有匹配到现有网卡（MAC），请先刷新节点清单再修改网卡"}
		}
		kept := make(map[string]bool, len(req.NICs))
		for _, it := range cur {
			n, ok := wantMAC[it.nic.MAC]
			if !ok {
				args = append(args, "--delete", it.key)
				delete(cfg, it.key)
				continue
			}
			kept[it.nic.MAC] = true
			arg, err := pveNetArg(n)
			if err != nil {
				return protocol.VMHardwareResp{ExitCode: 1, Output: err.Error()}
			}
			args = append(args, "--"+it.key, arg)
			cfg[it.key] = arg
		}
		for _, n := range req.NICs {
			mac := strings.ToLower(strings.TrimSpace(n.MAC))
			if mac != "" && kept[mac] {
				continue
			}
			key := pveNextNetKey(cfg)
			if key == "" {
				return protocol.VMHardwareResp{ExitCode: 1, Output: "网卡槽位已用尽，无法新增网卡"}
			}
			arg, err := pveNetArg(n)
			if err != nil {
				return protocol.VMHardwareResp{ExitCode: 1, Output: err.Error()}
			}
			args = append(args, "--"+key, arg)
			cfg[key] = arg
		}
	}
	if len(args) == 2 {
		return protocol.VMHardwareResp{ExitCode: 0, Output: "没有需要修改的硬件项"}
	}
	cctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	out, err := runPVE(cctx, "qm", args...)
	msg := strings.TrimSpace(out)
	code := 0
	if err != nil {
		code = 1
		if msg == "" {
			msg = err.Error()
		} else {
			msg += "\n" + err.Error()
		}
	}
	// 配置已更新成功后再释放磁盘卷，避免命令失败但卷已被删除
	if code == 0 {
		for _, vol := range freeVols {
			if o, ferr := runPVE(cctx, "pvesm", "free", vol); ferr != nil {
				msg += "\n释放卷 " + vol + " 失败: " + strings.TrimSpace(o+" "+ferr.Error())
			} else {
				msg += "\n已释放磁盘卷: " + vol
			}
		}
	}
	return protocol.VMHardwareResp{ExitCode: code, Output: msg}
}

// pveDiskEntries 从 `qm config` 解析结果里按序号列出真实磁盘（跳过光驱与 cloudinit）。
func pveDiskEntries(cfg map[string]string) []pveDiskKey {
	type item struct {
		idx int
		dk  pveDiskKey
	}
	var items []item
	for k, v := range cfg {
		_, idx, ok := pveDiskKeyIndex(k)
		if !ok {
			continue
		}
		val := strings.TrimSpace(v)
		if strings.Contains(val, "media=cdrom") || strings.Contains(val, "cloudinit") {
			continue
		}
		storage := ""
		if i := strings.Index(val, ":"); i > 0 {
			storage = val[:i]
		}
		items = append(items, item{idx: idx, dk: pveDiskKey{key: k, storage: storage}})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].idx < items[j].idx })
	out := make([]pveDiskKey, 0, len(items))
	for _, it := range items {
		out = append(out, it.dk)
	}
	return out
}

// pveDiskEntryFor 按卷标识 / 配置值 / 配置键找到一块磁盘，并返回其卷 ID。
func pveDiskEntryFor(cfg map[string]string, target string) (pveDiskKey, string) {
	target = strings.TrimSpace(target)
	if target == "" {
		return pveDiskKey{}, ""
	}
	for _, dk := range pveDiskEntries(cfg) {
		val := strings.TrimSpace(cfg[dk.key])
		volid := strings.TrimSpace(strings.SplitN(val, ",", 2)[0])
		if dk.key == target || val == target || volid == target {
			return dk, volid
		}
	}
	return pveDiskKey{}, ""
}

// pveDiskStorage 返回虚机现有磁盘使用的存储名，没有磁盘时退回 local-lvm。
func pveDiskStorage(cfg map[string]string) string {
	for _, dk := range pveDiskEntries(cfg) {
		if dk.storage != "" {
			return dk.storage
		}
	}
	return "local-lvm"
}

// pveNextDiskKey 返回下一个空闲的磁盘配置键（优先 scsi）。
func pveNextDiskKey(cfg map[string]string) string {
	for _, bus := range []string{"scsi", "virtio", "sata"} {
		for i := 0; i < 16; i++ {
			key := bus + strconv.Itoa(i)
			if strings.TrimSpace(cfg[key]) == "" {
				return key
			}
		}
	}
	return ""
}

// pveHostDevEntry 是一个 hostpciN 配置项。
type pveHostDevEntry struct {
	key string
	dev protocol.HostDev
}

// pveHostDevEntries 解析 hostpciN，保留配置键用于精确增删。
func pveHostDevEntries(cfg map[string]string) []pveHostDevEntry {
	out := make([]pveHostDevEntry, 0, 2)
	type item struct {
		idx int
		key string
	}
	var items []item
	for k := range cfg {
		if !strings.HasPrefix(k, "hostpci") {
			continue
		}
		idx, err := strconv.Atoi(strings.TrimPrefix(k, "hostpci"))
		if err != nil {
			continue
		}
		items = append(items, item{idx: idx, key: k})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].idx < items[j].idx })
	for _, it := range items {
		dev, ok := parsePVEHostDev(cfg[it.key])
		if !ok {
			continue
		}
		out = append(out, pveHostDevEntry{key: it.key, dev: dev})
	}
	return out
}

// pveNextHostDevKey 返回下一个空闲的 hostpciN 配置键。
func pveNextHostDevKey(cfg map[string]string) string {
	for i := 0; i < 16; i++ {
		key := "hostpci" + strconv.Itoa(i)
		if strings.TrimSpace(cfg[key]) == "" {
			return key
		}
	}
	return ""
}

// splitHostDevs 把直通设备拆成 PCI 与 USB 两组，PVE 侧分别用 hostpciN / usbN 表达。
func splitHostDevs(devs []protocol.HostDev) (pci, usb []protocol.HostDev) {
	pci = make([]protocol.HostDev, 0, len(devs))
	usb = make([]protocol.HostDev, 0, 2)
	for _, h := range devs {
		if strings.EqualFold(strings.TrimSpace(h.Type), "usb") {
			usb = append(usb, h)
			continue
		}
		pci = append(pci, h)
	}
	return pci, usb
}

// pveSyncUSBDevs 把 usbN 与期望列表对齐（host=vendor:device），返回追加的参数。
func pveSyncUSBDevs(args []string, cfg map[string]string, devs []protocol.HostDev) []string {
	type entry struct{ key, val string }
	cur := make([]entry, 0, 4)
	for k, v := range cfg {
		if strings.HasPrefix(k, "usb") {
			cur = append(cur, entry{k, v})
		}
	}
	want := make(map[string]bool, len(devs))
	order := make([]string, 0, len(devs))
	for _, h := range devs {
		v, d := normPCIHint(h.VendorID), normPCIHint(h.DeviceID)
		if v == "" || d == "" {
			continue
		}
		id := v + ":" + d
		if !want[id] {
			want[id] = true
			order = append(order, id)
		}
	}
	kept := make(map[string]bool, len(cur))
	for _, it := range cur {
		k := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(it.val), "host="))
		if want[k] && !kept[k] {
			kept[k] = true
			continue
		}
		args = append(args, "--delete", it.key)
		delete(cfg, it.key)
	}
	for _, k := range order {
		if kept[k] {
			continue
		}
		key := pveNextUSBKey(cfg)
		if key == "" {
			break
		}
		args = append(args, "--"+key, "host="+k)
		cfg[key] = "host=" + k
		kept[k] = true
	}
	return args
}

// pveNextUSBKey 返回下一个空闲的 usbN 配置键。
func pveNextUSBKey(cfg map[string]string) string {
	for i := 0; i < 16; i++ {
		key := "usb" + strconv.Itoa(i)
		if strings.TrimSpace(cfg[key]) == "" {
			return key
		}
	}
	return ""
}

// pveHostDevArg 生成 hostpciN 的参数值（PCI 地址或 vendor:device）。
func pveHostDevArg(h protocol.HostDev) (string, error) {
	addr := strings.TrimSpace(h.Address)
	if addr == "" && h.VendorID != "" && h.DeviceID != "" {
		addr = h.VendorID + ":" + h.DeviceID
	}
	if addr == "" {
		return "", fmt.Errorf("直通设备需要填写 PCI 地址或 vendor:device")
	}
	return addr + ",pcie=1", nil
}

// pveNetEntry 是一个 netN 配置项。
type pveNetEntry struct {
	key string
	nic protocol.NIC
}

// pveNetEntries 解析 net0..net7，保留配置键用于精确增删。
func pveNetEntries(cfg map[string]string) []pveNetEntry {
	out := make([]pveNetEntry, 0, 2)
	for i := 0; i < 8; i++ {
		key := "net" + strconv.Itoa(i)
		raw := strings.TrimSpace(cfg[key])
		if raw == "" {
			continue
		}
		n := protocol.NIC{Bridge: kvField(raw, "bridge"), Model: "virtio"}
		for _, model := range []string{"virtio", "e1000e", "e1000", "rtl8139", "vmxnet3"} {
			if mac := kvField(raw, model); mac != "" {
				n.Model = model
				n.MAC = strings.ToLower(mac)
				break
			}
		}
		out = append(out, pveNetEntry{key: key, nic: n})
	}
	return out
}

// pveNextNetKey 返回下一个空闲的 netN 配置键。
func pveNextNetKey(cfg map[string]string) string {
	for i := 0; i < 8; i++ {
		key := "net" + strconv.Itoa(i)
		if strings.TrimSpace(cfg[key]) == "" {
			return key
		}
	}
	return ""
}

// pveNetArg 生成 netN 的参数值（virtio=MAC,bridge=vmbr0）。
func pveNetArg(n protocol.NIC) (string, error) {
	bridge := strings.TrimSpace(n.Bridge)
	if bridge == "" {
		return "", fmt.Errorf("网卡需要选择网桥")
	}
	model := strings.TrimSpace(n.Model)
	if model == "" {
		model = "virtio"
	}
	arg := model
	if mac := strings.ToLower(strings.TrimSpace(n.MAC)); mac != "" {
		arg += "=" + mac
	}
	return arg + ",bridge=" + bridge, nil
}

// containsString 判断字符串切片里是否包含指定值。
func containsString(list []string, s string) bool {
	s = strings.TrimSpace(s)
	for _, it := range list {
		if strings.TrimSpace(it) == s {
			return true
		}
	}
	return false
}

// pveDiskKey 是一块 PVE 磁盘在配置里的键与存储名。
type pveDiskKey struct {
	key     string // 例如 scsi0
	storage string // 例如 local-lvm
}

// pveDiskKeyIndex 判断配置键是否为磁盘（scsi0 / virtio1 / sata2 / ide3）。
func pveDiskKeyIndex(key string) (string, int, bool) {
	for _, bus := range []string{"scsi", "virtio", "sata", "ide"} {
		if strings.HasPrefix(key, bus) {
			n, err := strconv.Atoi(strings.TrimPrefix(key, bus))
			if err != nil {
				return "", 0, false
			}
			return bus, n, true
		}
	}
	return "", 0, false
}

// parseQMList 解析 `qm list`：
//
//	VMID NAME                 STATUS     MEM(MB)    BOOTDISK(GB) PID
//	 100 ubuntu2204           running        2048             32.00 4242
func parseQMList(out string) []pveVM {
	var list []pveVM
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		vmid, err := strconv.Atoi(f[0]) // 表头 VMID 无法转成数字，自动跳过
		if err != nil {
			continue
		}
		v := pveVM{VMID: vmid, Name: f[1], Status: strings.ToLower(f[2])}
		if len(f) > 3 {
			if mb, cerr := strconv.ParseInt(f[3], 10, 64); cerr == nil {
				v.MemMB = mb
			}
		}
		if len(f) > 4 {
			if gb, cerr := strconv.ParseFloat(f[4], 64); cerr == nil {
				v.BootGB = gb
			}
		}
		list = append(list, v)
	}
	return list
}

// parseQMConfig 解析 `qm config <vmid>` 的 "key: value" 行。
func parseQMConfig(out string) map[string]string {
	kv := make(map[string]string, 24)
	for _, line := range strings.Split(out, "\n") {
		idx := strings.Index(line, ":")
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.TrimSpace(line[idx+1:])
		if k != "" && v != "" {
			kv[k] = v
		}
	}
	return kv
}

// pveVMFromConfig 把 `qm config` 的信息转换成统一的虚机视图。
func pveVMFromConfig(vmid int, status string, cfg map[string]string) protocol.VM {
	name := strings.TrimSpace(cfg["name"])
	if name == "" {
		name = "vm-" + strconv.Itoa(vmid)
	}
	v := protocol.VM{
		Name:      name,
		ExtID:     strconv.Itoa(vmid),
		State:     strings.ToLower(strings.TrimSpace(status)),
		Autostart: cfg["onboot"] == "1",
		QGA:       pveAgentEnabled(cfg["agent"]),
		// qm config 里的 template: 1 即模板虚机（只读，不能随意开关机/删除）
		Template: strings.TrimSpace(cfg["template"]) == "1",
	}
	if v.State == "" {
		v.State = "unknown"
	}
	cores := atoiOr(cfg["cores"], 0)
	sockets := atoiOr(cfg["sockets"], 1)
	if cores > 0 {
		v.VCPUs = cores * sockets
	}
	if mb := atoiOr(cfg["memory"], 0); mb > 0 {
		v.MemoryMB = int64(mb)
	}
	v.Disks = pveDisks(cfg)
	v.Networks = pveNetworks(cfg)
	v.NICs = pveNICs(cfg)
	return v
}

// pveAgentEnabled 判断 PVE 配置里的 agent 字段是否启用（agent: 1 / agent: 1,fstrim_cloned_disks=1）。
func pveAgentEnabled(v string) bool {
	v = strings.TrimSpace(v)
	return v == "1" || strings.HasPrefix(v, "1,") || strings.HasPrefix(v, "1 ")
}

// pveDisks 收集虚机磁盘（storage:volume 形式），跳过光驱。
func pveDisks(cfg map[string]string) []string {
	keys := []string{"scsi", "virtio", "sata", "ide"}
	out := make([]string, 0, 4)
	for _, prefix := range keys {
		for i := 0; i < 16; i++ {
			val := strings.TrimSpace(cfg[prefix+strconv.Itoa(i)])
			if val == "" || val == "none" {
				continue
			}
			if strings.Contains(val, "media=cdrom") {
				continue
			}
			out = append(out, val)
			if len(out) >= 32 {
				return out
			}
		}
	}
	return out
}

// pveNetworks 收集虚机网卡挂载的网桥（net0: virtio=MAC,bridge=vmbr0）。
func pveNetworks(cfg map[string]string) []string {
	out := make([]string, 0, 2)
	for i := 0; i < 8; i++ {
		val := strings.TrimSpace(cfg["net"+strconv.Itoa(i)])
		if val == "" {
			continue
		}
		bridge := kvField(val, "bridge")
		if bridge == "" {
			bridge = kvField(val, "trunks")
		}
		if bridge != "" {
			out = append(out, bridge)
		}
	}
	return out
}

// pveNICs 解析 net0..net7 的网卡明细（virtio=MAC,bridge=vmbr0）。
func pveNICs(cfg map[string]string) []protocol.NIC {
	out := make([]protocol.NIC, 0, 2)
	for i := 0; i < 8; i++ {
		raw := strings.TrimSpace(cfg["net"+strconv.Itoa(i)])
		if raw == "" {
			continue
		}
		n := protocol.NIC{Bridge: kvField(raw, "bridge"), Model: "virtio"}
		for _, model := range []string{"virtio", "e1000e", "e1000", "rtl8139", "vmxnet3"} {
			if mac := kvField(raw, model); mac != "" {
				n.Model = model
				n.MAC = strings.ToLower(mac)
				break
			}
		}
		out = append(out, n)
	}
	return out
}

// kvField 从 "a=1,b=2" 形式的参数串里取某个键的值。
func kvField(s, key string) string {
	for _, part := range strings.Split(s, ",") {
		idx := strings.Index(part, "=")
		if idx <= 0 {
			continue
		}
		if strings.TrimSpace(part[:idx]) == key {
			return strings.TrimSpace(part[idx+1:])
		}
	}
	return ""
}

// pveVNCPort 从 `qm showcmd` 的 -vnc 参数解析 VNC 端口（显示号 + 5900）。
func pveVNCPort(ctx context.Context, vmid int) int {
	out, err := runPVE(ctx, "qm", "showcmd", strconv.Itoa(vmid))
	if err != nil {
		return 0
	}
	return parseVNCPort(out)
}

// parseVNCPort 解析 QEMU 命令行里的 "-vnc 0.0.0.0:102,password=on"。
func parseVNCPort(cmdline string) int {
	fields := strings.Fields(cmdline)
	for i, f := range fields {
		if f != "-vnc" || i+1 >= len(fields) {
			continue
		}
		spec := fields[i+1]
		idx := strings.LastIndex(spec, ":")
		if idx < 0 {
			continue
		}
		numPart := strings.SplitN(spec[idx+1:], ",", 2)[0]
		n, err := strconv.Atoi(strings.TrimSpace(numPart))
		if err != nil || n <= 0 {
			continue
		}
		if n < 5900 {
			n += 5900
		}
		return n
	}
	return 0
}

// pveAgentPing 通过 PVE 的 qm agent 判断 guest 内 qemu-guest-agent 是否在运行。
func pveAgentPing(ctx context.Context, vmid int) bool {
	cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	_, err := runPVE(cctx, "qm", "agent", strconv.Itoa(vmid), "ping")
	return err == nil
}

// pveAgentOSInfo 通过 qm agent 读取 guest 的操作系统名称。
func pveAgentOSInfo(ctx context.Context, vmid int) (string, string) {
	cctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	out, err := runPVE(cctx, "qm", "agent", strconv.Itoa(vmid), "get-osinfo")
	if err != nil {
		return "", ""
	}
	return parseOSInfo(out)
}

// pveAgentVersion 通过 qm agent info（guest-info）读取 guest 内 qemu-guest-agent 版本。
func pveAgentVersion(ctx context.Context, vmid int) string {
	cctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	out, err := runPVE(cctx, "qm", "agent", strconv.Itoa(vmid), "info")
	if err != nil {
		return ""
	}
	return parseQGAVersion(out)
}

// neighborIP 通过宿主机邻居表（ARP）按 MAC 反查 IPv4，用于没有 qemu-guest-agent 的虚机。
func neighborIP(ctx context.Context, mac string) string {
	out, err := runQuiet(ctx, "ip", "neigh", "show")
	if err != nil {
		return ""
	}
	return parseNeighborIP(out, mac)
}

// parseNeighborIP 从 `ip neigh show` 的输出里找指定 MAC 对应的 IPv4。
func parseNeighborIP(out, mac string) string {
	mac = strings.ToLower(strings.TrimSpace(mac))
	if mac == "" {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 {
			continue
		}
		ip := f[0]
		if !strings.Contains(ip, ".") || strings.HasPrefix(ip, "127.") || strings.HasPrefix(ip, "169.254.") {
			continue
		}
		lladdr := ""
		for i := 0; i+1 < len(f); i++ {
			if f[i] == "lladdr" {
				lladdr = strings.ToLower(f[i+1])
				break
			}
		}
		if lladdr == mac {
			return ip
		}
	}
	return ""
}

// pveAgentIP 通过 qm agent 读取 guest 的 IPv4 地址。
func pveAgentIP(ctx context.Context, vmid int) string {
	cctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	out, err := runPVE(cctx, "qm", "agent", strconv.Itoa(vmid), "network-get-interfaces")
	if err != nil {
		return ""
	}
	return parseAgentIP(out)
}

// agentIface 是 guest-get 网络接口返回的一层结构。
type agentIface struct {
	Name        string `json:"name"`
	IPAddresses []struct {
		Type    string `json:"ip-address-type"`
		Address string `json:"ip-address"`
	} `json:"ip-addresses"`
}

// parseAgentIP 解析 network-get-interfaces 的返回（兼容裸数组与 {"return":[...]} 两种写法）。
func parseAgentIP(raw string) string {
	var arr []agentIface
	if json.Unmarshal([]byte(raw), &arr) != nil {
		var wrap struct {
			Return []agentIface `json:"return"`
		}
		if json.Unmarshal([]byte(raw), &wrap) != nil {
			return ""
		}
		arr = wrap.Return
	}
	for _, it := range arr {
		if it.Name == "lo" {
			continue
		}
		for _, a := range it.IPAddresses {
			if !strings.EqualFold(a.Type, "ipv4") {
				continue
			}
			ip := strings.TrimSpace(a.Address)
			if ip == "" || strings.HasPrefix(ip, "127.") || strings.HasPrefix(ip, "169.254.") {
				continue
			}
			return ip
		}
	}
	return ""
}

// pveActionCmd 把统一操作名映射到 qm 子命令。
var pveActionCmd = map[string]string{
	"start":    "start",
	"shutdown": "shutdown",
	"reboot":   "reboot",
	"destroy":  "stop", // 强制关机
	"reset":    "reset",
	"suspend":  "suspend",
	"resume":   "resume",
}

// runPVEAction 在 PVE 节点上用 qm 执行虚机操作。
func runPVEAction(parent context.Context, vmid int, action string) (int, string) {
	cmd, ok := pveActionCmd[action]
	if !ok {
		return -1, "PVE 不支持的操作: " + action
	}
	ctx, cancel := context.WithTimeout(parent, 120*time.Second)
	defer cancel()
	out, err := runPVE(ctx, "qm", cmd, strconv.Itoa(vmid))
	code := 0
	msg := strings.TrimSpace(out)
	if err != nil {
		code = 1
		msg = err.Error()
	}
	return code, msg
}

// pveVMState 查询单台虚机的当前状态（running / stopped）。
func pveVMState(ctx context.Context, vmid int) string {
	out, err := runPVE(ctx, "qm", "status", strconv.Itoa(vmid))
	if err != nil {
		return ""
	}
	kv := parseQMConfig(out)
	if st := strings.ToLower(strings.TrimSpace(kv["status"])); st != "" {
		return st
	}
	return ""
}

// pveVMIDByName 按名称反查 vmid（兼容旧记录没有 ext_id 的情况）。
func pveVMIDByName(ctx context.Context, name string) int {
	out, err := runPVE(ctx, "qm", "list")
	if err != nil {
		return 0
	}
	for _, item := range parseQMList(out) {
		if item.Name == name {
			return item.VMID
		}
	}
	return 0
}

// resolvePVEVMID 依次用 vmid、名称定位虚机。
func resolvePVEVMID(ctx context.Context, id, name string) (int, error) {
	if n, err := strconv.Atoi(strings.TrimSpace(id)); err == nil && n > 0 {
		return n, nil
	}
	if name != "" {
		if n := pveVMIDByName(ctx, name); n > 0 {
			return n, nil
		}
	}
	return 0, fmt.Errorf("无法定位 PVE 虚机（缺少 vmid）: %s", name)
}

// pveDeleteVM 删除 PVE 虚机；removeDisks=true 时连同未引用的磁盘一起删除。
func pveDeleteVM(parent context.Context, vmid int, removeDisks bool) protocol.VMDeleteResp {
	ctx, cancel := context.WithTimeout(parent, 180*time.Second)
	defer cancel()
	args := []string{"destroy", strconv.Itoa(vmid)}
	if removeDisks {
		args = append(args, "--destroy-unreferenced-disks", "1", "--purge", "1")
	}
	out, err := runPVE(ctx, "qm", args...)
	resp := protocol.VMDeleteResp{Output: strings.TrimSpace(out)}
	if err != nil {
		resp.ExitCode = 1
		resp.Output = err.Error()
	}
	return resp
}

// pveQGA 处理 PVE 节点上的 qemu-guest-agent 检查 / 启用。
func pveQGA(ctx context.Context, req protocol.QGAReq) protocol.QGAResp {
	vmid, err := resolvePVEVMID(ctx, req.ID, req.Name)
	if err != nil {
		return protocol.QGAResp{ExitCode: 1, Output: err.Error()}
	}
	vmidStr := strconv.Itoa(vmid)
	configured := false
	if out, cerr := runPVE(ctx, "qm", "config", vmidStr); cerr == nil {
		configured = pveAgentEnabled(parseQMConfig(out)["agent"])
	}
	running := pveAgentPing(ctx, vmid)

	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "install":
		out, serr := runPVE(ctx, "qm", "set", vmidStr, "--agent", "enabled=1")
		resp := protocol.QGAResp{
			Configured: true,
			Running:    running,
			Output:     strings.TrimSpace(out),
			Hint:       "已在 PVE 侧启用 qemu-guest-agent 通道，请在 guest 内安装并启动 qemu-guest-agent 服务",
		}
		if serr != nil {
			resp.ExitCode = 1
			resp.Output = serr.Error()
		}
		return resp
	case "enable-rdp", "rdp":
		return protocol.QGAResp{
			Configured: configured,
			Running:    running,
			ExitCode:   1,
			Hint:       "PVE 节点暂不支持一键开启 RDP，请在 guest 内自行配置远程桌面",
			Output:     "unsupported on pve",
		}
	case "osinfo", "os":
		resp := protocol.QGAResp{Configured: configured, Running: running}
		if running {
			resp.OSInfo, resp.OSFamily = pveAgentOSInfo(ctx, vmid)
			if resp.OSInfo == "" {
				resp.Hint = "qm agent get-osinfo 没有返回内容，guest 内的 qemu-guest-agent 可能版本过旧"
			}
		} else {
			resp.Hint = "guest 内 qemu-guest-agent 未运行，无法探测系统信息"
		}
		return resp
	default:
		return protocol.QGAResp{Configured: configured, Running: running, Output: "pve vmid=" + vmidStr}
	}
}

// pveRunningCount 统计 PVE 上运行中的虚机数量。
func pveRunningCount(ctx context.Context) int {
	out, err := runPVE(ctx, "qm", "list")
	if err != nil {
		return 0
	}
	n := 0
	for _, item := range parseQMList(out) {
		if item.Status == "running" {
			n++
		}
	}
	return n
}

/* ---------------- PVE 存储 ---------------- */

// pveStorageStat 是 `pvesm status` 的一行。
type pveStorageStat struct {
	Name    string
	Type    string
	Status  string
	TotalGB int64
	UsedGB  int64
	AvailGB int64
}

// pveStorageCfg 是 /etc/pve/storage.cfg 里一个存储的补充信息。
type pveStorageCfg struct {
	Type     string
	Path     string
	VGName   string
	ThinPool string
}

// parsePVESMStatus 解析 `pvesm status`（跳过表头行）。
func parsePVESMStatus(out string) []pveStorageStat {
	var list []pveStorageStat
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 6 {
			continue
		}
		total, errT := strconv.ParseInt(f[3], 10, 64)
		used, errU := strconv.ParseInt(f[4], 10, 64)
		avail, errA := strconv.ParseInt(f[5], 10, 64)
		if errT != nil || errU != nil || errA != nil {
			continue // 表头：Name Type Status Total Used Available %
		}
		list = append(list, pveStorageStat{
			Name: f[0], Type: f[1], Status: strings.ToLower(f[2]),
			TotalGB: total / (1 << 30), UsedGB: used / (1 << 30), AvailGB: avail / (1 << 30),
		})
	}
	return list
}

// parseStorageCfg 解析 /etc/pve/storage.cfg（段头 "type: name"，属性行以缩进开头）。
func parseStorageCfg(text string) map[string]pveStorageCfg {
	out := make(map[string]pveStorageCfg, 8)
	cur := ""
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if !strings.HasPrefix(line, "\t") && !strings.HasPrefix(line, " ") {
			idx := strings.Index(line, ":")
			if idx <= 0 {
				cur = ""
				continue
			}
			typ := strings.TrimSpace(line[:idx])
			name := strings.TrimSpace(line[idx+1:])
			out[name] = pveStorageCfg{Type: typ}
			cur = name
			continue
		}
		if cur == "" {
			continue
		}
		f := strings.SplitN(strings.TrimSpace(line), " ", 2)
		if len(f) != 2 {
			continue
		}
		c := out[cur]
		switch f[0] {
		case "path":
			c.Path = strings.TrimSpace(f[1])
		case "vgname":
			c.VGName = strings.TrimSpace(f[1])
		case "thinpool":
			c.ThinPool = strings.TrimSpace(f[1])
		}
		out[cur] = c
	}
	return out
}

// pvePools 用 pvesm 采集 PVE 存储，并结合 storage.cfg 补上路径 / 卷组。
func pvePools(ctx context.Context) []protocol.Pool {
	out, err := runPVE(ctx, "pvesm", "status")
	if err != nil {
		return nil
	}
	stats := parsePVESMStatus(out)
	if len(stats) == 0 {
		return nil
	}
	cfgs := map[string]pveStorageCfg{}
	if b, rerr := os.ReadFile("/etc/pve/storage.cfg"); rerr == nil {
		cfgs = parseStorageCfg(string(b))
	}
	pools := make([]protocol.Pool, 0, len(stats))
	for _, s := range stats {
		p := protocol.Pool{
			Name: s.Name, Type: s.Type, State: s.Status, Managed: true,
			CapacityGB: s.TotalGB, AllocGB: s.UsedGB, AvailGB: s.AvailGB,
		}
		if c, ok := cfgs[s.Name]; ok {
			p.Target = c.Path
			if c.VGName != "" {
				p.Source = c.VGName
				if c.ThinPool != "" {
					p.Source += "/" + c.ThinPool
				}
			}
		}
		pools = append(pools, p)
	}
	return pools
}

// atoiOr 解析整数，失败时返回默认值。
func atoiOr(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return def
	}
	return n
}
