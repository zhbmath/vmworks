package server

import (
	"testing"

	"github.com/zhbmath/vmworks/internal/store"
)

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
	for _, p := range buildProtocols(vm) {
		got[p.Name] = p
	}

	if v := got["vnc"]; !v.Enabled || v.Host != "10.0.0.5" || v.Port != 5901 || !v.PasswordSet {
		t.Fatalf("vnc 未按手工参数生成: %+v", v)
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
	got := buildProtocols(&store.VM{ID: "vm2", Name: "empty"})
	for _, p := range got {
		if p.Enabled {
			t.Fatalf("%s 在无地址时不应启用", p.Name)
		}
	}
	if len(got) != 5 {
		t.Fatalf("应返回 5 种协议, got %d", len(got))
	}
}
