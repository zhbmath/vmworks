//go:build linux || darwin

package selfupdate

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// Apply 用新二进制替换当前可执行文件（同目录写临时文件后原子 rename）。
func Apply(data []byte, want, exe string) error {
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return fmt.Errorf("写入 %s 失败（需要 root 权限）: %w", tmp, err)
	}
	out, err := exec.Command(tmp, "--version").CombinedOutput()
	if err != nil || !strings.Contains(string(out), want) {
		_ = os.Remove(tmp)
		return fmt.Errorf("新版本自检失败（%v）: %s", err, strings.TrimSpace(string(out)))
	}
	if rerr := os.Rename(tmp, exe); rerr != nil {
		_ = os.Remove(tmp)
		return rerr
	}
	return nil
}

// Restart 重启自身：systemd 托管时直接退出由服务拉起，前台运行时拉起新进程。
func Restart(exe string, lg *log.Logger) {
	if os.Getppid() == 1 {
		os.Exit(0) // systemd Restart=always 会以新二进制重新启动
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		lg.Printf("拉起新版本失败，请手工重启: %v", err)
		return
	}
	lg.Printf("已拉起新版本（pid %d），当前进程退出", cmd.Process.Pid)
	os.Exit(0)
}
