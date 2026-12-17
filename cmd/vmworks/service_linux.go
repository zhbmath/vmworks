//go:build linux

package main

import (
	"fmt"
	"os"
	"os/exec"
)

// serviceName 是 systemd 服务名。
const serviceName = "vmworks"

const unitPath = "/etc/systemd/system/vmworks.service"

// installService 写入 systemd unit 并 enable --now，实现开机自启。
func installService(exePath, addr, dataDir string) error {
	unit := fmt.Sprintf(`[Unit]
Description=vmworks 虚拟机管理平台
Documentation=https://github.com/zhbmath/vmworks
After=network-online.target libvirtd.service
Wants=network-online.target

[Service]
Type=simple
ExecStart=%s serve --addr %s --data-dir %s
Restart=always
RestartSec=3
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
`, exePath, addr, dataDir)

	if err := os.WriteFile(unitPath, []byte(unit), 0o644); err != nil {
		return fmt.Errorf("写入 %s 失败（需要 root 权限）: %w", unitPath, err)
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return fmt.Errorf("未找到 systemctl，已写入 %s，请手工启用服务", unitPath)
	}
	if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl daemon-reload 失败: %v\n%s", err, out)
	}
	if out, err := exec.Command("systemctl", "enable", "--now", serviceName).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl enable --now %s 失败: %v\n%s", serviceName, err, out)
	}
	return nil
}

// serviceHint 返回安装后的服务管理命令提示。
func serviceHint() string {
	return "systemctl status vmworks / systemctl restart vmworks / journalctl -u vmworks -f"
}

// maybeRunAsService Linux 由 systemd 直接托管前台进程，无需 SCM 交互。
func maybeRunAsService(options) (bool, error) { return false, nil }

// isWindowsService Linux 上没有服务管理器握手。
func isWindowsService() (bool, error) { return false, nil }
