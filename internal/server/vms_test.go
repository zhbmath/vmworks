package server

import (
	"strings"
	"testing"

	"github.com/zhbmath/vmworks/internal/protocol"
	"github.com/zhbmath/vmworks/internal/store"
)

// 清空直通设备（空列表）应能通过校验，不能被当成「没有需要修改的硬件项」。
func TestValidateHardwareEmptyHostdevs(t *testing.T) {
	empty := []protocol.HostDev{}
	if err := validateHardwareReq(&vmHardwareReq{HostDevs: &empty}, true); err != nil {
		t.Fatalf("空直通列表应通过校验: %v", err)
	}
}

// 手工填写的连接参数应优先于 agent 上报的 IP，并反映到协议视图。
func TestBuildProtocolsManualOverride(t *testing.T) {
	vm := &store.VM{
		ID: "vm1", Name: "u2204-01", IP: "192.168.122.10",
		VNCPort: 5901, VNCHost: "10.0.0.5", VNCPass: "vncpass",
		SSHHost: "10.0.0.6", SSHUser: "ubuntu", SSHPort: 2222,
		RDPHost: "", RDPPort: 3389, RDPUser: "Administrator", RDPPass: "rdppass",
		SpicePass:    "spicepass",
		RustdeskHost: "10.0.0.9", RustdeskPort: 21119,
	}
	got := map[string]protoView{}
	for _, p := range buildProtocols(vm, nil) {
		got[p.Name] = p
	}

	if v := got["vnc"]; !v.Enabled || v.Host != "10.0.0.5" || v.Port != 5901 || !v.PasswordSet {
		t.Fatalf("vnc 未按手工参数生成: %+v", v)
	}
	if v := got["vnc"]; v.Link != "/api/vms/vm1/remote.vnc" {
		t.Fatalf("vnc 应带上 .vnc 下载链接: %+v", v)
	}
	if v := got["ssh"]; v.Host != "10.0.0.6" || v.Port != 2222 || v.User != "ubuntu" {
		t.Fatalf("ssh 未按手工参数生成: %+v", v)
	}
	// RDP 未填地址时应回落到虚机 IP，并带上账号与密码标记
	if v := got["rdp"]; v.Host != "192.168.122.10" || v.User != "Administrator" || !v.PasswordSet {
		t.Fatalf("rdp 回落逻辑有误: %+v", v)
	}
	if v := got["rustdesk"]; !v.Enabled || v.URI != "rustdesk://10.0.0.9:21119" {
		t.Fatalf("rustdesk 未按 IP:端口生成: %+v", v)
	}
	if v := got["spice"]; !v.Enabled || !v.PasswordSet {
		t.Fatalf("spice 应启用并标记密码: %+v", v)
	}
}

// 没有任何地址时协议应处于未配置状态。
func TestBuildProtocolsEmpty(t *testing.T) {
	got := buildProtocols(&store.VM{ID: "vm2", Name: "empty"}, nil)
	for _, p := range got {
		if p.Enabled {
			t.Fatalf("%s 在无地址时不应启用", p.Name)
		}
	}
	if len(got) != 5 {
		t.Fatalf("应返回 5 种协议, got %d", len(got))
	}
}

// 只有虚机 IP、没有任何协议配置时，五种协议都应显示未配置（不能靠 IP 兜底显示 OK）。
func TestBuildProtocolsIPOnly(t *testing.T) {
	got := buildProtocols(&store.VM{ID: "vm3", Name: "ip-only", IP: "192.168.1.5"}, nil)
	for _, p := range got {
		if p.Enabled {
			t.Fatalf("%s 仅凭虚机 IP 不应算已配置", p.Name)
		}
	}
}

// PVE 虚机的控制台走 Unix Socket：未填写地址时不能拿虚机 IP 兜底，
// 而应给出 SSH 隧道命令，让人把隧道地址（127.0.0.1:5999）填进连接设置。
func TestBuildProtocolsPVESocketConsole(t *testing.T) {
	vm := &store.VM{ID: "vm4", Name: "pve-100", IP: "192.168.1.100", ExtID: "100"}
	node := &store.Node{ID: "n1", Name: "pve1", Hypervisor: "pve", Address: "10.0.0.2"}
	got := map[string]protoView{}
	for _, p := range buildProtocols(vm, node) {
		got[p.Name] = p
	}
	v := got["vnc"]
	if v.Enabled {
		t.Fatalf("PVE 未配置 VNC 时不应启用: %+v", v)
	}
	if v.Host != "" {
		t.Fatalf("PVE 控制台不应回落虚机 IP: %+v", v)
	}
	want := "ssh -L 5999:/var/run/qemu-server/100.vnc root@10.0.0.2"
	if v.Hint != want {
		t.Fatalf("隧道命令有误: got %q, want %q", v.Hint, want)
	}
	if !strings.Contains(v.Note, "127.0.0.1") || !strings.Contains(v.Note, "5999") {
		t.Fatalf("提示应说明隧道地址与端口: %q", v.Note)
	}
}

