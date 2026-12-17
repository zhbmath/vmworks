package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/zhbmath/vmworks/internal/protocol"
)

// 在 guest 内开启 GNOME Remote Desktop（Wayland 原生 RDP，无需 xrdp）。
// 以桌面用户身份、带上该用户的 XDG_RUNTIME_DIR / DBUS 会话总线执行 grdctl。
const grdScript = `set -u
# 1) 桌面环境判定
if ! systemctl get-default 2>/dev/null | grep -q graphical; then
  if ! command -v grdctl >/dev/null 2>&1 && ! command -v gnome-shell >/dev/null 2>&1; then
    echo "NOT_DESKTOP"; exit 13
  fi
fi
# 2) 找桌面用户
U=""
if command -v loginctl >/dev/null 2>&1; then
  U=$(loginctl list-sessions --no-legend 2>/dev/null | awk '{print $3}' | grep -v '^$' | head -n1)
fi
if [ -z "$U" ]; then
  U=$(awk -F: '$3>=1000 && $3<60000 {print $1}' /etc/passwd | head -n1)
fi
[ -z "$U" ] && { echo "NO_DESKTOP_USER"; exit 11; }
UID_N=$(id -u "$U")
if ! runuser -u "$U" -- true >/dev/null 2>&1; then
  echo "NO_RUNUSER"; exit 12
fi
GRD=$(runuser -u "$U" -- sh -c 'command -v grdctl' 2>/dev/null)
[ -z "$GRD" ] && { echo "NO_GRDCTL"; exit 14; }

# 3) 以桌面用户身份生成证书并开启 RDP（空密码，仅内网使用）
runuser -u "$U" -- env HOME="/home/$U" XDG_RUNTIME_DIR="/run/user/$UID_N" \
  DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$UID_N/bus" sh -c '
set -u
D="$HOME/.local/share/gnome-remote-desktop"
mkdir -p "$D"
cd "$D" || exit 1
if [ ! -f tls.key ] || [ ! -f tls.crt ]; then
  openssl genrsa -out tls.key 4096 >/dev/null 2>&1 || exit 15
  openssl req -new -key tls.key -out tls.csr -subj "/CN=grd-rdp" >/dev/null 2>&1 || exit 15
  openssl x509 -req -days 3650 -signkey tls.key -in tls.csr -out tls.crt >/dev/null 2>&1 || exit 15
  rm -f tls.csr
fi
grdctl rdp set-tls-key "$D/tls.key" || exit 16
grdctl rdp set-tls-cert "$D/tls.crt" || exit 16
grdctl rdp set-credentials "'"$U"'" "" || exit 17
grdctl rdp disable-view-only >/dev/null 2>&1 || true
grdctl rdp enable || exit 18
grdctl status 2>&1 || true
' || { echo "GRD_SETUP_FAILED"; exit 19; }

# 4) 放通 3389（有防火墙时尽力而为）
if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
  ufw allow 3389/tcp >/dev/null 2>&1 || true
fi
if command -v firewall-cmd >/dev/null 2>&1; then
  firewall-cmd --add-port=3389/tcp >/dev/null 2>&1 || true
fi
echo "GRD_USER=$U"
echo "GRD_UID=$UID_N"
echo "GRD_PORT=3389"
echo "GRD_ENABLED=1"
`

