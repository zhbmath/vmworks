package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIfaceKind(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		name string
		want string
		prep func(base string)
	}{
		{"lo", "loopback", nil},
		{"br0", "bridge", func(base string) { _ = os.MkdirAll(base+"/bridge", 0o755) }},
		{"enp3s0", "physical", func(base string) { _ = os.MkdirAll(base+"/device", 0o755) }},
		{"vnet0", "vnet", nil},
		{"eth0.100", "vlan", nil},
		{"veth12ab", "veth", nil},
		{"tap0", "tun", nil},
	}
	for _, c := range cases {
		base := filepath.Join(root, c.name)
		if err := os.MkdirAll(base, 0o755); err != nil {
			t.Fatalf("创建目录失败: %v", err)
		}
		if c.prep != nil {
			c.prep(base)
		}
		if got := ifaceKind(c.name, base); got != c.want {
			t.Errorf("ifaceKind(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestIfaceOrder(t *testing.T) {
	if ifaceOrder("bridge") >= ifaceOrder("physical") {
		t.Error("网桥应排在物理网卡之前")
	}
	if ifaceOrder("vnet") >= ifaceOrder("loopback") {
		t.Error("回环应排在最后")
	}
}

// vnet / tap 的 operstate 常为 UNKNOWN，需要按 IFF_UP 位判断真实状态。
func TestIfaceFlagUp(t *testing.T) {
	root := t.TempDir()
	up := filepath.Join(root, "vnet0")
	if err := os.MkdirAll(up, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(up+"/flags", []byte("0x1003\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !ifaceFlagUp(up) {
		t.Error("0x1003 含 IFF_UP，应判定为 UP")
	}
	down := filepath.Join(root, "vnet1")
	if err := os.MkdirAll(down, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(down+"/flags", []byte("0x1002\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ifaceFlagUp(down) {
		t.Error("0x1002 不含 IFF_UP，应判定为未 UP")
	}
	if ifaceFlagUp(filepath.Join(root, "missing")) {
		t.Error("缺失 flags 文件时应返回 false")
	}
}
