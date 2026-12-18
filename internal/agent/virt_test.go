package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/zhbmath/vmworks/internal/protocol"
)

const testDomainXML = `<domain type='kvm'>
  <name>u2204-01</name>
  <uuid>2f5a4b4c-1111-2222-3333-444455556666</uuid>
  <memory unit='KiB'>2097152</memory>
  <vcpu placement='static'>2</vcpu>
  <devices>
    <disk type='file' device='disk'>
      <source file='/var/lib/libvirt/images/u2204-01.qcow2'/>
      <target dev='vda' bus='virtio'/>
    </disk>
    <disk type='file' device='cdrom'>
      <source file='/var/lib/libvirt/images/ubuntu.iso'/>
      <target dev='sda' bus='sata'/>
    </disk>
    <interface type='bridge'>
      <mac address='52:54:00:aa:bb:cc'/>
      <source bridge='br0'/>
    </interface>
    <interface type='network'>
      <mac address='52:54:00:aa:bb:cd'/>
      <source network='default'/>
    </interface>
    <channel type='unix'>
      <target type='virtio' name='org.qemu.guest_agent.0'/>
    </channel>
    <graphics type='vnc' port='5901' autoport='no'/>
  </devices>
</domain>`

func TestParseDomainXML(t *testing.T) {
	d, err := parseDomainXML(testDomainXML)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if d.Name != "u2204-01" {
		t.Errorf("Name = %q", d.Name)
	}
	disks := d.disks()
	if len(disks) != 1 || disks[0] != "/var/lib/libvirt/images/u2204-01.qcow2" {
		t.Errorf("disks = %v（光驱不应算作磁盘）", disks)
	}
	nets := d.networks()
	if len(nets) != 2 || nets[0] != "br0" || nets[1] != "default" {
		t.Errorf("networks = %v", nets)
	}
	if !d.hasQGA() {
		t.Error("应检测到 qemu-guest-agent 通道")
	}
	if p := vncPortFromXML(d); p != 5901 {
		t.Errorf("vncPort = %d", p)
	}
}

func TestParseDomainXMLWithoutQGA(t *testing.T) {
	d, err := parseDomainXML(`<domain type='kvm'><name>x</name><devices></devices></domain>`)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if d.hasQGA() {
		t.Error("不应检测到 qemu-guest-agent 通道")
	}
	if len(d.disks()) != 0 || len(d.networks()) != 0 {
		t.Error("空设备列表应返回空切片")
	}
}

