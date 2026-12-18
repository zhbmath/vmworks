package agent

import (
	"testing"

	"github.com/zhbmath/vmworks/internal/protocol"
)

const qmListSample = `      VMID NAME                 STATUS     MEM(MB)    BOOTDISK(GB) PID
       100 ubuntu2204           running        2048             32.00 4242
       101 win11                stopped        4096             64.00 0
`

func TestParseQMList(t *testing.T) {
	list := parseQMList(qmListSample)
	if len(list) != 2 {
		t.Fatalf("应解析出 2 台虚机，实际 %d: %+v", len(list), list)
	}
	if list[0].VMID != 100 || list[0].Name != "ubuntu2204" || list[0].Status != "running" {
		t.Fatalf("第一行解析错误: %+v", list[0])
	}
	if list[0].MemMB != 2048 || list[1].Status != "stopped" {
		t.Fatalf("内存或状态解析错误: %+v", list)
	}
}

const qmConfigSample = `agent: 1
boot: order=scsi0
cores: 4
sockets: 2
memory: 4096
name: ubuntu2204
net0: virtio=AA:BB:CC:DD:EE:01,bridge=vmbr0,firewall=1
net1: virtio=AA:BB:CC:DD:EE:02,bridge=vmbr1,tag=10
onboot: 1
ostype: l26
scsi0: local-lvm:vm-100-disk-0,size=32G
scsi1: none
ide2: local:iso/debian.iso,media=cdrom
`

func TestParseQMConfigVM(t *testing.T) {
	cfg := parseQMConfig(qmConfigSample)
	v := pveVMFromConfig(100, "running", cfg)

	if v.ExtID != "100" || v.Name != "ubuntu2204" {
		t.Fatalf("vmid / 名称解析错误: %+v", v)
	}
	if v.VCPUs != 8 { // cores 4 * sockets 2
		t.Fatalf("vCPU 应为 cores*sockets=8，实际 %d", v.VCPUs)
	}
	if v.MemoryMB != 4096 || !v.Autostart || !v.QGA {
		t.Fatalf("内存 / 自启动 / qga 解析错误: %+v", v)
	}
	if len(v.Disks) != 1 || v.Disks[0] != "local-lvm:vm-100-disk-0,size=32G" {
		t.Fatalf("磁盘应只保留真实磁盘（跳过 none 与光驱）: %+v", v.Disks)
	}
	if len(v.Networks) != 2 || v.Networks[0] != "vmbr0" || v.Networks[1] != "vmbr1" {
		t.Fatalf("网桥解析错误: %+v", v.Networks)
	}
	if v.Template {
		t.Fatalf("普通虚机不应被标记为模板: %+v", v)
	}
}

func TestPVEVMFromConfigTemplate(t *testing.T) {
	cfg := map[string]string{"name": "ubuntu-template", "template": "1", "memory": "2048", "cores": "2"}
	v := pveVMFromConfig(9000, "stopped", cfg)
	if !v.Template {
		t.Fatalf("template: 1 应标记为模板虚机: %+v", v)
	}
	if v.Name != "ubuntu-template" || v.State != "stopped" {
		t.Fatalf("模板虚机其余字段解析错误: %+v", v)
	}
}

func TestPVEHostDevs(t *testing.T) {
	cfg := map[string]string{
		"hostpci1": "0000:02:00,pcie=1",
		"hostpci0": "0000:01:00.0,pcie=1,x-vga=1",
		"hostpci2": "mapping=gpu-4090",
		"hostpci3": "10de:2684",
	}
	devs := pveHostDevs(cfg)
	if len(devs) != 4 {
		t.Fatalf("应按序号解析出 4 块直通设备: %+v", devs)
	}
	if devs[0].Address != "0000:01:00.0" || devs[0].Type != "pci" || devs[0].Driver != "vfio" {
		t.Fatalf("hostpci0 解析错误: %+v", devs[0])
	}
	if devs[1].Address != "0000:02:00.0" {
		t.Fatalf("缺省 function 应补 .0: %+v", devs[1])
	}
	if devs[2].Address != "gpu-4090" {
		t.Fatalf("mapping= 写法应保留映射名: %+v", devs[2])
	}
	if devs[3].VendorID != "10de" || devs[3].DeviceID != "2684" {
		t.Fatalf("vendor:device 写法应拆成 VendorID / DeviceID: %+v", devs[3])
	}
}

