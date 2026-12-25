package agent

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/zhbmath/vmworks/internal/protocol"
)

// 虚拟机 XML 里 qemu-guest-agent 的通道名。
const qgaChannelName = "org.qemu.guest_agent.0"

/* ---------------- virsh dumpxml 解析 ---------------- */

type domDiskXML struct {
	Type   string `xml:"type,attr"`
	Device string `xml:"device,attr"`
	Source struct {
		File string `xml:"file,attr"`
		Dev  string `xml:"dev,attr"`
	} `xml:"source"`
	Target struct {
		Dev string `xml:"dev,attr"`
		Bus string `xml:"bus,attr"`
	} `xml:"target"`
}

type domIfaceXML struct {
	Type string `xml:"type,attr"`
	MAC  struct {
		Address string `xml:"address,attr"`
	} `xml:"mac"`
	Model struct {
		Type string `xml:"type,attr"`
	} `xml:"model"`
	Source struct {
		Bridge  string `xml:"bridge,attr"`
		Network string `xml:"network,attr"`
		Dev     string `xml:"dev,attr"`
	} `xml:"source"`
	Target struct {
		Dev string `xml:"dev,attr"`
	} `xml:"target"`
}

type domChannelXML struct {
	Target struct {
		Type string `xml:"type,attr"`
		Name string `xml:"name,attr"`
	} `xml:"target"`
}

type domGraphicsXML struct {
	Type string `xml:"type,attr"`
	Port int    `xml:"port,attr"`
}

// domHostdevXML 是 <hostdev> 直通设备（PCI 显卡、USB 等）。
type domHostdevXML struct {
	Type   string `xml:"type,attr"`
	Mode   string `xml:"mode,attr"`
	Driver struct {
		Name string `xml:"name,attr"`
	} `xml:"driver"`
	Source struct {
		Address struct {
			Domain   string `xml:"domain,attr"`
			Bus      string `xml:"bus,attr"`
			Slot     string `xml:"slot,attr"`
			Function string `xml:"function,attr"`
		} `xml:"address"`
		Vendor struct {
			ID string `xml:"id,attr"`
		} `xml:"vendor"`
		Product struct {
			ID string `xml:"id,attr"`
		} `xml:"product"`
	} `xml:"source"`
}

type domainXML struct {
	Name   string `xml:"name"`
	UUID   string `xml:"uuid"`
	OSType string `xml:"os>type"`
	Memory struct {
		Unit  string `xml:"unit,attr"`
		Value int64  `xml:",chardata"`
	} `xml:"memory"`
	VCPU struct {
		Value int `xml:",chardata"`
	} `xml:"vcpu"`
	Disks    []domDiskXML     `xml:"devices>disk"`
	Ifaces   []domIfaceXML    `xml:"devices>interface"`
	Channels []domChannelXML  `xml:"devices>channel"`
	Graphics []domGraphicsXML `xml:"devices>graphics"`
	HostDev  []domHostdevXML  `xml:"devices>hostdev"`
}

// disks 返回虚机的磁盘文件路径（跳过光驱与整块设备）。
func (d *domainXML) disks() []string {
	out := make([]string, 0, len(d.Disks))
	for _, disk := range d.Disks {
		if disk.Device != "" && disk.Device != "disk" {
			continue
		}
		if disk.Type != "" && disk.Type != "file" {
			continue
		}
		if p := strings.TrimSpace(disk.Source.File); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// networks 返回虚机挂载的网桥设备名或 libvirt 网络名。
func (d *domainXML) networks() []string {
	out := make([]string, 0, len(d.Ifaces))
	for _, it := range d.Ifaces {
		switch {
		case it.Source.Bridge != "":
			out = append(out, it.Source.Bridge)
		case it.Source.Network != "":
			out = append(out, it.Source.Network)
		}
	}
	return out
}

// nics 返回虚机网卡明细：型号 / MAC / 网桥 / 宿主侧接口名。
func (d *domainXML) nics() []protocol.NIC {
	out := make([]protocol.NIC, 0, len(d.Ifaces))
	for _, it := range d.Ifaces {
		bridge := it.Source.Bridge
		if bridge == "" {
			bridge = it.Source.Network
		}
		model := it.Model.Type
		if model == "" {
			model = "virtio"
		}
		out = append(out, protocol.NIC{
			Model:  model,
			MAC:    strings.ToLower(strings.TrimSpace(it.MAC.Address)),
			Bridge: bridge,
			Type:   it.Type,
			Target: it.Target.Dev,
		})
	}
	return out
}

// hostdevs 返回直通给虚机的宿主机设备（PCI 地址与 vendor/device id）。
func (d *domainXML) hostdevs() []protocol.HostDev {
	out := make([]protocol.HostDev, 0, len(d.HostDev))
	for _, h := range d.HostDev {
		it := protocol.HostDev{
			Type:     h.Type,
			Address:  pciAddress(h.Source.Address.Domain, h.Source.Address.Bus, h.Source.Address.Slot, h.Source.Address.Function),
			VendorID: normPCIHint(h.Source.Vendor.ID),
			DeviceID: normPCIHint(h.Source.Product.ID),
			Driver:   h.Driver.Name,
		}
		if it.Type == "" {
			it.Type = "pci"
		}
		if it.Address == "" && it.VendorID == "" && it.DeviceID == "" {
			continue
		}
		out = append(out, it)
	}
	return out
}

// pciAddress 把 libvirt XML 里的十六进制 domain/bus/slot/function 拼成 0000:3b:00.0。
func pciAddress(domain, bus, slot, function string) string {
	d, ok1 := parseHexUint(domain)
	b, ok2 := parseHexUint(bus)
	s, ok3 := parseHexUint(slot)
	f, ok4 := parseHexUint(function)
	if !(ok1 && ok2 && ok3 && ok4) {
		return ""
	}
	return fmt.Sprintf("%04x:%02x:%02x.%x", d, b, s, f)
}

func parseHexUint(s string) (uint64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 0, 32)
	if err != nil {
		return 0, false
	}
	return v, true
}

// normPCIHint 统一 vendor / device id 写法（去掉 0x 前缀并转小写）。
func normPCIHint(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "0x")
	return s
}

// pciInfo 是 lspci 查到的一个 PCI 设备信息。
type pciInfo struct {
	Name     string
	VendorID string
	DeviceID string
}

var (
	pciIDRe  = regexp.MustCompile(`\[([0-9a-fA-F]{4}):([0-9a-fA-F]{4})\]`)
	pciRevRe = regexp.MustCompile(`\s*\(rev [0-9a-fA-F]+\)\s*$`)
)

// pciDevices 用 `lspci -D -nn` 建立索引：PCI 地址 与 vendor:device 两种键都能查到型号。
func pciDevices(ctx context.Context) map[string]pciInfo {
	out := make(map[string]pciInfo, 64)
	if !hasBinary("lspci") {
		return out
	}
	octx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(octx, "lspci", "-D", "-nn").Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.Count(fields[0], ":") < 2 {
			continue
		}
		ids := pciIDRe.FindAllStringSubmatch(line, -1)
		if len(ids) == 0 {
			continue
		}
		last := ids[len(ids)-1] // 行尾最后一个 [vendor:device] 才是设备 ID
		name := line
		if i := strings.Index(name, ": "); i > 0 {
			name = name[i+2:]
		}
		name = strings.Join(strings.Fields(pciRevRe.ReplaceAllString(pciIDRe.ReplaceAllString(name, ""), "")), " ")
		info := pciInfo{Name: name, VendorID: strings.ToLower(last[1]), DeviceID: strings.ToLower(last[2])}
		out[fields[0]] = info
		idKey := info.VendorID + ":" + info.DeviceID
		if _, ok := out[idKey]; !ok && name != "" {
			out[idKey] = info
		}
	}
	return out
}

