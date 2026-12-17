//go:build linux || darwin

package agent

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// applyUpgrade 用下载到的新二进制替换当前可执行文件，并做版本自检。
func (a *Agent) applyUpgrade(data []byte, want string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = resolved
	}
	tmp := exe + ".new"
	if werr := os.WriteFile(tmp, data, 0o755); werr != nil {
		return fmt.Errorf("写入 %s 失败（agent 需要 root 权限）: %w", tmp, werr)
	}
	out, verr := exec.Command(tmp, "--version").CombinedOutput()
	if verr != nil || !strings.Contains(string(out), want) {
		_ = os.Remove(tmp)
		return fmt.Errorf("新版本自检失败（%v）: %s", verr, strings.TrimSpace(string(out)))
	}
	if rerr := os.Rename(tmp, exe); rerr != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("替换 %s 失败: %w", exe, rerr)
	}
	a.log.Printf("已替换可执行文件: %s", exe)
	return nil
}

// restartSelf 替换完成后重启自身：systemd 托管时直接退出由服务拉起，否则自行 fork。
func (a *Agent) restartSelf() {
	if os.Getppid() == 1 {
		a.log.Printf("由服务管理器托管，退出后将以新版本重新启动")
		os.Exit(0)
	}
	exe, err := os.Executable()
	if err != nil {
		a.log.Printf("无法获取自身路径，请手工重启: %v", err)
		os.Exit(1)
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if serr := cmd.Start(); serr != nil {
		a.log.Printf("拉起新进程失败，请手工重启: %v", serr)
		os.Exit(1)
	}
	a.log.Printf("已拉起新版本进程（pid %d），当前进程退出", cmd.Process.Pid)
	os.Exit(0)
}