func TestParseSizeToGB(t *testing.T) {
	cases := map[string]int64{
		"48.83 GiB": 48,
		"1024 MiB":  1,
		"1.5 TiB":   1536,
		"20.00 GiB": 20,
		"100 GB":    100,
		"512 MiB":   0,
		"":          0,
	}
	for in, want := range cases {
		if got := parseSizeToGB(in); got != want {
			t.Errorf("parseSizeToGB(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParsePoolList(t *testing.T) {
	out := ` Name      State    Autostart   Persistent   Capacity  Allocation  Available
--------------------------------------------------------------------------------
 default   running  yes         yes          48.83 GiB  1.09 GiB    47.74 GiB
 nfs01     running  no          yes          1000.00 GiB  100.00 GiB  900.00 GiB
`
	pools := parsePoolList(out)
	if len(pools) != 2 {
		t.Fatalf("解析到 %d 个存储池", len(pools))
	}
	if pools[0].Name != "default" || !pools[0].Autostart || pools[0].CapacityGB != 48 || pools[0].AvailGB != 47 {
		t.Errorf("default 池解析异常: %+v", pools[0])
	}
	if pools[1].Name != "nfs01" || pools[1].Autostart || pools[1].CapacityGB != 1000 || pools[1].AllocGB != 100 {
		t.Errorf("nfs01 池解析异常: %+v", pools[1])
	}
}

// 网桥用途按名称识别：管理(BMC) / 存储 / 计算 / 业务。
func TestBridgePurpose(t *testing.T) {
	cases := map[string]string{
		"br0":         "business",
		"virbr0":      "business",
		"br-bmc":      "mgmt",
		"ipmi0":       "mgmt",
		"br-mgmt":     "mgmt",
		"br-storage":  "storage",
		"san0":        "storage",
		"br-nfs":      "storage",
		"br-compute":  "compute",
		"gpu-fabric":  "compute",
		"ib0":         "compute",
		"br-business": "business",
	}
	for name, want := range cases {
		if got := bridgePurpose(name); got != want {
			t.Errorf("bridgePurpose(%q) = %q, want %q", name, got, want)
		}
	}
}

// 直通设备解析：PCI 地址与 vendor/device id 两种写法。
func TestDomainHostDevs(t *testing.T) {
	xmlText := `<domain><name>gpu-01</name><devices>
	  <hostdev mode='subsystem' type='pci' managed='yes'>
	    <driver name='vfio'/>
	    <source>
	      <address domain='0x0000' bus='0x3b' slot='0x00' function='0x0'/>
	    </source>
	  </hostdev>
	  <hostdev mode='subsystem' type='pci' managed='yes'>
	    <source><vendor id='0x10de'/><product id='0x2684'/></source>
	  </hostdev>
	  <hostdev mode='subsystem' type='usb'><source><vendor id='0x046d'/><product id='0xc52b'/></source></hostdev>
	</devices></domain>`
	d, err := parseDomainXML(xmlText)
	if err != nil {
		t.Fatalf("解析 XML 失败: %v", err)
	}
	devs := d.hostdevs()
	if len(devs) != 3 {
		t.Fatalf("应解析出 3 个直通设备，实际 %d", len(devs))
	}
	if devs[0].Address != "0000:3b:00.0" || devs[0].Driver != "vfio" || devs[0].Type != "pci" {
		t.Errorf("PCI 地址设备解析异常: %+v", devs[0])
	}
	if devs[1].VendorID != "10de" || devs[1].DeviceID != "2684" || devs[1].Address != "" {
		t.Errorf("vendor/device 设备解析异常: %+v", devs[1])
	}
	if devs[2].Type != "usb" || devs[2].VendorID != "046d" {
		t.Errorf("USB 设备解析异常: %+v", devs[2])
	}
	if got := pciAddress("", "0x3b", "0x00", "0x0"); got != "" {
		t.Errorf("缺少 domain 时应返回空地址，实际 %q", got)
	}
}

// guest-get-osinfo 解析：Ubuntu / Windows 的系统名称与类别。
func TestParseOSInfo(t *testing.T) {
	ubuntu := `{"return":{"id":"ubuntu","name":"Ubuntu","pretty-name":"Ubuntu 22.04.3 LTS","version":"22.04.3 LTS (Jammy Jellyfish)","version-id":"22.04","kernel-release":"5.15.0-91-generic"}}`
	if info, family := parseOSInfo(ubuntu); info != "Ubuntu 22.04.3 LTS" || family != "linux" {
		t.Errorf("ubuntu 解析异常: %q %q", info, family)
	}
	// pretty-name 不含版本号时补 version-id
	debian := `{"return":{"id":"debian","name":"Debian GNU/Linux","pretty-name":"Debian GNU/Linux","version-id":"12"}}`
	if info, _ := parseOSInfo(debian); info != "Debian GNU/Linux 12" {
		t.Errorf("debian 应补版本号: %q", info)
	}
	win := `{"return":{"id":"mswindows","name":"Microsoft Windows","pretty-name":"Windows 11 Pro","version":"10.0.22631","version-id":"10.0"}}`
	if info, family := parseOSInfo(win); info != "Windows 11 Pro" || family != "windows" {
		t.Errorf("windows 解析异常: %q %q", info, family)
	}
	if info, family := parseOSInfo("not json"); info != "" || family != "" {
		t.Errorf("非法输入应返回空: %q %q", info, family)
	}
}

func TestVMCreateValidation(t *testing.T) {
	// 非法虚机名应在本地被拦截，不会调用 virt-install / qemu-img。
	resp := createVM(context.Background(), protocol.VMCreateReq{Name: "../etc/passwd"})
	if resp.ExitCode == 0 {
		t.Fatalf("非法名称应创建失败: %+v", resp)
	}
	if resp.Output == "" {
		t.Error("应返回失败原因")
	}
}

const hwDomainSample = `<?xml version="1.0"?>
<domain type='kvm'>
  <name>u2204-04</name>
  <memory unit='KiB'>134217728</memory>
  <currentMemory unit='KiB'>134217728</currentMemory>
  <vcpu placement='static'>24</vcpu>
  <devices>
    <disk type='file' device='disk'>
      <driver name='qemu' type='qcow2'/>
      <source file='/vms/u2204-base04.qcow2'/>
      <target dev='vda' bus='virtio'/>
    </disk>
    <disk type='file' device='disk'>
      <source file='/vms/u2204-data.qcow2'/>
      <target dev='vdb' bus='virtio'/>
    </disk>
    <disk type='file' device='cdrom'>
      <source file='/iso/ubuntu.iso'/>
      <target dev='hdc' bus='ide'/>
    </disk>
  </devices>
</domain>`

func TestPatchDomainHardware(t *testing.T) {
	out, err := patchDomainHardware(hwDomainSample, protocol.VMHardware{
		VCPUs:    8,
		MemoryMB: 16384,
		Disks:    []string{"/vms/new-a.qcow2", "", "/iso/other.iso"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "<vcpu placement='static'>8</vcpu>") {
		t.Error("vCPU 未替换")
	}
	if !strings.Contains(out, "<memory unit='KiB'>16777216</memory>") {
		t.Error("memory 未替换")
	}
	if !strings.Contains(out, "<currentMemory unit='KiB'>16777216</currentMemory>") {
		t.Error("currentMemory 未替换")
	}
	if !strings.Contains(out, "<source file='/vms/new-a.qcow2'/>") {
		t.Error("第一块磁盘路径未替换")
	}
	if !strings.Contains(out, "<source file='/vms/u2204-data.qcow2'/>") {
		t.Error("空字符串表示保持原路径，不应被清空")
	}
	if !strings.Contains(out, "<source file='/iso/ubuntu.iso'/>") {
		t.Error("光驱不属于 device='disk'，不应被替换")
	}
}

// 磁盘增删：摘除指定路径、追加新盘并使用空闲的 vdX。
func TestPatchDomainHardwareDisksAddRemove(t *testing.T) {
	out, err := patchDomainHardware(hwDomainSample, protocol.VMHardware{
		DisksRemove: []string{"/vms/u2204-data.qcow2"},
		DisksAdd:    []protocol.DiskAdd{{Path: "/vms/extra.qcow2", SizeGB: 10}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "/vms/u2204-data.qcow2") {
		t.Error("指定的磁盘应被摘除")
	}
	if !strings.Contains(out, "<source file='/vms/extra.qcow2'/>") {
		t.Error("新增磁盘未写入 XML")
	}
	if !strings.Contains(out, "<target dev='vdb' bus='virtio'/>") {
		t.Errorf("新增磁盘应使用空闲的 vdb 槽位:\n%s", out)
	}
	if !strings.Contains(out, "<source file='/vms/u2204-base04.qcow2'/>") {
		t.Error("未指定的磁盘不应被改动")
	}
	// 摘除不存在的磁盘应报错，而不是静默成功
	if _, err := patchDomainHardware(hwDomainSample, protocol.VMHardware{DisksRemove: []string{"/vms/nope.qcow2"}}); err == nil {
		t.Error("摘除不存在的磁盘应返回错误")
	}
}

// 直通设备：按 PCI 地址匹配保留，缺失的追加，多余的删除。
func TestPatchDomainHardwareHostDevs(t *testing.T) {
	xmlText := `<domain><name>gpu-01</name><devices>
	  <hostdev mode='subsystem' type='pci' managed='yes'>
	    <source><address domain='0x0000' bus='0x3b' slot='0x00' function='0x0'/></source>
	  </hostdev>
	  <hostdev mode='subsystem' type='pci' managed='yes'>
	    <source><address domain='0x0000' bus='0x3c' slot='0x00' function='0x0'/></source>
	  </hostdev>
	</devices></domain>`
	out, err := patchDomainHardware(xmlText, protocol.VMHardware{
		HostDevs: []protocol.HostDev{
			{Type: "pci", Address: "3b:00.0"},
			{Type: "pci", Address: "0000:5e:00.0"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "bus='0x3b'") {
		t.Error("期望保留的设备被误删")
	}
	if strings.Contains(out, "bus='0x3c'") {
		t.Error("不在期望列表里的设备应被删除")
	}
	if !strings.Contains(out, "bus='0x5e'") {
		t.Error("新增设备未写入 XML")
	}
	// 空列表表示全部卸载
	out, err = patchDomainHardware(xmlText, protocol.VMHardware{HostDevs: []protocol.HostDev{}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "<hostdev") {
		t.Error("空列表应卸载全部直通设备")
	}
}

// 网卡：按 MAC 保留并改网桥，缺失的删除，MAC 为空的追加。
func TestPatchDomainHardwareNICs(t *testing.T) {
	xmlText := `<domain><name>web-01</name><devices>
	  <interface type='bridge'>
	    <mac address='52:54:00:aa:bb:01'/>
	    <source bridge='vmbr0'/>
	    <model type='virtio'/>
	  </interface>
	  <interface type='bridge'>
	    <mac address='52:54:00:aa:bb:02'/>
	    <source bridge='vmbr1'/>
	    <model type='virtio'/>
	  </interface>
	</devices></domain>`
	out, err := patchDomainHardware(xmlText, protocol.VMHardware{
		NICs: []protocol.NIC{
			{MAC: "52:54:00:aa:bb:01", Bridge: "vmbr9", Model: "e1000"},
			{Bridge: "vmbr2", Model: "virtio"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "bridge='vmbr9'") || !strings.Contains(out, "<model type='e1000'/>") {
		t.Errorf("已有网卡的网桥 / 型号未更新:\n%s", out)
	}
	if strings.Contains(out, "vmbr1") {
		t.Error("不在期望列表里的网卡应被删除")
	}
	if !strings.Contains(out, "bridge='vmbr2'") {
		t.Error("新增网卡未写入 XML")
	}
}

// 图形接口应能从 VNC 切到 SPICE，并保留 listen 配置。
func TestPatchDomainHardwareGraphics(t *testing.T) {
	xmlText := `<domain><devices><graphics type='vnc' port='-1' autoport='yes'><listen type='address' address='127.0.0.1'/></graphics></devices></domain>`
	out, err := patchDomainHardware(xmlText, protocol.VMHardware{Graphics: &protocol.VMGraphics{Type: "spice"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "type='spice'") || strings.Contains(out, "type='vnc'") {
		t.Fatalf("图形接口未切换为 spice:\n%s", out)
	}
	// 指定端口时应写死端口并关闭自动分配
	out, err = patchDomainHardware(xmlText, protocol.VMHardware{Graphics: &protocol.VMGraphics{Type: "vnc", Port: 5905}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "port='5905'") || !strings.Contains(out, "autoport='no'") {
		t.Fatalf("图形接口端口未写入:\n%s", out)
	}
}

// 没有 graphics 节点时应插入一条，而不是报错。
func TestSyncGraphicsInsert(t *testing.T) {
	out, err := syncGraphics(`<domain><devices><disk device='disk'/></devices></domain>`, &protocol.VMGraphics{Type: "vnc"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "<graphics type='vnc'") {
		t.Fatalf("未插入图形接口:\n%s", out)
	}
}