// setVMHardware 修改 libvirt 虚机的 vCPU / 内存 / 磁盘 / 网卡 / 直通设备：改 XML 后重新 define，需关机状态。
func setVMHardware(ctx context.Context, req protocol.VMHardware) protocol.VMHardwareResp {
	if strings.TrimSpace(req.Name) == "" {
		return protocol.VMHardwareResp{ExitCode: 1, Output: "虚机名不能为空"}
	}
	if state := vmState(ctx, req.Name); state != "shut off" {
		return protocol.VMHardwareResp{ExitCode: 1, Output: "虚机当前状态为 " + state + "，请先彻底关机再修改硬件"}
	}
	cctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	xmlText, err := runVirsh(cctx, "dumpxml", req.Name)
	if err != nil {
		return protocol.VMHardwareResp{ExitCode: 1, Output: "读取虚机 XML 失败: " + err.Error()}
	}
	// 新增磁盘先落盘，再改 XML，避免 define 成功但磁盘文件不存在
	adds, created, err := prepareNewDisks(cctx, req.Name, xmlText, req.DisksAdd)
	if err != nil {
		return protocol.VMHardwareResp{ExitCode: 1, Output: err.Error()}
	}
	req.DisksAdd = adds
	patched, err := patchDomainHardware(xmlText, req)
	if err != nil {
		removeFiles(created)
		return protocol.VMHardwareResp{ExitCode: 1, Output: err.Error()}
	}
	if patched == xmlText {
		removeFiles(created)
		return protocol.VMHardwareResp{ExitCode: 0, Output: "没有需要修改的硬件项"}
	}
	tmp, err := os.CreateTemp("", "vmworks-hw-*.xml")
	if err != nil {
		removeFiles(created)
		return protocol.VMHardwareResp{ExitCode: 1, Output: err.Error()}
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(patched); err != nil {
		tmp.Close()
		removeFiles(created)
		return protocol.VMHardwareResp{ExitCode: 1, Output: err.Error()}
	}
	tmp.Close()
	out, err := runVirsh(cctx, "define", tmp.Name())
	if err != nil {
		removeFiles(created)
		return protocol.VMHardwareResp{ExitCode: 1, Output: strings.TrimSpace(out + "\n" + err.Error())}
	}
	msg := strings.TrimSpace(out)
	// 定义成功后再删磁盘文件，避免 XML 回滚后文件已被删掉
	if removed := removeDiskFiles(req.RemoveDiskFiles); len(removed) > 0 {
		msg += "\n已删除磁盘文件: " + strings.Join(removed, ", ")
	}
	return protocol.VMHardwareResp{ExitCode: 0, Output: msg}
}

// prepareNewDisks 为新增磁盘生成路径并创建 qcow2 文件（已存在则直接复用），
// 同时返回本次新建的文件，便于后续失败时清理。
func prepareNewDisks(ctx context.Context, vmName, xmlText string, adds []protocol.DiskAdd) ([]protocol.DiskAdd, []string, error) {
	if len(adds) == 0 {
		return nil, nil, nil
	}
	d, err := parseDomainXML(xmlText)
	if err != nil {
		return nil, nil, err
	}
	existing := d.disks()
	dir := defaultVMDir()
	if len(existing) > 0 {
		dir = filepath.Dir(existing[0])
	}
	used := make(map[string]bool, len(existing))
	for _, p := range existing {
		used[filepath.Clean(p)] = true
	}
	out := make([]protocol.DiskAdd, 0, len(adds))
	created := make([]string, 0, len(adds))
	for i, a := range adds {
		p := strings.TrimSpace(a.Path)
		if p == "" {
			for n := len(existing) + i; ; n++ {
				cand := filepath.Join(dir, fmt.Sprintf("%s-data%d.qcow2", vmName, n))
				if !used[filepath.Clean(cand)] {
					p = cand
					break
				}
			}
		}
		if !filepath.IsAbs(p) {
			return nil, created, fmt.Errorf("新增磁盘路径必须是绝对路径: %s", p)
		}
		used[filepath.Clean(p)] = true
		if _, err := os.Stat(p); os.IsNotExist(err) {
			if a.SizeGB <= 0 {
				return nil, created, fmt.Errorf("磁盘 %s 不存在，请先填写磁盘大小", p)
			}
			if !hasBinary("qemu-img") {
				return nil, created, fmt.Errorf("节点上没有 qemu-img，无法创建磁盘文件")
			}
			octx, cancel := context.WithTimeout(ctx, 120*time.Second)
			text, cerr := runCmd(octx, 120*time.Second, "qemu-img", "create", "-f", "qcow2", p, fmt.Sprintf("%dG", a.SizeGB))
			cancel()
			if cerr != nil {
				return nil, created, fmt.Errorf("创建磁盘 %s 失败: %v %s", p, cerr, strings.TrimSpace(text))
			}
			created = append(created, p)
		}
		out = append(out, protocol.DiskAdd{Path: p, SizeGB: a.SizeGB})
	}
	return out, created, nil
}

// removeFiles 删除文件列表（用于回滚本次新建的磁盘）。
func removeFiles(paths []string) {
	for _, p := range paths {
		_ = os.Remove(p)
	}
}

// removeDiskFiles 删除摘除磁盘的底层文件，返回删除成功的路径。
func removeDiskFiles(paths []string) []string {
	removed := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if err := os.Remove(p); err == nil {
			removed = append(removed, p)
		}
	}
	return removed
}

// defaultVMDir 返回新建磁盘的默认目录。
func defaultVMDir() string {
	if _, err := os.Stat("/vms"); err == nil {
		return "/vms"
	}
	return "/var/lib/libvirt/images"
}

var (
	reVCPU        = regexp.MustCompile(`(?s)(<vcpu[^>]*>)\s*\d+\s*(</vcpu>)`)
	reMemory      = regexp.MustCompile(`(?s)(<memory[^>]*unit='KiB'[^>]*>)\s*\d+\s*(</memory>)`)
	reCurMem      = regexp.MustCompile(`(?s)(<currentMemory[^>]*unit='KiB'[^>]*>)\s*\d+\s*(</currentMemory>)`)
	reDiskBlk     = regexp.MustCompile(`(?s)<disk\b[^>]*device=['"]disk['"][^>]*>.*?</disk>`)
	reDiskSrc     = regexp.MustCompile(`(<source\s+file=['"])[^'"]+(['"])`)
	reDiskSrcPath = regexp.MustCompile(`<source\s+file=['"]([^'"]+)['"]`)
	reDiskDev     = regexp.MustCompile(`target\s+dev=['"]([A-Za-z0-9]+)['"]`)
	reHostdevBlk  = regexp.MustCompile(`(?s)<hostdev\b[^>]*>.*?</hostdev>`)
	reIfaceBlk    = regexp.MustCompile(`(?s)<interface\b[^>]*>.*?</interface>`)
	reSrcBridge   = regexp.MustCompile(`(<source\s+bridge=['"])[^'"]*(['"])`)
	reSrcNetwork  = regexp.MustCompile(`(<source\s+network=['"])[^'"]*(['"])`)
	reModelType   = regexp.MustCompile(`(<model\s+type=['"])[^'"]*(['"])`)
	reGraphicsBlk = regexp.MustCompile(`(?s)<graphics\b[^>]*>.*?</graphics>|<graphics\b[^>]*/>`)
)

