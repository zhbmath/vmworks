//go:build !linux && !darwin

package agent

import (
	"fmt"
	"runtime"
)

// applyUpgrade 在 Windows 等平台上无法替换正在运行的可执行文件，提示手工升级。
func (a *Agent) applyUpgrade(_ []byte, want string) error {
	return fmt.Errorf("当前平台（%s）不支持自动替换运行中的程序，请重新安装 agent 到 %s", runtime.GOOS, want)
}

// restartSelf 该平台无需自动重启。
func (a *Agent) restartSelf() {}