// qgaExec 通过 guest-exec 在 guest 内以 root 执行一段 shell，返回退出码与合并输出。
func qgaExec(ctx context.Context, domain, script string, timeout time.Duration) (int, string, error) {
	payload, err := json.Marshal(map[string]any{
		"execute": "guest-exec",
		"arguments": map[string]any{
			"path":           "/bin/sh",
			"arg":            []string{"-c", script},
			"capture-output": true,
		},
	})
	if err != nil {
		return -1, "", err
	}
	out, err := runVirsh(ctx, "qemu-agent-command", domain, "--timeout", "30", string(payload))
	if err != nil {
		return -1, out, err
	}
	var start struct {
		Return struct {
			PID int `json:"pid"`
		} `json:"return"`
		Error struct {
			Desc string `json:"desc"`
		} `json:"error"`
	}
	if jerr := json.Unmarshal([]byte(strings.TrimSpace(out)), &start); jerr != nil {
		return -1, out, fmt.Errorf("解析 guest-exec 响应失败: %w", jerr)
	}
	if start.Return.PID == 0 {
		return -1, out, fmt.Errorf("guest-exec 未返回 pid: %s", strings.TrimSpace(start.Error.Desc))
	}

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return -1, "", ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
		req := fmt.Sprintf(`{"execute":"guest-exec-status","arguments":{"pid":%d}}`, start.Return.PID)
		st, serr := runVirsh(ctx, "qemu-agent-command", domain, "--timeout", "15", req)
		if serr != nil {
			continue
		}
		var status struct {
			Return struct {
				Exited   bool   `json:"exited"`
				ExitCode int    `json:"exitcode"`
				Out      string `json:"out-data"`
				Err      string `json:"err-data"`
			} `json:"return"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(st)), &status) != nil || !status.Return.Exited {
			continue
		}
		stdout, _ := base64.StdEncoding.DecodeString(status.Return.Out)
		stderr, _ := base64.StdEncoding.DecodeString(status.Return.Err)
		return status.Return.ExitCode, string(stdout) + string(stderr), nil
	}
	return -1, "", fmt.Errorf("guest 内执行超时（%s）", timeout)
}

// enableGuestRDP 在桌面版 Linux guest 内开启 GNOME Remote Desktop 的 RDP。
func enableGuestRDP(parent context.Context, name string) protocol.QGAResp {
	ctx, cancel := context.WithTimeout(parent, 240*time.Second)
	defer cancel()

	resp := protocol.QGAResp{RDPPort: 3389}
	state := strings.ToLower(vmState(ctx, name))
	if !strings.HasPrefix(state, "running") {
		resp.ExitCode = -1
		resp.Hint = "虚机未运行，请先开机（GNOME 远程桌面需要图形会话）"
		return resp
	}
	if d := domainXMLOf(ctx, name); d != nil {
		resp.Configured = d.hasQGA()
	}
	if !resp.Configured {
		resp.ExitCode = -1
		resp.Hint = "虚机还没有 qemu-guest-agent 通道，请先点「安装 / 配置」"
		return resp
	}
	if _, err := runVirsh(ctx, "qemu-agent-command", name, "--timeout", "5", `{"execute":"guest-ping"}`); err != nil {
		resp.ExitCode = -1
		resp.Hint = "guest 内的 qemu-guest-agent 未运行，无法下发命令（请先安装并启动 qemu-guest-agent）"
		return resp
	}
	resp.Running = true

	code, output, err := qgaExec(ctx, name, grdScript, 180*time.Second)
	resp.Output = strings.TrimSpace(output)
	if err != nil {
		resp.ExitCode = -1
		resp.Hint = "通过 guest-agent 执行命令失败: " + err.Error()
		return resp
	}
	resp.ExitCode = code
	if code != 0 {
		switch {
		case strings.Contains(resp.Output, "NOT_DESKTOP"):
			resp.Hint = "guest 不是桌面版（未检测到 GNOME 图形会话），无法使用 GNOME 远程桌面"
		case strings.Contains(resp.Output, "NO_GRDCTL"):
			resp.Hint = "guest 内缺少 grdctl（gnome-remote-desktop），请先安装：apt install gnome-remote-desktop"
		case strings.Contains(resp.Output, "NO_DESKTOP_USER"):
			resp.Hint = "guest 内未找到桌面用户（UID>=1000），请先在虚机里创建并登录桌面会话"
		case strings.Contains(resp.Output, "NO_RUNUSER"):
			resp.Hint = "guest 内缺少 runuser（util-linux），无法切换到桌面用户"
		default:
			resp.Hint = "开启 GNOME 远程桌面失败：请确认虚机已登录图形桌面（GNOME/Wayland），且已安装 gnome-remote-desktop（grdctl）"
		}
		return resp
	}
	resp.Desktop = true
	resp.RDPEnabled = strings.Contains(resp.Output, "GRD_ENABLED=1")
	resp.RDPUser = kvLine(resp.Output, "GRD_USER")
	if port := kvLine(resp.Output, "GRD_PORT"); port != "" {
		if n, cerr := strconv.Atoi(port); cerr == nil && n > 0 {
			resp.RDPPort = n
		}
	}
	if resp.RDPEnabled {
		resp.Hint = fmt.Sprintf("已在 guest 内开启 GNOME 远程桌面（用户 %s，空密码，端口 %d），可直接用 mstsc 连接", resp.RDPUser, resp.RDPPort)
	}
	return resp
}

// kvLine 从 "KEY=VALUE" 输出里取值。
func kvLine(output, key string) string {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, key+"=") {
			return strings.TrimSpace(strings.TrimPrefix(line, key+"="))
		}
	}
	return ""
}