// patchDomainHardware 按需替换 XML 里的 vcpu / memory / 磁盘路径，并增删磁盘、网卡、直通设备。
func patchDomainHardware(xmlText string, req protocol.VMHardware) (string, error) {
	out := xmlText
	if req.VCPUs > 0 {
		if !reVCPU.MatchString(out) {
			return "", fmt.Errorf("虚机 XML 中没有 <vcpu> 节点，无法修改 vCPU")
		}
		out = reVCPU.ReplaceAllString(out, "${1}"+strconv.Itoa(req.VCPUs)+"${2}")
	}
	if req.MemoryMB > 0 {
		kib := strconv.FormatInt(req.MemoryMB*1024, 10)
		if !reMemory.MatchString(out) {
			return "", fmt.Errorf("虚机 XML 中没有 <memory> 节点，无法修改内存")
		}
		out = reMemory.ReplaceAllString(out, "${1}"+kib+"${2}")
		if reCurMem.MatchString(out) {
			out = reCurMem.ReplaceAllString(out, "${1}"+kib+"${2}")
		}
	}
	paths := make([]string, 0, len(req.Disks))
	for _, p := range req.Disks {
		paths = append(paths, strings.TrimSpace(p))
	}
	if len(paths) > 0 {
		blocks := reDiskBlk.FindAllStringIndex(out, -1)
		if len(blocks) > 0 {
			var b strings.Builder
			last := 0
			for i, span := range blocks {
				b.WriteString(out[last:span[0]])
				block := out[span[0]:span[1]]
				if i < len(paths) && paths[i] != "" {
					if !reDiskSrc.MatchString(block) {
						return "", fmt.Errorf("第 %d 块磁盘没有 source file，无法修改路径", i+1)
					}
					block = replaceAttrValue(block, reDiskSrc, paths[i])
				}
				b.WriteString(block)
				last = span[1]
			}
			b.WriteString(out[last:])
			out = b.String()
		}
	}
	var err error
	if out, err = removeDiskBlocks(out, req.DisksRemove); err != nil {
		return "", err
	}
	if out, err = addDiskBlocks(out, req.DisksAdd); err != nil {
		return "", err
	}
	if out, err = syncHostDevs(out, req.HostDevs); err != nil {
		return "", err
	}
	if out, err = syncNICs(out, req.NICs); err != nil {
		return "", err
	}
	if out, err = syncGraphics(out, req.Graphics); err != nil {
		return "", err
	}
	return out, nil
}

// syncGraphics 把图形接口改成 VNC / SPICE（nil 表示不修改）。
func syncGraphics(xmlText string, g *protocol.VMGraphics) (string, error) {
	if g == nil {
		return xmlText, nil
	}
	typ := strings.ToLower(strings.TrimSpace(g.Type))
	if typ != "vnc" && typ != "spice" {
		return "", fmt.Errorf("图形接口只支持 vnc / spice")
	}
	port := ""
	autoport := "yes"
	if g.Port > 0 {
		port = fmt.Sprintf(" port='%d'", g.Port)
		autoport = "no"
	}
	block := fmt.Sprintf("<graphics type='%s'%s autoport='%s' listen='127.0.0.1'>\n      <listen type='address' address='127.0.0.1'/>\n    </graphics>", typ, port, autoport)
	if reGraphicsBlk.MatchString(xmlText) {
		return reGraphicsBlk.ReplaceAllString(xmlText, block), nil
	}
	if !strings.Contains(xmlText, "</devices>") {
		return "", fmt.Errorf("虚机 XML 中没有 <devices>，无法添加图形接口")
	}
	return strings.Replace(xmlText, "</devices>", "    "+block+"\n  </devices>", 1), nil
}

// removeDiskBlocks 从 XML 里摘除指定路径的磁盘（只处理 device='disk'，不动光驱）。
func removeDiskBlocks(xmlText string, paths []string) (string, error) {
	drop := make(map[string]bool, len(paths))
	for _, p := range paths {
		if p = strings.TrimSpace(p); p != "" {
			drop[filepath.Clean(p)] = true
		}
	}
	if len(drop) == 0 {
		return xmlText, nil
	}
	removed := 0
	out := reDiskBlk.ReplaceAllStringFunc(xmlText, func(block string) string {
		m := reDiskSrcPath.FindStringSubmatch(block)
		if len(m) < 2 || !drop[filepath.Clean(m[1])] {
			return block
		}
		removed++
		return ""
	})
	if removed == 0 {
		return "", fmt.Errorf("没有找到要摘除的磁盘")
	}
	return out, nil
}

// addDiskBlocks 把新增磁盘追加到 <devices> 里，target 自动选空闲的 vdX。
func addDiskBlocks(xmlText string, adds []protocol.DiskAdd) (string, error) {
	if len(adds) == 0 {
		return xmlText, nil
	}
	if !strings.Contains(xmlText, "</devices>") {
		return "", fmt.Errorf("虚机 XML 中没有 <devices> 节点，无法新增磁盘")
	}
	used := make(map[string]bool, 8)
	for _, m := range reDiskDev.FindAllStringSubmatch(xmlText, -1) {
		if len(m) > 1 {
			used[strings.ToLower(m[1])] = true
		}
	}
	var b strings.Builder
	for _, a := range adds {
		dev := nextFreeDev(used, "vd")
		if dev == "" {
			return "", fmt.Errorf("磁盘槽位已用尽，无法新增磁盘")
		}
		used[dev] = true
		b.WriteString(fmt.Sprintf("\n    <disk type='file' device='disk'>\n      <driver name='qemu' type='qcow2'/>\n      <source file='%s'/>\n      <target dev='%s' bus='virtio'/>\n    </disk>", xmlAttr(a.Path), dev))
	}
	return strings.Replace(xmlText, "</devices>", b.String()+"\n  </devices>", 1), nil
}

// nextFreeDev 返回前缀下第一个空闲的磁盘设备名（vda / vdb ...）。
func nextFreeDev(used map[string]bool, prefix string) string {
	for c := 'a'; c <= 'z'; c++ {
		dev := prefix + string(c)
		if !used[dev] {
			return dev
		}
	}
	return ""
}

// syncHostDevs 把 XML 里的直通设备同步为期望列表（nil 表示不修改）。
func syncHostDevs(xmlText string, desired []protocol.HostDev) (string, error) {
	if desired == nil {
		return xmlText, nil
	}
	want := make(map[string]protocol.HostDev, len(desired))
	for _, h := range desired {
		k := hostDevKey(h)
		if k == "" {
			return "", fmt.Errorf("直通设备需要填写 PCI 地址或 vendor:device")
		}
		want[k] = h
	}
	if !strings.Contains(xmlText, "</devices>") && len(desired) > 0 {
		return "", fmt.Errorf("虚机 XML 中没有 <devices> 节点，无法新增直通设备")
	}
	kept := make(map[string]bool, len(desired))
	out := reHostdevBlk.ReplaceAllStringFunc(xmlText, func(block string) string {
		k := hostDevBlockKey(block)
		if k == "" || !validHostDevKey(k) {
			return block // 解析不出来的设备保持原样，避免误删
		}
		if _, ok := want[k]; ok && !kept[k] {
			kept[k] = true
			return block
		}
		return ""
	})
	var add strings.Builder
	for _, h := range desired {
		k := hostDevKey(h)
		if kept[k] {
			continue
		}
		kept[k] = true
		block, err := hostDevXML(h)
		if err != nil {
			return "", err
		}
		add.WriteString("\n" + block)
	}
	if add.Len() > 0 {
		out = strings.Replace(out, "</devices>", add.String()+"\n  </devices>", 1)
	}
	return out, nil
}

// validHostDevKey 过滤无法匹配的空键。
func validHostDevKey(k string) bool {
	return k != "" && k != "pci:" && k != "vend:"
}

// hostDevBlockKey 解析 XML 里单个 <hostdev> 块的匹配键。
func hostDevBlockKey(block string) string {
	var h domHostdevXML
	if err := xml.Unmarshal([]byte(block), &h); err != nil {
		return ""
	}
	return hostDevKey(protocol.HostDev{
		Type:     h.Type,
		Address:  pciAddress(h.Source.Address.Domain, h.Source.Address.Bus, h.Source.Address.Slot, h.Source.Address.Function),
		VendorID: normPCIHint(h.Source.Vendor.ID),
		DeviceID: normPCIHint(h.Source.Product.ID),
	})
}