func TestNormalizePCIAddr(t *testing.T) {
	cases := map[string]string{
		"0000:01:00.0": "0000:01:00.0",
		"0000:01:00":   "0000:01:00.0",
		"01:00.0":      "0000:01:00.0",
		"01:00":        "0000:01:00.0",
		"":             "",
	}
	for in, want := range cases {
		if got := normalizePCIAddr(in); got != want {
			t.Errorf("normalizePCIAddr(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPVEVMFromConfigMissingName(t *testing.T) {
	v := pveVMFromConfig(105, "", map[string]string{"memory": "1024"})
	if v.Name != "vm-105" || v.State != "unknown" {
		t.Fatalf("缺少名称 / 状态时应回落到默认值: %+v", v)
	}
}

const pvesmSample = `Name             Type     Status           Total            Used       Available        %
local             dir     active        98497780        45294944        48151196   45.99%
local-lvm     lvmthin     active       794820608               0       794820608    0.00%
`

func TestParsePVESMStatus(t *testing.T) {
	stats := parsePVESMStatus(pvesmSample)
	if len(stats) != 2 {
		t.Fatalf("应解析出 2 个存储，实际 %d: %+v", len(stats), stats)
	}
	if stats[0].Name != "local" || stats[0].Type != "dir" || stats[0].Status != "active" {
		t.Fatalf("第一行存储解析错误: %+v", stats[0])
	}
	if stats[0].TotalGB != 98497780/(1<<30) || stats[1].Type != "lvmthin" {
		t.Fatalf("容量或类型解析错误: %+v", stats)
	}
}

const storageCfgSample = `dir: local
	path /var/lib/vz
	content backup,iso,vztmpl

lvmthin: local-lvm
	thinpool data
	vgname pve
	content rootdir,images
`

func TestParseStorageCfg(t *testing.T) {
	cfgs := parseStorageCfg(storageCfgSample)
	if len(cfgs) != 2 {
		t.Fatalf("应解析出 2 个存储配置: %+v", cfgs)
	}
	if c := cfgs["local"]; c.Type != "dir" || c.Path != "/var/lib/vz" {
		t.Fatalf("dir 存储解析错误: %+v", c)
	}
	if c := cfgs["local-lvm"]; c.Type != "lvmthin" || c.VGName != "pve" || c.ThinPool != "data" {
		t.Fatalf("lvmthin 存储解析错误: %+v", c)
	}
}

func TestParseVNCPort(t *testing.T) {
	cmd := "/usr/bin/kvm -id 100 -vnc 0.0.0.0:102,password=on -name ubuntu2204"
	if p := parseVNCPort(cmd); p != 6002 {
		t.Fatalf("VNC 端口应为 5900+102=6002，实际 %d", p)
	}
	if p := parseVNCPort("-vnc 127.0.0.1:5905"); p != 5905 {
		t.Fatalf("已是端口号时应原样返回，实际 %d", p)
	}
	if p := parseVNCPort("kvm -id 100"); p != 0 {
		t.Fatalf("没有 -vnc 时应返回 0，实际 %d", p)
	}
}

func TestParseAgentIP(t *testing.T) {
	bare := `[{"name":"lo","ip-addresses":[{"ip-address-type":"ipv4","ip-address":"127.0.0.1"}]},
		{"name":"eth0","ip-addresses":[{"ip-address-type":"ipv6","ip-address":"fe80::1"},
		{"ip-address-type":"ipv4","ip-address":"10.0.0.5"}]}]`
	if ip := parseAgentIP(bare); ip != "10.0.0.5" {
		t.Fatalf("应取 eth0 的 IPv4 地址，实际 %q", ip)
	}
	wrapped := `{"return":[{"name":"ens18","ip-addresses":[{"ip-address-type":"ipv4","ip-address":"192.168.56.30"}]}]}`
	if ip := parseAgentIP(wrapped); ip != "192.168.56.30" {
		t.Fatalf("应兼容 return 包装，实际 %q", ip)
	}
	if ip := parseAgentIP("not-json"); ip != "" {
		t.Fatalf("非法输入应返回空串，实际 %q", ip)
	}
}

// 邻居表兜底：按 MAC 找到对应的 IPv4，忽略 IPv6 与链路本地地址。
func TestParseNeighborIP(t *testing.T) {
	out := `172.26.7.14 dev vmbr0 lladdr bc:24:11:aa:bb:01 REACHABLE
fe80::1 dev vmbr0 lladdr bc:24:11:aa:bb:02 router STALE
169.254.1.1 dev vmbr0 lladdr bc:24:11:aa:bb:03 STALE
172.26.7.15 dev vmbr0 lladdr bc:24:11:aa:bb:04 DELAY`
	if ip := parseNeighborIP(out, "BC:24:11:AA:BB:01"); ip != "172.26.7.14" {
		t.Fatalf("MAC 大小写不敏感应命中，实际 %q", ip)
	}
	if ip := parseNeighborIP(out, "bc:24:11:aa:bb:03"); ip != "" {
		t.Fatalf("链路本地地址应被忽略，实际 %q", ip)
	}
	if ip := parseNeighborIP(out, ""); ip != "" {
		t.Fatalf("空 MAC 应返回空串，实际 %q", ip)
	}
	if ip := parseNeighborIP(out, "bc:24:11:aa:bb:ff"); ip != "" {
		t.Fatalf("未命中应返回空串，实际 %q", ip)
	}
}

// PVE 的 qm agent 返回不带 return 包装，也要能解析出系统名称。
func TestParseOSInfoBareObject(t *testing.T) {
	raw := `{"id":"ubuntu","name":"Ubuntu","pretty-name":"Ubuntu 22.04.3 LTS","version-id":"22.04"}`
	info, family := parseOSInfo(raw)
	if info != "Ubuntu 22.04.3 LTS" || family != "linux" {
		t.Fatalf("裸对象解析错误: %q / %q", info, family)
	}
	wrapped := `{"return":{"id":"mswindows","name":"Microsoft Windows","pretty-name":"Windows 11 Pro","version-id":"10.0"}}`
	if info, family := parseOSInfo(wrapped); info != "Windows 11 Pro" || family != "windows" {
		t.Fatalf("return 包装解析错误: %q / %q", info, family)
	}
}

// netN 解析：型号 / MAC / 网桥。
func TestPVENICs(t *testing.T) {
	cfg := map[string]string{
		"net0": "virtio=BC:24:11:AA:BB:01,bridge=vmbr0,firewall=1",
		"net1": "e1000=BC:24:11:AA:BB:02,bridge=vmbr1",
	}
	nics := pveNICs(cfg)
	if len(nics) != 2 {
		t.Fatalf("应解析出 2 块网卡: %+v", nics)
	}
	if nics[0].Model != "virtio" || nics[0].MAC != "bc:24:11:aa:bb:01" || nics[0].Bridge != "vmbr0" {
		t.Fatalf("net0 解析错误: %+v", nics[0])
	}
	if nics[1].Model != "e1000" || nics[1].Bridge != "vmbr1" {
		t.Fatalf("net1 解析错误: %+v", nics[1])
	}
}

// 磁盘 / 直通 / 网卡的增删参数生成。
func TestPVEHardwareHelpers(t *testing.T) {
	cfg := map[string]string{
		"scsi0": "local-lvm:vm-100-disk-0,size=32G",
		"net0":  "virtio=BC:24:11:AA:BB:01,bridge=vmbr0",
	}
	dk, volid := pveDiskEntryFor(cfg, "local-lvm:vm-100-disk-0")
	if dk.key != "scsi0" || volid != "local-lvm:vm-100-disk-0" {
		t.Fatalf("按卷 ID 查找磁盘错误: %+v %q", dk, volid)
	}
	if got := pveDiskStorage(cfg); got != "local-lvm" {
		t.Fatalf("存储名应为 local-lvm，实际 %q", got)
	}
	if got := pveNextDiskKey(cfg); got != "scsi1" {
		t.Fatalf("下一块磁盘槽位应为 scsi1，实际 %q", got)
	}
	if got := pveNextNetKey(cfg); got != "net1" {
		t.Fatalf("下一块网卡槽位应为 net1，实际 %q", got)
	}
	arg, err := pveHostDevArg(protocol.HostDev{Address: "0000:3b:00.0"})
	if err != nil || arg != "0000:3b:00.0,pcie=1" {
		t.Fatalf("直通参数生成错误: %q %v", arg, err)
	}
	if _, err := pveHostDevArg(protocol.HostDev{}); err == nil {
		t.Fatal("缺少地址时应报错")
	}
	netArg, err := pveNetArg(protocol.NIC{MAC: "BC:24:11:AA:BB:01", Bridge: "vmbr0"})
	if err != nil || netArg != "virtio=bc:24:11:aa:bb:01,bridge=vmbr0" {
		t.Fatalf("网卡参数生成错误: %q %v", netArg, err)
	}
	if _, err := pveNetArg(protocol.NIC{}); err == nil {
		t.Fatal("缺少网桥时应报错")
	}
}
