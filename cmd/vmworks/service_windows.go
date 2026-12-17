//go:build windows

package main

import (
	"fmt"

	"golang.org/x/sys/windows/svc/mgr"
)

// serviceName 是注册到 Windows 服务管理器里的服务名。
const serviceName = "vmworks"

// installService 把当前可执行文件注册为 Windows 服务（开机自启）并立即启动。
func installService(exePath, addr, dataDir string) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("无法连接服务管理器（请以管理员身份运行）: %w", err)
	}
	defer m.Disconnect()

	if s, oerr := m.OpenService(serviceName); oerr == nil {
		defer s.Close()
		// 服务已存在：确保它是自启动并处于运行状态。
		if cfg, cerr := s.Config(); cerr == nil && cfg.StartType != mgr.StartAutomatic {
			cfg.StartType = mgr.StartAutomatic
			_ = s.UpdateConfig(cfg)
		}
		if serr := s.Start(); serr != nil && serr != fmt.Errorf("service already running") {
			_ = serr // 已在运行时 Start 会返回错误，忽略
		}
		return nil
	}

	s, err := m.CreateService(serviceName, exePath, mgr.Config{
		DisplayName: "vmworks",
		Description: "vmworks 虚拟机管理平台（Web 控制台 + 节点代理 + SQLite 状态存储）",
		StartType:   mgr.StartAutomatic,
	}, "serve", "--addr", addr, "--data-dir", dataDir)
	if err != nil {
		return fmt.Errorf("注册 Windows 服务失败: %w", err)
	}
	defer s.Close()
	if err := s.Start(); err != nil {
		return fmt.Errorf("服务已注册，但启动失败: %w（可稍后执行 sc start %s）", err, serviceName)
	}
	return nil
}

// serviceHint 返回安装后的服务管理命令提示。
func serviceHint() string {
	return "sc query vmworks / sc start vmworks / sc stop vmworks / sc delete vmworks"
}