// hostDevKey 返回直通设备的匹配键：优先 PCI 地址，其次 vendor:device。
func hostDevKey(h protocol.HostDev) string {
	if addr := normalizeHostDevAddr(h.Address); addr != "" {
		if isVendorDevice(addr) {
			return "vend:" + strings.ToLower(addr)
		}
		return "pci:" + addr
	}
	v, d := normPCIHint(h.VendorID), normPCIHint(h.DeviceID)
	if v == "" {
		return ""
	}
	if isVendorDevice(v) && d == "" { // 兼容把 10de:2684 整体放在 VendorID 的老数据
		return "vend:" + v
	}
	if d == "" {
		return ""
	}
	return "vend:" + v + ":" + d
}

// normalizeHostDevAddr 把 3b:00、0000:3b:00 这类写法补成 0000:3b:00.0。
func normalizeHostDevAddr(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return ""
	}
	if isVendorDevice(s) {
		return s
	}
	parts := strings.Split(s, ":")
	switch len(parts) {
	case 2: // bus:slot[.fn]
		s = "0000:" + s
	case 3: // domain:bus:slot[.fn]
	default:
		return s
	}
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// hostDevXML 生成一个 <hostdev> 直通设备定义。
func hostDevXML(h protocol.HostDev) (string, error) {
	typ := strings.TrimSpace(h.Type)
	if typ == "" {
		typ = "pci"
	}
	// USB 直通不需要 vfio 驱动绑定
	driver := "\n      <driver name='vfio'/>"
	if typ == "usb" {
		driver = ""
	}
	addr := normalizeHostDevAddr(h.Address)
	if addr != "" && !isVendorDevice(addr) {
		parts := strings.Split(strings.TrimPrefix(addr, "0000:"), ":")
		if len(parts) != 2 {
			return "", fmt.Errorf("PCI 地址格式错误: %s", h.Address)
		}
		bus, err1 := strconv.ParseUint(parts[0], 16, 8)
		slotFn := strings.SplitN(parts[1], ".", 2)
		slot, err2 := strconv.ParseUint(slotFn[0], 16, 8)
		fn := uint64(0)
		if len(slotFn) == 2 {
			var err3 error
			fn, err3 = strconv.ParseUint(slotFn[1], 16, 8)
			if err3 != nil {
				return "", fmt.Errorf("PCI 地址格式错误: %s", h.Address)
			}
		}
		if err1 != nil || err2 != nil {
			return "", fmt.Errorf("PCI 地址格式错误: %s", h.Address)
		}
		return fmt.Sprintf("<hostdev mode='subsystem' type='%s' managed='yes'>%s\n      <source>\n        <address domain='0x0000' bus='0x%02x' slot='0x%02x' function='0x%x'/>\n      </source>\n    </hostdev>", xmlAttr(typ), driver, bus, slot, fn), nil
	}
	v, d := normPCIHint(h.VendorID), normPCIHint(h.DeviceID)
	if isVendorDevice(addr) {
		v, d = strings.Split(addr, ":")[0], strings.Split(addr, ":")[1]
	}
	if v == "" || d == "" {
		return "", fmt.Errorf("直通设备需要填写 PCI 地址或 vendor:device")
	}
	return fmt.Sprintf("<hostdev mode='subsystem' type='%s' managed='yes'>%s\n      <source>\n        <vendor id='0x%s'/>\n        <product id='0x%s'/>\n      </source>\n    </hostdev>", xmlAttr(typ), driver, v, d), nil
}

// syncNICs 把 XML 里的网卡同步为期望列表（nil 表示不修改）：按 MAC 对齐，
// 带 MAC 的为已有网卡（改网桥 / 型号），MAC 为空的为新增网卡。
func syncNICs(xmlText string, desired []protocol.NIC) (string, error) {
	if desired == nil {
		return xmlText, nil
	}
	d, err := parseDomainXML(xmlText)
	if err != nil {
		return "", err
	}
	exist := d.nics()
	want := make(map[string]protocol.NIC, len(desired))
	for _, n := range desired {
		if mac := strings.ToLower(strings.TrimSpace(n.MAC)); mac != "" {
			want[mac] = n
		}
	}
	// 期望列表里一个现有网卡的 MAC 都没有，说明调用方没拿到网卡明细，
	// 直接按列表重建会把网卡全部删掉，这里拒绝执行。
	if len(exist) > 0 && len(want) == 0 {
		return "", fmt.Errorf("没有匹配到现有网卡（MAC），请先刷新节点清单再修改网卡")
	}
	blocks := reIfaceBlk.FindAllStringIndex(xmlText, -1)
	var b strings.Builder
	last := 0
	for i, span := range blocks {
		b.WriteString(xmlText[last:span[0]])
		block := xmlText[span[0]:span[1]]
		mac := ""
		if i < len(exist) {
			mac = exist[i].MAC
		}
		n, keep := want[mac]
		if mac == "" { // 匹配不上 MAC 的网卡保持原样，避免误删
			keep = true
		}
		if keep {
			b.WriteString(patchIfaceBlock(block, n))
		}
		last = span[1]
	}
	b.WriteString(xmlText[last:])
	out := b.String()
	var add strings.Builder
	for _, n := range desired {
		if strings.TrimSpace(n.MAC) != "" {
			continue
		}
		block, err := nicXML(n)
		if err != nil {
			return "", err
		}
		add.WriteString("\n" + block)
	}
	if add.Len() > 0 {
		if !strings.Contains(out, "</devices>") {
			return "", fmt.Errorf("虚机 XML 中没有 <devices> 节点，无法新增网卡")
		}
		out = strings.Replace(out, "</devices>", add.String()+"\n  </devices>", 1)
	}
	return out, nil
}

// patchIfaceBlock 修改已有网卡的网桥 / 型号。
func patchIfaceBlock(block string, n protocol.NIC) string {
	if bridge := strings.TrimSpace(n.Bridge); bridge != "" {
		switch {
		case reSrcNetwork.MatchString(block):
			block = replaceAttrValue(block, reSrcNetwork, bridge)
		case reSrcBridge.MatchString(block):
			block = replaceAttrValue(block, reSrcBridge, bridge)
		}
	}
	if model := strings.TrimSpace(n.Model); model != "" && reModelType.MatchString(block) {
		block = replaceAttrValue(block, reModelType, model)
	}
	return block
}

// nicXML 生成一块新网卡的定义。
func nicXML(n protocol.NIC) (string, error) {
	bridge := strings.TrimSpace(n.Bridge)
	if bridge == "" {
		return "", fmt.Errorf("新增网卡需要选择网桥 / 网络")
	}
	typ := strings.TrimSpace(n.Type)
	if typ != "" && typ != "bridge" && typ != "network" {
		typ = "bridge"
	}
	if typ == "" {
		typ = "bridge"
	}
	model := strings.TrimSpace(n.Model)
	if model == "" {
		model = "virtio"
	}
	src := fmt.Sprintf("bridge='%s'", xmlAttr(bridge))
	if typ == "network" {
		src = fmt.Sprintf("network='%s'", xmlAttr(bridge))
	}
	return fmt.Sprintf("<interface type='%s'>\n      <source %s/>\n      <model type='%s'/>\n    </interface>", typ, src, xmlAttr(model)), nil
}

// replaceAttrValue 替换正则第 1 组之后的属性值，避免替换串里的 $ 被当成引用。
func replaceAttrValue(block string, re *regexp.Regexp, val string) string {
	return re.ReplaceAllStringFunc(block, func(m string) string {
		sm := re.FindStringSubmatch(m)
		if len(sm) < 3 {
			return m
		}
		return sm[1] + xmlAttr(val) + sm[2]
	})
}

// xmlAttr 转义 XML 属性值。
func xmlAttr(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "'", "&apos;", `"`, "&quot;").Replace(s)
}

// resolveHostDevs 补全直通设备的型号与缺失的 vendor/device id。
func resolveHostDevs(ctx context.Context, devs []protocol.HostDev) []protocol.HostDev {
	if len(devs) == 0 {
		return devs
	}
	idx := pciDevices(ctx)
	for i := range devs {
		d := &devs[i]
		info, ok := idx[d.Address]
		if !ok && d.VendorID != "" {
			info, ok = idx[strings.ToLower(d.VendorID)+":"+strings.ToLower(d.DeviceID)]
		}
		if !ok {
			continue
		}
		if d.Name == "" {
			d.Name = info.Name
		}
		if d.VendorID == "" {
			d.VendorID = info.VendorID
		}
		if d.DeviceID == "" {
			d.DeviceID = info.DeviceID
		}
	}
	return devs
}

