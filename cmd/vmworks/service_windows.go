//go:build windows

package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// serviceName 是注册到 Windows 服务管理器里的服务名。
const serviceName = "vmworks"

// isWindowsService 判断当前进程是否由 SCM 启动。
func isWindowsService() (bool, error) {
	ok, err := svc.IsWindowsService()
	return ok, err
}

// maybeRunAsService 判断当前进程是否由服务管理器启动；是则由 SCM 托管运行。
func maybeRunAsService(opts options) (bool, error) {
	ok, err := svc.IsWindowsService()
	if err != nil || !ok {
		return false, nil
	}
	return true, svc.Run(serviceName, &serviceHandler{opts: opts})
}

// serviceHandler 实现 svc.Handler：向 SCM 汇报 Running，并响应 Stop / Shutdown。
type serviceHandler struct {
	opts options
}

func (h *serviceHandler) Execute(_ []string, r <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}

	// 服务没有控制台，日志写进数据目录下的 vmworks.log
	out, closeLog := serviceLog(h.opts.dataDir)
	defer closeLog()

	a, err := initApp(h.opts, out)
	if err != nil {
		fmt.Fprintf(out, "服务初始化失败: %v\n", err)
		status <- svc.Status{State: svc.Stopped}
		return true, 1
	}
	if err := a.Start(h.opts); err != nil {
		fmt.Fprintf(out, "服务启动失败: %v\n", err)
		a.Stop()
		status <- svc.Status{State: svc.Stopped}
		return true, 2
	}

	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case c := <-r:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				a.Stop()
				return false, 0
			}
		case <-a.stopped:
			select {
			case err := <-a.errCh:
				fmt.Fprintf(out, "服务监听异常退出: %v\n", err)
			default:
			}
			a.Stop()
			status <- svc.Status{State: svc.Stopped}
			return true, 3
		}
	}
}

// serviceLog 打开数据目录下的日志文件；失败时退回 stderr。
func serviceLog(dataDir string) (io.Writer, func()) {
	dir := resolveDataDir(dataDir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return os.Stderr, func() {}
	}
	f, err := os.OpenFile(filepath.Join(dir, "vmworks.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return os.Stderr, func() {}
	}
	fmt.Fprintf(f, "\n==== vmworks 服务启动 %s ====\n", time.Now().Format("2006-01-02 15:04:05"))
	return f, func() { _ = f.Close() }
}

// installService 把当前可执行文件注册为 Windows 服务（开机自启）并立即启动。
// 服务以 `--service` 启动，监听地址等参数从配置文件读取。
func installService(exePath, addr, dataDir string) error {
	m, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("无法连接服务管理器（请以管理员身份运行）: %w", err)
	}
	defer m.Disconnect()

	args := []string{"--service", "--data-dir", dataDir}
	if s, oerr := m.OpenService(serviceName); oerr == nil {
		defer s.Close()
		// 服务已存在：把启动参数更新为 --service（旧版注册的是 serve --addr ...，缺少 SCM 握手）
		binPath := fmt.Sprintf(`"%s" --service --data-dir "%s"`, exePath, dataDir)
		if out, cerr := exec.Command("sc.exe", "config", serviceName, "binPath=", binPath, "start=", "auto").CombinedOutput(); cerr != nil {
			return fmt.Errorf("更新服务启动参数失败: %v\n%s", cerr, strings.TrimSpace(string(out)))
		}
		_ = exec.Command("sc.exe", "stop", serviceName).Run()
		if err := s.Start(); err == nil && waitRunning(s, 10*time.Second) {
			return nil
		}
		// 旧注册残留（例如卡在 START_PENDING）无法直接启动，提示人工清掉后重装
		return fmt.Errorf("服务已存在但无法启动（可能停留在 START_PENDING）。请以管理员身份先执行:\n"+
			"  sc stop %s & sc delete %s\n"+
			"然后重新运行 vmworks --install", serviceName, serviceName)
	}

	s, err := m.CreateService(serviceName, exePath, mgr.Config{
		DisplayName: "vmworks",
		Description: "vmworks 虚拟机管理平台（Web 控制台 + 节点代理 + SQLite 状态存储）",
		StartType:   mgr.StartAutomatic,
	}, args...)
	if err != nil {
		return fmt.Errorf("注册 Windows 服务失败: %w", err)
	}
	defer s.Close()
	if err := s.Start(); err != nil {
		return fmt.Errorf("服务已注册，但启动失败: %w（稍后可执行 sc start %s，日志见数据目录 vmworks.log）", err, serviceName)
	}
	return nil
}

// waitRunning 轮询服务状态，直到进入 RUNNING。
func waitRunning(s *mgr.Service, limit time.Duration) bool {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		st, err := s.Query()
		if err != nil {
			return false
		}
		if st.State == svc.Running {
			return true
		}
		if st.State == svc.Stopped {
			return false
		}
		time.Sleep(300 * time.Millisecond)
	}
	return false
}

// serviceHint 返回安装后的服务管理命令提示。
func serviceHint() string {
	return "sc query vmworks / sc start vmworks / sc stop vmworks / sc delete vmworks"
}
