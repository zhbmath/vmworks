package agent

import (
	"context"
	"strings"
	"testing"
)

func TestKVLine(t *testing.T) {
	out := "grdctl: ok\nGRD_USER=ubuntu\nGRD_UID=1000\nGRD_PORT=3389\nGRD_ENABLED=1\n"
	cases := map[string]string{
		"GRD_USER":    "ubuntu",
		"GRD_UID":     "1000",
		"GRD_PORT":    "3389",
		"GRD_ENABLED": "1",
		"NOT_EXIST":   "",
	}
	for key, want := range cases {
		if got := kvLine(out, key); got != want {
			t.Errorf("kvLine(%q) = %q, want %q", key, got, want)
		}
	}
}

// 虚机不在运行态时，开启 RDP 必须直接返回提示而不是下发 guest 命令。
func TestEnableGuestRDPNotRunning(t *testing.T) {
	resp := enableGuestRDP(context.Background(), "definitely-not-exist-vm")
	if resp.ExitCode == 0 {
		t.Fatalf("不存在的虚机不应返回成功: %+v", resp)
	}
	if resp.Hint == "" {
		t.Error("应返回失败原因")
	}
	if resp.RDPEnabled {
		t.Error("不应标记为已开启")
	}
}

func TestGRDScriptMarkers(t *testing.T) {
	for _, want := range []string{
		"grdctl rdp set-tls-key",
		"grdctl rdp set-tls-cert",
		"grdctl rdp set-credentials",
		"grdctl rdp disable-view-only",
		"grdctl rdp enable",
		"XDG_RUNTIME_DIR",
		"DBUS_SESSION_BUS_ADDRESS",
		"GRD_ENABLED=1",
	} {
		if !strings.Contains(grdScript, want) {
			t.Errorf("脚本缺少 %q", want)
		}
	}
}