// hasQGA 判断虚机是否已配置 qemu-guest-agent 通道。
func (d *domainXML) hasQGA() bool {
	for _, ch := range d.Channels {
		if ch.Target.Name == qgaChannelName {
			return true
		}
	}
	return false
}

func parseDomainXML(text string) (*domainXML, error) {
	var d domainXML
	if err := xml.Unmarshal([]byte(text), &d); err != nil {
		return nil, err
	}
	return &d, nil
}

// domainXMLOf 读取虚机 XML，失败返回 nil。
func domainXMLOf(ctx context.Context, name string) *domainXML {
	out, err := runVirsh(ctx, "dumpxml", name)
	if err != nil {
		return nil
	}
	d, err := parseDomainXML(out)
	if err != nil {
		return nil
	}
	return d
}

/* ---------------- 网桥 ---------------- */

type networkXML struct {
	Name    string `xml:"name"`
	Forward struct {
		Mode string `xml:"mode,attr"`
	} `xml:"forward"`
	Bridge struct {
		Name string `xml:"name,attr"`
		STP  string `xml:"stp,attr"`
	} `xml:"bridge"`
	IP struct {
		Address string `xml:"address,attr"`
		Netmask string `xml:"netmask,attr"`
		Prefix  int    `xml:"prefix,attr"`
		DHCP    struct {
			Ranges []struct {
				Start string `xml:"start,attr"`
				End   string `xml:"end,attr"`
			} `xml:"range"`
		} `xml:"dhcp"`
	} `xml:"ip"`
}

// collectBridges 采集宿主机网桥：libvirt 网络 + 内核网桥，并标注成员接口与挂载的虚机。
func collectBridges(ctx context.Context, vms []protocol.VM, ifaces []protocol.Iface) []protocol.Bridge {
	out := make([]protocol.Bridge, 0, 8)
	seen := make(map[string]bool, 8)

	// 网桥成员接口：优先 sysfs 的 master 关系，缺失时退回 brctl show。
	var brctlMap map[string][]string
	portsOf := func(dev string) []string {
		var ps []string
		for _, it := range ifaces {
			if dev != "" && it.Master == dev {
				ps = append(ps, it.Name)
			}
		}
		if len(ps) == 0 && dev != "" {
			if brctlMap == nil {
				brctlMap = brctlPorts(ctx)
			}
			ps = brctlMap[dev]
		}
		return ps
	}

	if names, err := runVirsh(ctx, "net-list", "--all", "--name"); err == nil {
		for _, line := range strings.Split(names, "\n") {
			name := strings.TrimSpace(line)
			if name == "" {
				continue
			}
			b := protocol.Bridge{Name: name, Type: "network", Device: name, Active: true}
			if info, err := runVirsh(ctx, "net-info", name); err == nil {
				kv := parseKV(info)
				b.Active = strings.EqualFold(kv["Active"], "yes")
				b.Autostart = strings.EqualFold(kv["Autostart"], "yes")
			}
			if x, err := runVirsh(ctx, "net-dumpxml", name); err == nil {
				var nx networkXML
				if xml.Unmarshal([]byte(x), &nx) == nil {
					if nx.Bridge.Name != "" {
						b.Device = nx.Bridge.Name
					}
					b.Mode = nx.Forward.Mode
					b.STP = strings.EqualFold(nx.Bridge.STP, "yes")
					b.Subnet = ipPrefix(nx.IP.Address, nx.IP.Netmask, nx.IP.Prefix)
					if len(nx.IP.DHCP.Ranges) > 0 {
						b.DHCP = nx.IP.DHCP.Ranges[0].Start + "-" + nx.IP.DHCP.Ranges[0].End
					}
				}
			}
			if b.Mode == "" {
				b.Mode = "isolated"
			}
			if b.Device != "" {
				b.Addresses = bridgeAddresses(ctx, b.Device)
			}
			b.Ports = portsOf(b.Device)
			b.Purpose = bridgePurpose(b.Name, b.Device)
			seen[b.Name] = true
			seen[b.Device] = true
			out = append(out, b)
		}
	}

	// 宿主机上手工创建的内核网桥（如 br0 / br-ex）：来自接口清单。
	for _, it := range ifaces {
		if it.Kind != "bridge" || seen[it.Name] {
			continue
		}
		seen[it.Name] = true
		out = append(out, protocol.Bridge{
			Name:      it.Name,
			Device:    it.Name,
			Type:      "bridge",
			Mode:      "bridge",
			Active:    it.State == "UP",
			Addresses: it.Addrs,
			Ports:     portsOf(it.Name),
			Purpose:   bridgePurpose(it.Name),
		})
	}

	// sysfs 不可用时退回 ip link 探测网桥设备。
	if len(out) == 0 && hasBinary("ip") {
		octx, cancel := context.WithTimeout(ctx, 10*time.Second)
		out2, err := exec.CommandContext(octx, "ip", "-o", "link", "show", "type", "bridge").Output()
		cancel()
		if err == nil {
			for _, line := range strings.Split(string(out2), "\n") {
				fields := strings.Fields(line)
				if len(fields) < 2 {
					continue
				}
				dev := strings.TrimSuffix(fields[1], ":")
				if i := strings.IndexByte(dev, '@'); i > 0 {
					dev = dev[:i]
				}
				if dev == "" || seen[dev] {
					continue
				}
				seen[dev] = true
				out = append(out, protocol.Bridge{
					Name:      dev,
					Device:    dev,
					Type:      "bridge",
					Mode:      "bridge",
					Active:    strings.Contains(line, "UP"),
					Addresses: bridgeAddresses(ctx, dev),
					Ports:     portsOf(dev),
					Purpose:   bridgePurpose(dev),
				})
			}
		}
	}

	// 标注每台虚机挂载的网桥：成员接口对应的 vnetX 优先，其次看虚机 XML 里的网络名。
	portOwner := make(map[string]string, len(ifaces))
	for _, it := range ifaces {
		if it.VM != "" {
			portOwner[it.Name] = it.VM
		}
	}
	for i := range out {
		names := make(map[string]bool, 4)
		var attached []string
		add := func(name string) {
			if name != "" && !names[name] {
				names[name] = true
				attached = append(attached, name)
			}
		}
		for _, p := range out[i].Ports {
			add(portOwner[p])
		}
		for _, vm := range vms {
			for _, n := range vm.Networks {
				if n == out[i].Name || n == out[i].Device {
					add(vm.Name)
					break
				}
			}
		}
		out[i].VMs = attached
	}
	return out
}

// bridgePurpose 依据网桥 / 网络名称推断网络性质：
// mgmt（带外管理 / BMC）、storage（存储）、compute（计算 / 高速互联），其余按业务网络处理。
func bridgePurpose(names ...string) string {
	has := func(keys ...string) bool {
		for _, n := range names {
			l := strings.ToLower(strings.TrimSpace(n))
			if l == "" {
				continue
			}
			for _, k := range keys {
				if strings.Contains(l, k) {
					return true
				}
			}
		}
		return false
	}
	switch {
	case has("bmc", "ipmi", "idrac", "ilo", "mgmt", "manage", "oob"):
		return "mgmt"
	case has("stor", "san", "nas", "iscsi", "nfs", "ceph", "sds"):
		return "storage"
	case has("compute", "comp", "mig", "gpu", "rdma", "infiniband", "fabric", "vxlan", "overlay", "tenant"):
		return "compute"
	}
	// ib0 / ib1 这类 InfiniBand 接口按计算网络处理
	for _, n := range names {
		if l := strings.ToLower(n); strings.HasPrefix(l, "ib") && len(l) > 2 && l[2] >= '0' && l[2] <= '9' {
			return "compute"
		}
	}
	return "business"
}