// PVE 虚机手工填写隧道地址（本机 127.0.0.1:5999）后，卡片与 .vnc 文件都要用这个值。
func TestBuildProtocolsPVEManualTunnelAddr(t *testing.T) {
	vm := &store.VM{
		ID: "vm5", Name: "pve-101", IP: "192.168.1.101", ExtID: "101",
		VNCHost: "127.0.0.1", VNCPort: 5999,
	}
	node := &store.Node{ID: "n1", Name: "pve1", Hypervisor: "pve", Address: "10.0.0.2"}
	got := map[string]protoView{}
	for _, p := range buildProtocols(vm, node) {
		got[p.Name] = p
	}
	v := got["vnc"]
	if !v.Enabled || v.URI != "vnc://127.0.0.1:5999" || v.Command != "vncviewer 127.0.0.1:5999" {
		t.Fatalf("手工隧道地址未生效: %+v", v)
	}
	if v.Link != "/api/vms/vm5/remote.vnc" {
		t.Fatalf("应带上 .vnc 下载链接: %+v", v)
	}
	if v.Hint != "" {
		t.Fatalf("已配置时不应再给隧道提示: %q", v.Hint)
	}
}

// PVE 若 qm showcmd 里解析到 TCP 端口，说明控制台已暴露在 TCP，按普通 VNC 处理。
func TestBuildProtocolsPVETCPPort(t *testing.T) {
	vm := &store.VM{ID: "vm6", Name: "pve-102", IP: "192.168.1.102", ExtID: "102", VNCPort: 6002}
	node := &store.Node{ID: "n1", Hypervisor: "pve"}
	got := map[string]protoView{}
	for _, p := range buildProtocols(vm, node) {
		got[p.Name] = p
	}
	if v := got["vnc"]; !v.Enabled || v.Host != "192.168.1.102" || v.Port != 6002 {
		t.Fatalf("TCP 端口场景应按普通 VNC 处理: %+v", v)
	}
}

func TestRDPFileContent(t *testing.T) {
	body := rdpFileContent("192.168.56.115", 3389, "ubuntu", 1920, 1080, false)
	for _, want := range []string{
		"full address:s:192.168.56.115:3389",
		"username:s:ubuntu",
		"screen mode id:i:1",
		"desktopwidth:i:1920",
		"desktopheight:i:1080",
		"dynamic resolution:i:1",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("缺少 %q\n%s", want, body)
		}
	}
	full := rdpFileContent("10.0.0.5", 3389, "", 2560, 1440, true)
	if !strings.Contains(full, "screen mode id:i:2") {
		t.Errorf("全屏模式应写 screen mode id:i:2\n%s", full)
	}
	if !strings.Contains(full, "desktopwidth:i:2560") || !strings.Contains(full, "desktopheight:i:1440") {
		t.Errorf("自定义分辨率丢失\n%s", full)
	}
	if strings.Contains(full, "username:s:") {
		t.Error("用户名为空时不应写入 username")
	}
}

// .vnc 文件必须是 UltraVNC 能识别的 [Connection] host/port 形式，
// 且内容就是手工填写的地址（例如 PVE 隧道用的 127.0.0.1:5999）。
func TestVNCFileContent(t *testing.T) {
	body := vncFileContent("192.168.56.115", 5901)
	for _, want := range []string{"[Connection]", "host=192.168.56.115", "port=5901"} {
		if !strings.Contains(body, want) {
			t.Errorf("缺少 %q\n%s", want, body)
		}
	}
	tunnel := vncFileContent("127.0.0.1", 5999)
	for _, want := range []string{"host=127.0.0.1", "port=5999"} {
		if !strings.Contains(tunnel, want) {
			t.Errorf("隧道地址未写进 .vnc：缺少 %q\n%s", want, tunnel)
		}
	}
}

// 下载文件名应为 <虚机名>_<节点名>.<ext>，并过滤掉文件系统非法字符。
func TestDownloadName(t *testing.T) {
	cases := []struct {
		vm, node, ext, want string
	}{
		{"u2204-01", "zp-nc224", ".rdp", "u2204-01_zp-nc224.rdp"},
		{"u2204-01", "zp-nc224", ".vnc", "u2204-01_zp-nc224.vnc"},
		{"web 01", "node/1", ".rdp", "web_01_node_1.rdp"},
		{`a"b:c`, "", ".rdp", "a_b_c.rdp"},
		{"", "", ".vnc", "vm.vnc"},
	}
	for _, c := range cases {
		if got := downloadName(c.vm, c.node, c.ext); got != c.want {
			t.Errorf("downloadName(%q,%q,%q) = %q, want %q", c.vm, c.node, c.ext, got, c.want)
		}
	}
}
