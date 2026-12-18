//go:build windows

package selfupdate

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const detachedProcess = 0x00000008

// Apply 替换当前可执行文件：Windows 上先把运行中的 exe 改名，再把新文件放到原路径。
func Apply(data []byte, want, exe string) error {
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return fmt.Errorf("写入 %s 失败（需要管理员权限）: %w", tmp, err)
	}
	out, err := exec.Command(tmp, "--version").CombinedOutput()
	if err != nil || !strings.Contains(string(out), want) {
		_ = os.Remove(tmp)
		return fmt.Errorf("新版本自检失败（%v）: %s", err, strings.TrimSpace(string(out)))
	}
	old := exe + ".old"
	_ = os.Remove(old) // 清理上次升级的残留（可能仍被占用，忽略）
	if rerr := os.Rename(exe, old); rerr != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("重命名 %s 失败（需要管理员权限）: %w", exe, rerr)
	}
	if rerr := os.Rename(tmp, exe); rerr != nil {
		_ = os.Rename(old, exe)
		_ = os.Remove(tmp)
		return rerr
	}
	return nil
}

// isService 判断当前进程是否由 Windows 服务管理器托管（服务指向同一个可执行文件）。
func isService(exe string) bool {
	out, err := exec.Command("sc.exe", "qc", "vmworks").Output()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(out)), strings.ToLower(filepath.Base(exe)))
}

// Restart 重启自身：服务方式下由延时脚本拉起服务；前台运行时由脚本在退出后重新拉起进程。
func Restart(exe string, lg *log.Logger) {
	if isService(exe) {
		bat := filepath.Join(os.TempDir(), "vmworks-update.bat")
		script := "@echo off\r\ntimeout /t 3 /nobreak >nul\r\nsc start vmworks >nul 2>&1\r\ndel \"%~f0\"\r\n"
		if err := os.WriteFile(bat, []byte(script), 0o644); err != nil {
			lg.Printf("写重启脚本失败，请手工重启服务: %v", err)
			return
		}
		cmd := exec.Command("cmd.exe", "/c", "start", "/b", bat)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: detachedProcess}
		if err := cmd.Start(); err != nil {
			lg.Printf("触发重启失败，请手工重启服务: %v", err)
			return
		}
		lg.Printf("3 秒后重启 vmworks 服务，当前进程退出")
		os.Exit(0)
	}

	// 非服务方式（前台 / 双击运行）：没有服务管理器负责拉起，用独立脚本在进程退出后重启新版本
	bat := filepath.Join(os.TempDir(), "vmworks-update-restart.bat")
	script := "@echo off\r\ntimeout /t 2 /nobreak >nul\r\nstart \"vmworks\" " + cmdLine(exe, os.Args[1:]) + "\r\ndel \"%~f0\"\r\n"
	if err := os.WriteFile(bat, []byte(script), 0o644); err != nil {
		lg.Printf("写重启脚本失败，文件已替换，请手工重启 vmworks: %v", err)
		return
	}
	cmd := exec.Command("cmd.exe", "/c", "start", "/b", bat)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: detachedProcess}
	if err := cmd.Start(); err != nil {
		lg.Printf("触发重启失败，文件已替换，请手工重启 vmworks: %v", err)
		return
	}
	lg.Printf("2 秒后以新版本重启 vmworks，当前进程退出")
	os.Exit(0)
}

// cmdLine 把可执行文件与原始参数拼成一条可在批处理里使用的命令行。
func cmdLine(exe string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quoteArg(exe))
	for _, a := range args {
		parts = append(parts, quoteArg(a))
	}
	return strings.Join(parts, " ")
}

func quoteArg(s string) string {
	if s == "" {
		return `""`
	}
	if !strings.ContainsAny(s, " \t\"") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// CleanupOld 清理上一次升级留下的 vmworks.exe.old。
func CleanupOld(exe string) {
	old := exe + ".old"
	if _, err := os.Stat(old); err == nil {
		_ = os.Remove(old)
	}
}