// bridgeAddresses 返回网桥设备上的 IPv4 地址。
func bridgeAddresses(ctx context.Context, dev string) []string {
	if dev == "" || !hasBinary("ip") {
		return nil
	}
	octx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	out, err := exec.CommandContext(octx, "ip", "-o", "-4", "addr", "show", "dev", dev).Output()
	if err != nil {
		return nil
	}
	var addrs []string
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		for i, f := range fields {
			if f == "inet" && i+1 < len(fields) {
				addrs = append(addrs, fields[i+1])
			}
		}
	}
	return addrs
}

func ipPrefix(addr, netmask string, prefix int) string {
	if addr == "" {
		return ""
	}
	if prefix > 0 {
		return fmt.Sprintf("%s/%d", addr, prefix)
	}
	if netmask != "" {
		return addr + "/" + netmask
	}
	return addr
}

/* ---------------- 存储 ---------------- */

type poolXML struct {
	Type   string `xml:"type,attr"`
	Name   string `xml:"name"`
	Target struct {
		Path string `xml:"path"`
	} `xml:"target"`
	Source struct {
		Name string `xml:"name"`
		Host struct {
			Name string `xml:"name,attr"`
		} `xml:"host"`
		Dir    string `xml:"dir"`
		Device struct {
			Path string `xml:"path,attr"`
		} `xml:"device"`
	} `xml:"source"`
}

// collectPools 采集宿主机存储：libvirt 存储池（dir / logical / netfs / fs），
// 若没有任何存储池则回退到宿主机探测（本地目录、NFS 挂载、LVM 卷组）。
func collectPools(ctx context.Context) []protocol.Pool {
	out := make([]protocol.Pool, 0, 8)
	listed := false
	if details, err := runVirsh(ctx, "pool-list", "--all", "--details"); err == nil {
		for _, p := range parsePoolList(details) {
			listed = true
			p.Managed = true
			if x, err := runVirsh(ctx, "pool-dumpxml", p.Name); err == nil {
				var px poolXML
				if xml.Unmarshal([]byte(x), &px) == nil {
					if px.Type != "" {
						p.Type = px.Type
					}
					if px.Target.Path != "" {
						p.Target = px.Target.Path
					}
					switch p.Type {
					case "netfs", "fs":
						host := px.Source.Host.Name
						if host != "" {
							p.Source = host + ":" + px.Source.Dir
						} else {
							p.Source = px.Source.Dir
						}
					case "logical":
						p.Source = "/dev/" + px.Source.Name
					case "dir":
						if px.Source.Dir != "" {
							p.Source = px.Source.Dir
						}
					}
				}
			}
			p.Volumes = listVolumes(ctx, p.Name, 60)
			out = append(out, p)
		}
	}
	if listed {
		return out
	}
	return probeHostStorage(ctx)
}

// parsePoolList 解析 `virsh pool-list --all --details` 的表格输出。
func parsePoolList(text string) []protocol.Pool {
	var out []protocol.Pool
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || strings.HasPrefix(fields[0], "-") || strings.EqualFold(fields[0], "Name") {
			continue
		}
		p := protocol.Pool{Name: fields[0], State: fields[1]}
		p.Autostart = strings.EqualFold(fields[2], "yes")
		rest := fields[4:]
		for i := 0; i+1 < len(rest); i += 2 {
			gb := parseSizeToGB(rest[i] + " " + rest[i+1])
			switch i {
			case 0:
				p.CapacityGB = gb
			case 2:
				p.AllocGB = gb
			case 4:
				p.AvailGB = gb
			}
		}
		out = append(out, p)
	}
	return out
}

// listVolumes 列出存储池里的卷（最多 limit 个）。
func listVolumes(ctx context.Context, pool string, limit int) []protocol.Volume {
	out, err := runVirsh(ctx, "vol-list", pool, "--details")
	if err != nil {
		return nil
	}
	var vols []protocol.Volume
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || strings.HasPrefix(fields[0], "-") || strings.EqualFold(fields[0], "Name") {
			continue
		}
		v := protocol.Volume{Name: fields[0], Path: fields[1], Format: fields[2]}
		for i := 3; i+1 < len(fields); i += 2 {
			gb := parseSizeToGB(fields[i] + " " + fields[i+1])
			if i == 3 {
				v.CapacityGB = gb
			} else {
				v.AllocGB = gb
			}
		}
		vols = append(vols, v)
		if len(vols) >= limit {
			break
		}
	}
	return vols
}

// probeHostStorage 在没有任何 libvirt 存储池时，直接探测宿主机目录 / NFS / LVM。
func probeHostStorage(ctx context.Context) []protocol.Pool {
	out := make([]protocol.Pool, 0, 8)
	if hasBinary("df") {
		octx, cancel := context.WithTimeout(ctx, 10*time.Second)
		raw, err := exec.CommandContext(octx, "df", "-P", "-T").Output()
		cancel()
		if err == nil {
			for i, line := range strings.Split(string(raw), "\n") {
				if i == 0 {
					continue
				}
				fields := strings.Fields(line)
				if len(fields) < 7 {
					continue
				}
				fstype := fields[1]
				target := fields[6]
				if !strings.HasPrefix(target, "/") ||
					strings.HasPrefix(target, "/boot") || strings.HasPrefix(target, "/snap") ||
					strings.HasPrefix(target, "/sys") || strings.HasPrefix(target, "/proc") ||
					strings.HasPrefix(target, "/dev") || strings.HasPrefix(target, "/run") {
					continue
				}
				kind := "dir"
				if strings.HasPrefix(fstype, "nfs") {
					kind = "netfs"
				} else if fstype != "ext4" && fstype != "xfs" && fstype != "btrfs" && fstype != "zfs" {
					continue
				}
				p := protocol.Pool{
					Name:       target,
					Type:       kind,
					Target:     target,
					Source:     fields[0],
					State:      "running",
					CapacityGB: parseSizeToGB(fields[2] + "K"),
					AvailGB:    parseSizeToGB(fields[4] + "K"),
					Managed:    false,
				}
				p.AllocGB = p.CapacityGB - p.AvailGB
				if p.AllocGB < 0 {
					p.AllocGB = 0
				}
				out = append(out, p)
			}
		}
	}
	// LVM 卷组
	if hasBinary("vgs") {
		octx, cancel := context.WithTimeout(ctx, 10*time.Second)
		raw, err := exec.CommandContext(octx, "vgs", "--noheadings", "--units", "g",
			"-o", "vg_name,vg_size,vg_free").Output()
		cancel()
		if err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				fields := strings.Fields(line)
				if len(fields) < 3 {
					continue
				}
				out = append(out, protocol.Pool{
					Name:       "lvm:" + fields[0],
					Type:       "logical",
					Target:     "/dev/" + fields[0],
					Source:     "/dev/" + fields[0],
					State:      "running",
					CapacityGB: parseSizeToGB(strings.TrimSuffix(fields[1], "g") + " GiB"),
					AvailGB:    parseSizeToGB(strings.TrimSuffix(fields[2], "g") + " GiB"),
					Managed:    false,
				})
			}
		}
	}
	return out
}

// parseSizeToGB 把 "48.83 GiB" / "1024 MiB" / "10G" 之类的容量换算成 GB。
func parseSizeToGB(s string) int64 {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) == 0 {
		return 0
	}
	raw := fields[0]
	num := 0.0
	unit := ""
	for i, r := range raw {
		if (r >= '0' && r <= '9') || r == '.' || r == '-' {
			continue
		}
		num, _ = strconv.ParseFloat(raw[:i], 64)
		unit = strings.ToUpper(raw[i:])
		break
	}
	if unit == "" {
		num, _ = strconv.ParseFloat(raw, 64)
		if len(fields) > 1 {
			unit = strings.ToUpper(fields[1])
		}
	}
	// GiB / MiB / TB 之类统一成首字母
	unit = strings.TrimSuffix(strings.TrimSuffix(unit, "B"), "I")
	switch unit {
	case "K":
		return int64(num / (1024 * 1024))
	case "M":
		return int64(num / 1024)
	case "T":
		return int64(num * 1024)
	case "P":
		return int64(num * 1024 * 1024)
	default:
		return int64(num)
	}
}

