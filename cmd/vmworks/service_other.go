//go:build !windows && !linux

package main

import (
	"errors"
	"runtime"
)

// serviceName 是与各平台一致的服务名。
const serviceName = "vmworks"

// installService 在不支持系统服务的平台上直接返回提示。
func installService(_, _, _ string) error {
	return errors.New("当前平台（" + runtime.GOOS + "）不支持注册系统服务，请直接前台运行: vmworks --addr <host:port>")
}

// serviceHint 返回安装后的服务管理命令提示。
func serviceHint() string { return "" }

// maybeRunAsService 该平台不支持系统服务。
func maybeRunAsService(options) (bool, error) { return false, nil }

// isWindowsService 该平台没有服务管理器握手。
func isWindowsService() (bool, error) { return false, nil }