/* ---------------- 虚拟机生命周期 ---------------- */

var vmNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)

// createVM 通过 virt-install 创建一台虚拟机。
func createVM(parent context.Context, req protocol.VMCreateReq) protocol.VMCreateResp {
	resp := protocol.VMCreateResp{Name: req.Name}
	name := strings.TrimSpace(req.Name)
	if !vmNameRe.MatchString(name) {
		resp.ExitCode = -1
		resp.Output = "虚机名只能包含字母、数字、点、下划线和短横线，且以字母或数字开头"
		return resp
	}
	if !hasBinary("virt-install") {
		resp.ExitCode = -1
		resp.Output = "节点上没有 virt-install，请先安装 virtinst（apt install virtinst / yum install virt-install）"
		return resp
	}
	if req.VCPUs <= 0 {
		req.VCPUs = 2
	}
	if req.MemoryMB <= 0 {
		req.MemoryMB = 2048
	}
	if req.DiskSizeGB <= 0 {
		req.DiskSizeGB = 20
	}

	ctx, cancel := context.WithTimeout(parent, 300*time.Second)
	defer cancel()

	diskPath := strings.TrimSpace(req.DiskPath)
	if diskPath == "" {
		dir := poolTarget(ctx, req.Pool)
		if dir == "" {
			// 未指定存储池时优先落到标准目录 /vms -> /data/vms
			if _, err := os.Stat("/vms"); err == nil {
				dir = "/vms"
			}
		}
		if dir == "" {
			dir = "/var/lib/libvirt/images"
		}
		diskPath = filepath.Join(dir, name+".qcow2")
	}
	resp.DiskPath = diskPath
	if _, err := os.Stat(diskPath); os.IsNotExist(err) {
		out, cerr := runCmd(ctx, 120*time.Second, "qemu-img", "create", "-f", "qcow2", diskPath,
			fmt.Sprintf("%dG", req.DiskSizeGB))
		if cerr != nil {
			resp.ExitCode = -1
			resp.Output = "创建磁盘失败: " + cerr.Error() + "\n" + out
			return resp
		}
	}

	args := []string{"--connect", "qemu:///system",
		"--name", name,
		"--memory", strconv.FormatInt(req.MemoryMB, 10),
		"--vcpus", strconv.Itoa(req.VCPUs),
		"--disk", "path=" + diskPath + ",format=qcow2,bus=virtio,cache=none",
		"--graphics", "vnc,listen=127.0.0.1",
		"--noautoconsole",
	}
	if net := networkArg(ctx, req.Network); net != "" {
		args = append(args, "--network", net)
	}
	if req.MAC != "" {
		args = append(args, "--mac", req.MAC)
	}
	if req.OSVariant != "" {
		args = append(args, "--os-variant", req.OSVariant)
	}
	if iso := strings.TrimSpace(req.ISO); iso != "" {
		args = append(args, "--cdrom", iso, "--boot", "cdrom,hd")
	} else {
		args = append(args, "--import", "--boot", "hd")
	}
	if req.Autostart {
		args = append(args, "--autostart")
	}

	out, err := runCmd(ctx, 280*time.Second, "virt-install", args...)
	resp.Output = out
	if err != nil {
		resp.ExitCode = -1
		var ee *exec.ExitError
		if asExitError(err, &ee) {
			resp.ExitCode = ee.ExitCode()
		}
		return resp
	}
	if !req.Start {
		_, _ = runVirsh(ctx, "destroy", name)
	}
	resp.State = vmState(ctx, name)
	return resp
}

// networkArg 把网桥 / 网络名转换成 virt-install 的 --network 参数。
func networkArg(ctx context.Context, net string) string {
	net = strings.TrimSpace(net)
	if net == "" {
		return "network=default,model=virtio"
	}
	if strings.HasPrefix(net, "bridge:") {
		return "bridge=" + strings.TrimPrefix(net, "bridge:") + ",model=virtio"
	}
	if _, err := runVirsh(ctx, "net-info", net); err == nil {
		return "network=" + net + ",model=virtio"
	}
	return "bridge=" + net + ",model=virtio"
}

// poolTarget 返回存储池的目录路径。
func poolTarget(ctx context.Context, pool string) string {
	pool = strings.TrimSpace(pool)
	if pool == "" {
		return ""
	}
	if x, err := runVirsh(ctx, "pool-dumpxml", pool); err == nil {
		var px poolXML
		if xml.Unmarshal([]byte(x), &px) == nil && px.Target.Path != "" {
			return px.Target.Path
		}
	}
	if strings.HasPrefix(pool, "/") {
		return pool
	}
	return ""
}

// deleteVM 删除虚拟机：undefine（可选连同磁盘文件一起删除）。
func deleteVM(parent context.Context, req protocol.VMDeleteReq) protocol.VMDeleteResp {
	resp := protocol.VMDeleteResp{}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		resp.ExitCode = -1
		resp.Output = "虚机名不能为空"
		return resp
	}
	ctx, cancel := context.WithTimeout(parent, 180*time.Second)
	defer cancel()

	state := strings.ToLower(vmState(ctx, name))
	if strings.HasPrefix(state, "running") || strings.HasPrefix(state, "paused") || strings.HasPrefix(state, "paus") {
		if !req.Force {
			resp.ExitCode = -1
			resp.Output = "虚机正在运行，请先关机或勾选强制销毁"
			return resp
		}
		if out, err := runVirsh(ctx, "destroy", name); err != nil {
			resp.ExitCode = -1
			resp.Output = "销毁失败: " + out
			return resp
		}
	}

	var disks []string
	if req.RemoveDisks {
		disks = vmDisks(ctx, name)
	}

	out, err := runVirsh(ctx, "undefine", name, "--nvram", "--managed-save")
	if err != nil {
		out2, err2 := runVirsh(ctx, "undefine", name)
		if err2 != nil {
			resp.ExitCode = -1
			resp.Output = "删除虚机定义失败: " + out + out2
			return resp
		}
	}
	resp.Output = out

	if req.RemoveDisks {
		var msgs []string
		for _, p := range disks {
			if !filepath.IsAbs(p) {
				continue
			}
			if rerr := os.Remove(p); rerr != nil {
				msgs = append(msgs, fmt.Sprintf("删除 %s 失败: %v", p, rerr))
				continue
			}
			resp.Removed = append(resp.Removed, p)
		}
		if len(msgs) > 0 {
			resp.Output += "\n" + strings.Join(msgs, "\n")
		}
	}
	return resp
}

// vmDisks 返回虚机的磁盘文件路径。
func vmDisks(ctx context.Context, name string) []string {
	if d := domainXMLOf(ctx, name); d != nil {
		return d.disks()
	}
	return nil
}

/* ---------------- qemu-guest-agent ---------------- */

// qgaStatus 检查虚机是否已配置 / 已运行 qemu-guest-agent。
func qgaStatus(ctx context.Context, name string) protocol.QGAResp {
	resp := protocol.QGAResp{}
	d := domainXMLOf(ctx, name)
	if d == nil {
		resp.ExitCode = -1
		resp.Output = "读取虚机 XML 失败"
		return resp
	}
	resp.Configured = d.hasQGA()
	if !resp.Configured {
		resp.Hint = "虚机还没有 qemu-guest-agent 通道，可点击「安装 / 配置」自动添加"
		return resp
	}
	state := strings.ToLower(vmState(ctx, name))
	if !strings.HasPrefix(state, "running") {
		resp.Hint = "虚机未运行，启动后可再次检测 guest 内是否已安装 qemu-guest-agent"
		return resp
	}
	out, err := runVirsh(ctx, "qemu-agent-command", name, "--timeout", "4", `{"execute":"guest-ping"}`)
	if err != nil {
		resp.Hint = "通道已配置，但 guest 内未运行 qemu-guest-agent（可点击「安装」）"
		resp.Output = strings.TrimSpace(out)
		return resp
	}
	resp.Running = true
	resp.Output = strings.TrimSpace(out)
	return resp
}

// qgaPing 用 guest-ping 判断 guest 内的 qemu-guest-agent 是否真的在运行。
func qgaPing(ctx context.Context, name string, timeout time.Duration) bool {
	_, err := runVirsh(ctx, "qemu-agent-command", name, "--timeout", strconv.Itoa(int(timeout.Seconds())), `{"execute":"guest-ping"}`)
	return err == nil
}

// qgaOSInfo 通过 guest-get-osinfo 读取 guest 的操作系统名称与版本（如 Ubuntu 22.04.3 LTS）。
func qgaOSInfo(ctx context.Context, name string, timeout time.Duration) (string, string) {
	out, err := runVirsh(ctx, "qemu-agent-command", name, "--timeout", strconv.Itoa(int(timeout.Seconds())), `{"execute":"guest-get-osinfo"}`)
	if err != nil {
		return "", ""
	}
	return parseOSInfo(out)
}

// qgaVersion 通过 guest-info 读取 guest 内 qemu-guest-agent 的版本（例如 8.2.2）。
func qgaVersion(ctx context.Context, name string, timeout time.Duration) string {
	out, err := runVirsh(ctx, "qemu-agent-command", name, "--timeout", strconv.Itoa(int(timeout.Seconds())), `{"execute":"guest-info"}`)
	if err != nil {
		return ""
	}
	return parseQGAVersion(out)
}

// parseQGAVersion 解析 guest-info 的返回，兼容 virsh 的 {"return":{...}} 与 PVE 的扁平结构。
func parseQGAVersion(raw string) string {
	type guestInfo = struct {
		Version string `json:"version"`
	}
	var rep struct {
		Return *guestInfo `json:"return"`
	}
	var r guestInfo
	if err := json.Unmarshal([]byte(raw), &rep); err == nil && rep.Return != nil {
		r = *rep.Return
	} else if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return ""
	}
	return strings.TrimSpace(r.Version)
}

// parseOSInfo 解析 guest-get-osinfo 的返回，得到展示用的系统名称与类别（linux / windows）。
func parseOSInfo(raw string) (string, string) {
	// virsh qemu-agent-command 返回 {"return":{...}}，PVE 的 qm agent 直接返回 {...}，两种都要兼容。
	type osInfo = struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		PrettyName string `json:"pretty-name"`
		Version    string `json:"version"`
		VersionID  string `json:"version-id"`
	}
	var rep struct {
		Return *osInfo `json:"return"`
	}
	var r osInfo
	if err := json.Unmarshal([]byte(raw), &rep); err == nil && rep.Return != nil {
		r = *rep.Return
	} else if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return "", ""
	}
	low := strings.ToLower(strings.TrimSpace(r.ID + " " + r.Name + " " + r.PrettyName))
	family := "linux"
	if r.ID == "mswindows" || strings.Contains(low, "windows") {
		family = "windows"
	}
	info := strings.TrimSpace(r.PrettyName)
	if info == "" {
		info = strings.TrimSpace(r.Name)
	}
	if info == "" {
		info = strings.TrimSpace(r.ID)
	}
	if info == "" {
		return "", ""
	}
	// Linux 发行版的 pretty-name 有时不含版本号，补上 version-id（Windows 的版本号与市场名不一致，不补）
	if family == "linux" && r.VersionID != "" && !strings.Contains(strings.ToLower(info), strings.ToLower(r.VersionID)) {
		info += " " + r.VersionID
	}
	return info, family
}

// 常见的 virtio-win ISO 位置。
var virtioWinPaths = []string{
	"/usr/share/virtio-win/virtio-win.iso",
	"/var/lib/libvirt/images/virtio-win.iso",
	"/usr/share/virtio-win.iso",
}

// qgaInstall 为虚机安装 / 配置 qemu-guest-agent。
func qgaInstall(parent context.Context, req protocol.QGAReq) protocol.QGAResp {
	ctx, cancel := context.WithTimeout(parent, 600*time.Second)
	defer cancel()

	name := strings.TrimSpace(req.Name)
	resp := qgaStatus(ctx, name)
	running := strings.HasPrefix(strings.ToLower(vmState(ctx, name)), "running")

	// 1. 宿主机侧：补上 qga 通道设备。
	if !resp.Configured {
		if !hasBinary("virt-xml") {
			resp.ExitCode = -1
			resp.Hint = "需要节点安装 virt-xml（libvirt-client / virtinst 包），或手工在 virt-manager 里添加 channel: unix, org.qemu.guest_agent.0"
			return resp
		}
		out, err := runCmd(ctx, 60*time.Second, "virt-xml", name, "--connect", "qemu:///system",
			"--add-device", "--channel", "unix,target.type=virtio,target.name="+qgaChannelName)
		resp.Output = out
		if err != nil {
			resp.ExitCode = -1
			resp.Hint = "添加 qemu-guest-agent 通道失败"
			return resp
		}
		resp.Configured = true
	}

	osType := strings.ToLower(strings.TrimSpace(req.OSType))
	switch osType {
	case "windows":
		iso := strings.TrimSpace(req.ISO)
		if iso == "" {
			for _, p := range virtioWinPaths {
				if _, err := os.Stat(p); err == nil {
					iso = p
					break
				}
			}
		}
		if iso == "" {
			resp.ExitCode = -1
			resp.Hint = "在节点上未找到 virtio-win.iso，请先下载到 /usr/share/virtio-win/virtio-win.iso，再在虚机内运行 virtio-win-guest-tools.exe /S"
			return resp
		}
		out, err := runVirsh(ctx, "attach-disk", name, iso, "hdc", "--type", "cdrom", "--mode", "readonly", "--config")
		resp.Output = strings.TrimSpace(out)
		if err != nil {
			resp.ExitCode = -1
			resp.Hint = "挂载 virtio-win ISO 失败"
			return resp
		}
		if running {
			resp.Hint = "已将 virtio-win ISO 挂载为光驱；在虚机内运行 D:\\virtio-win-guest-tools.exe /S，或手动安装 qemu-guest-agent，重启后即可检测到"
		} else {
			resp.Hint = "已配置 qga 通道并挂载 virtio-win ISO；启动虚机后在系统内运行 virtio-win-guest-tools.exe /S，重启后即可检测到"
		}
		return resp

	default: // linux
		if running {
			resp.ExitCode = -1
			resp.Hint = "Linux 虚机在线时无法离线安装，请先关机后再执行（或直接在虚机内 apt install qemu-guest-agent）"
			return resp
		}
		if !hasBinary("virt-customize") {
			resp.ExitCode = -1
			resp.Hint = "节点缺少 virt-customize（apt install libguestfs-tools），也可在虚机内执行 apt install qemu-guest-agent 并 systemctl enable --now qemu-guest-agent"
			return resp
		}
		disks := vmDisks(ctx, name)
		if len(disks) == 0 {
			resp.ExitCode = -1
			resp.Hint = "未找到虚机磁盘文件，无法离线安装"
			return resp
		}
		args := []string{"-a", disks[0], "--install", "qemu-guest-agent",
			"--run-command", "systemctl enable qemu-guest-agent || true"}
		out, err := runCmd(ctx, 540*time.Second, "virt-customize", args...)
		resp.Output = out
		if err != nil {
			resp.ExitCode = -1
			resp.Hint = "离线安装失败，可启动虚机后在系统内手工安装 qemu-guest-agent"
			return resp
		}
		resp.Hint = "已在虚机磁盘中安装 qemu-guest-agent，启动虚机后即可检测到"
		return resp
	}
}

/* ---------------- 通用命令执行 ---------------- */

// runCmd 执行一条命令并返回合并输出。
func runCmd(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	return truncate(string(out), maxOutputBytes), err
}
