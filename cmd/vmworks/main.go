// Command vmworks 是 vmworks 服务端：Web 控制台 + agent 接入 + SQLite 状态存储。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/zhbmath/vmworks/internal/auth"
	"github.com/zhbmath/vmworks/internal/hostprep"
	"github.com/zhbmath/vmworks/internal/idgen"
	"github.com/zhbmath/vmworks/internal/selfupdate"
	"github.com/zhbmath/vmworks/internal/server"
	"github.com/zhbmath/vmworks/internal/store"
)

var version = "dev"

type config struct {
	Addr        string `json:"addr"`
	DataDir     string `json:"data_dir"`
	PublicURL   string `json:"public_url,omitempty"`
	MCPEnabled  bool   `json:"mcp_enabled"`
	MCPToken    string `json:"mcp_token,omitempty"`
	AdminUser   string `json:"admin_user"`
	Version     string `json:"version"`
	InstalledAt int64  `json:"installed_at"`
}

type options struct {
	install       bool
	initOnly      bool
	addr          string
	dataDir       string
	publicURL     string
	mcp           bool
	agentDir      string
	debug         bool
	resetPassword bool
	adminUser     string
	autoUpdate    bool
	updateMode    string
	updateRepo    string
}

func main() {
	args := os.Args[1:]
	cmd := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd = strings.ToLower(args[0])
		args = args[1:]
	}

	fs := flag.NewFlagSet("vmworks", flag.ExitOnError)
	install := fs.Bool("install", false, "初始化本地安装并启动服务")
	initOnly := fs.Bool("init", false, "仅初始化（创建配置与管理员账号）后退出")
	addr := fs.String("addr", "", "监听地址，例如 192.168.0.1:8008（默认 0.0.0.0:8008）")
	dataDir := fs.String("data-dir", "", "数据目录（存放 SQLite 与配置）")
	publicURL := fs.String("public-url", "", "对外访问地址，例如 https://vm.example.com（反向代理场景）")
	mcp := fs.Bool("mcp", false, "启用只读 MCP 端点 /mcp")
	agentDir := fs.String("agent-dir", "", "从磁盘目录提供 agent 二进制（开发调试用）")
	debug := fs.Bool("debug", false, "输出详细访问日志")
	autoUpdate := fs.Bool("auto-update", true, "自动检查 GitHub Releases 并升级服务端（默认开启）")
	updateMode := fs.String("update-mode", "", "自动检查周期：daily(每天)/weekly(每周)/manual(手动)，默认由控制台设置决定")
	updateRepo := fs.String("update-repo", "zhbmath/vmworks", "自动升级使用的 GitHub 仓库")
	showVersion := fs.Bool("version", false, "打印版本号")
	serviceMode := fs.Bool("service", false, "以系统服务方式运行（由服务管理器传入）")
	resetPw := fs.Bool("reset-password", false, "重置管理员密码")
	adminUser := fs.String("user", "admin", "管理员用户名")
	jsonOut := fs.Bool("json", false, "host-check / host-prepare 以 JSON 输出")
	reboot := fs.Bool("reboot", false, "host-prepare 完成后重启宿主机")
	hostUser := fs.String("host-user", "", "host-prepare 需要加入 libvirt/kvm 组的系统用户")
	kargs := fs.String("kargs", "", "host-prepare 额外追加的内核参数（逗号分隔）")
	fs.Usage = usage
	fs.Parse(args) //nolint:errcheck

	if *showVersion || cmd == "version" || cmd == "v" {
		fmt.Printf("vmworks %s (go %s, %s/%s)\n", version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
		return
	}
	switch cmd {
	case "", "serve", "run", "install", "init", "host-check", "host-prepare":
	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n\n", cmd)
		usage()
		os.Exit(2)
	}
	if cmd == "install" {
		*install = true
	}
	if cmd == "init" {
		*initOnly = true
	}
	if cmd == "host-check" || cmd == "host-prepare" {
		hopts := hostprep.Options{
			Apply:  cmd == "host-prepare",
			Reboot: *reboot,
			User:   *hostUser,
		}
		if *kargs != "" {
			hopts.ExtraArgs = strings.Split(*kargs, ",")
		}
		runHostCommand(hopts, *jsonOut)
		return
	}

	opts := options{
		install:       *install,
		initOnly:      *initOnly,
		addr:          *addr,
		dataDir:       *dataDir,
		publicURL:     *publicURL,
		mcp:           *mcp,
		agentDir:      *agentDir,
		debug:         *debug,
		resetPassword: *resetPw,
		adminUser:     *adminUser,
		autoUpdate:    *autoUpdate,
		updateMode:    *updateMode,
		updateRepo:    *updateRepo,
	}
	// Windows 服务方式启动时（由 SCM 拉起），交给 svc.Run 托管并汇报状态
	if *serviceMode || isServiceProcess() {
		if handled, serr := maybeRunAsService(opts); handled {
			if serr != nil {
				log.Printf("服务运行失败: %v", serr)
				os.Exit(1)
			}
			return
		}
	}
	if err := run(opts); err != nil {
		log.Printf("启动失败: %v", err)
		os.Exit(1)
	}
}

// isServiceProcess 在 Windows 上判断当前进程是否由服务管理器启动。
func isServiceProcess() bool {
	handled, _ := isWindowsService()
	return handled
}
func usage() {
	out := os.Stderr
	fmt.Fprintf(out, `vmworks %s - 简单实用的虚拟机管理平台

用法:
  vmworks --addr 192.168.0.1:8008                 简易测试：前台直接运行（Ctrl-C 退出）
  vmworks --install --addr 192.168.0.1:8008       正式安装：注册系统服务并设为开机自启
  vmworks serve [--addr host:port] [--data-dir DIR]  以服务方式前台运行
  vmworks init [--addr host:port]             仅初始化并打印登录信息
  vmworks host-check                          检查本机虚拟化 / GPU 直通环境
  vmworks host-prepare [--reboot --host-user U]  一键配置上述环境
  vmworks --reset-password [--user admin]
  vmworks --version
  vmworks --mcp                              启用只读 MCP 端点 /mcp

说明:
  服务端把 Web 控制台、节点代理程序和集群状态（单个 SQLite 文件）打包在一起。
  - 只带 --addr 时在前台运行，适合临时测试；
  - 带 --install 时会创建管理员账号、把程序注册为系统服务（Windows 用服务管理器，
    Linux 用 systemd unit 并 systemctl enable --now），随后立即返回，可通过
    sc start/stop 或 systemctl status/restart vmworks 管理。
  - 默认开启服务端自动升级：启动 45 秒后检查一次 GitHub Releases，之后按控制台设置的
    周期（每天 / 每周 / 手动）继续检查；发现新版本时下载当前平台二进制、自检通过后
    替换自身并重启（--auto-update=false 关闭，--update-mode 设定初始周期，
    控制台「设置 → 版本更新」可随时改成每天 / 每周 / 手动并立即检查）。
  host-check / host-prepare 覆盖: CPU 虚拟化、IOMMU、Re-Size BAR / ACS / AER（BIOS 项检查）、
  内核参数（amd_iommu / intel_iommu、iommu=pt、vfio-pci.ids）、vfio 模块、nouveau 黑名单、
  qemu/libvirt 软件包、libvirtd 服务、libvirt/kvm 用户组与 /dev/kvm。
`, version)
}

// runHostCommand 执行宿主机环境检查 / 配置并输出结果。
func runHostCommand(opts hostprep.Options, asJSON bool) {
	var rep *hostprep.Report
	if opts.Apply {
		rep = hostprep.Apply(opts)
	} else {
		rep = hostprep.Check(opts)
	}
	if asJSON {
		b, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "序列化失败: %v\n", err)
			return
		}
		fmt.Println(string(b))
		return
	}
	fmt.Print(hostprep.FormatText(rep))
}

// printHostSummary 在安装流程里打印一行宿主机环境摘要。
func printHostSummary() {
	rep := hostprep.Check(hostprep.Options{})
	if !rep.Supported {
		return
	}
	fmt.Printf(" 宿主机环境     : 通过 %d · 警告 %d · 失败 %d", rep.Summary.OK, rep.Summary.Warn, rep.Summary.Fail)
	if rep.Summary.Warn+rep.Summary.Fail > 0 {
		fmt.Print("（vmworks host-check 查看详情，vmworks host-prepare 自动配置）")
	}
	fmt.Println()
	if rep.Summary.Warn+rep.Summary.Fail > 0 {
		fmt.Println("------------------------------------------------------------")
		for _, it := range rep.Items {
			if it.Status == hostprep.StatusOK || it.Status == hostprep.StatusSkip {
				continue
			}
			mark := "!"
			if it.Status == hostprep.StatusFail {
				mark = "x"
			}
			fmt.Printf("  [%s] %s: %s\n", mark, it.Title, it.Detail)
		}
		fmt.Println("------------------------------------------------------------")
	}
}

// app 是初始化完成的服务端实例，可由 CLI 前台运行，也可由系统服务托管。
type app struct {
	cfg      *config
	dir      string
	password string
	st       *store.Store
	srv      *server.Server
	http     *http.Server
	lg       *log.Logger
	ctx      context.Context
	cancel   context.CancelFunc
	errCh    chan error
	stopped  chan struct{}
	once     sync.Once
}

// initApp 读取配置、打开数据库、必要时创建管理员，并构建服务端（尚未开始监听）。
func initApp(opts options, out io.Writer) (*app, error) {
	// 清理上次自动升级留下的 vmworks.exe.old（Windows）
	if exe, err := os.Executable(); err == nil {
		selfupdate.CleanupOld(exe)
	}
	dir := resolveDataDir(opts.dataDir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("创建数据目录 %s 失败: %w", dir, err)
	}

	cfg, exists := loadConfig(dir)
	if !exists {
		cfg = &config{InstalledAt: time.Now().Unix()}
	}
	if opts.addr != "" {
		cfg.Addr = opts.addr
	}
	if opts.publicURL != "" {
		cfg.PublicURL = strings.TrimRight(opts.publicURL, "/")
	}
	if opts.mcp {
		cfg.MCPEnabled = true
	}
	if cfg.AdminUser == "" {
		cfg.AdminUser = opts.adminUser
	}
	if cfg.AdminUser == "" {
		cfg.AdminUser = "admin"
	}
	if cfg.Addr == "" {
		cfg.Addr = "0.0.0.0:8008"
	}
	if cfg.MCPEnabled && cfg.MCPToken == "" {
		cfg.MCPToken = idgen.Hex(24)
	}
	cfg.DataDir = dir
	cfg.Version = version

	dbPath := filepath.Join(dir, "vmworks.db")
	st, err := store.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}

	password := ""
	n, err := st.CountUsers()
	if err != nil {
		st.Close()
		return nil, err
	}
	if n == 0 {
		password = idgen.Password(16)
		hash, herr := auth.HashPassword(password)
		if herr != nil {
			st.Close()
			return nil, herr
		}
		if _, cerr := st.CreateUser(cfg.AdminUser, hash, "admin"); cerr != nil {
			st.Close()
			return nil, fmt.Errorf("创建管理员失败: %w", cerr)
		}
		st.AddEvent("info", "install", "", "", "完成本地安装，创建管理员 "+cfg.AdminUser)
	}
	if err := saveConfig(dir, cfg); err != nil {
		st.Close()
		return nil, fmt.Errorf("写入配置文件失败: %w", err)
	}

	a := &app{
		cfg:      cfg,
		dir:      dir,
		password: password,
		st:       st,
		lg:       log.New(out, "", log.LstdFlags),
		errCh:    make(chan error, 1),
		stopped:  make(chan struct{}),
	}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.srv = server.New(server.Config{
		Addr:       cfg.Addr,
		DataDir:    dir,
		Version:    version,
		PublicURL:  cfg.PublicURL,
		AgentDir:   opts.agentDir,
		MCPEnabled: cfg.MCPEnabled,
		MCPToken:   cfg.MCPToken,
		Debug:      opts.debug,
	}, st, a.lg)
	return a, nil
}

// Start 启动维护任务、自动升级与 HTTP 监听（后台运行，不阻塞）。
func (a *app) Start(opts options) error {
	go a.srv.StartMaintenance(a.ctx)
	if opts.autoUpdate {
		mode := opts.updateMode
		if v, err := a.st.GetSetting("update_mode"); err == nil && v != "" {
			mode = v
		}
		up := selfupdate.NewManager(selfupdate.Options{
			Repo:    opts.updateRepo,
			Current: version,
			Mode:    mode,
			Logger:  a.lg,
			OnUpgrade: func(from, to string) {
				a.st.AddEvent("info", "server.upgrade", "", "",
					fmt.Sprintf("服务端自动升级 %s → %s", from, to))
			},
		})
		a.srv.SetUpdater(up)
		go up.Run(a.ctx)
	}
	ln, err := net.Listen("tcp", a.cfg.Addr)
	if err != nil {
		return fmt.Errorf("监听 %s 失败: %w", a.cfg.Addr, err)
	}
	a.http = &http.Server{
		Handler:           a.srv.Handler(),
		ReadHeaderTimeout: 20 * time.Second,
		IdleTimeout:       180 * time.Second,
	}
	go func() {
		err := a.http.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.errCh <- err
		}
		close(a.stopped)
	}()
	return nil
}

// Stop 优雅关闭（幂等）。
func (a *app) Stop() {
	a.once.Do(func() {
		a.cancel()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		a.srv.Close()
		if a.http != nil {
			_ = a.http.Shutdown(shCtx)
		}
		a.st.Close()
	})
}

// Wait 阻塞直到监听结束，返回监听错误。
func (a *app) Wait() error {
	select {
	case err := <-a.errCh:
		<-a.stopped
		return err
	case <-a.stopped:
		return nil
	}
}

func run(opts options) error {
	a, err := initApp(opts, os.Stdout)
	if err != nil {
		return err
	}
	defer a.Stop()

	if opts.resetPassword {
		return resetPassword(a.st, a.cfg.AdminUser)
	}

	// --install：注册为系统服务并开机自启，然后退出（服务在后台常驻）。
	if opts.install {
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("获取可执行文件路径失败: %w", err)
		}
		if err := installService(exe, a.cfg.Addr, a.dir); err != nil {
			return err
		}
		printInstallBanner(a.cfg, a.dir, a.password)
		fmt.Printf(" 系统服务        : 已注册为 %s 并设为开机自启（%s）\n", serviceName, runtime.GOOS)
		if hint := serviceHint(); hint != "" {
			fmt.Printf(" 服务管理        : %s\n", hint)
		}
		fmt.Printf(" 服务日志        : %s\n", filepath.Join(a.dir, "vmworks.log"))
		fmt.Println("============================================================")
		fmt.Println()
		if runtime.GOOS == "linux" {
			printHostSummary()
		}
		return nil
	}

	if a.password != "" || opts.initOnly {
		printInstallBanner(a.cfg, a.dir, a.password)
		if runtime.GOOS == "linux" {
			printHostSummary()
		}
	} else {
		printServeBanner(a.cfg, a.dir)
	}
	if opts.initOnly {
		return nil
	}

	if err := a.Start(opts); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		fmt.Println("\n正在关闭服务 ...")
		a.Stop()
	}()
	err = a.Wait()
	a.lg.Println("已退出")
	return err
}

func resetPassword(st *store.Store, username string) error {
	u, err := st.UserByUsername(username)
	if err != nil {
		return fmt.Errorf("用户 %q 不存在: %w", username, err)
	}
	pw := idgen.Password(16)
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	if err := st.UpdatePassword(u.ID, hash); err != nil {
		return err
	}
	_ = st.DeleteUserSessions(u.ID)
	st.AddEvent("info", "auth.reset", "", "", "重置了管理员密码")
	fmt.Println()
	fmt.Println("============================================================")
	fmt.Printf(" 已重置管理员密码 / password reset\n  用户名 User    : %s\n  新密码 Password: %s\n", u.Username, pw)
	fmt.Println("============================================================")
	fmt.Println()
	return nil
}

func loadConfig(dir string) (*config, bool) {
	b, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		return nil, false
	}
	var c config
	if json.Unmarshal(b, &c) != nil {
		return nil, false
	}
	return &c, true
}

func saveConfig(dir string, c *config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "config.json"), b, 0o600)
}

func resolveDataDir(flagVal string) string {
	if flagVal != "" {
		return flagVal
	}
	if v := os.Getenv("VMWORKS_DATA_DIR"); v != "" {
		return v
	}
	if runtime.GOOS != "windows" && isRoot() {
		return "/var/lib/vmworks"
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "vmworks")
	}
	return "./data"
}

// accessURLs 依据监听地址推导可访问的控制台地址。
func accessURLs(addr string) []string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return []string{"http://" + addr}
	}
	if host != "" && host != "0.0.0.0" && host != "::" {
		return []string{fmt.Sprintf("http://%s:%s", host, port)}
	}
	urls := []string{fmt.Sprintf("http://127.0.0.1:%s", port)}
	ifaces, err := net.Interfaces()
	if err != nil {
		return urls
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipnet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() {
				continue
			}
			urls = append(urls, fmt.Sprintf("http://%s:%s", ip4.String(), port))
		}
	}
	return urls
}

func printInstallBanner(cfg *config, dir, password string) {
	urls := accessURLs(cfg.Addr)
	fmt.Println()
	fmt.Println("============================================================")
	fmt.Printf(" vmworks %s 已安装并启动 / installed and running\n", version)
	fmt.Println("------------------------------------------------------------")
	fmt.Printf("  版本 Version    : %s\n", version)
	for i, u := range urls {
		label := "登录地址 Console"
		if i > 0 {
			label = "               "
		}
		fmt.Printf("  %s : %s\n", label, u)
	}
	fmt.Printf("  用户名 User     : %s\n", cfg.AdminUser)
	if password != "" {
		fmt.Printf("  密码   Password : %s\n", password)
	} else {
		fmt.Printf("  密码   Password : （沿用已有密码，可用 --reset-password 重置）\n")
	}
	fmt.Printf("  数据目录 Data   : %s\n", dir)
	if cfg.MCPEnabled {
		base := ""
		if len(urls) > 0 {
			base = urls[0]
		}
		fmt.Printf("  MCP 端点        : %s/mcp（Authorization: Bearer %s）\n", base, cfg.MCPToken)
	}
	fmt.Println("------------------------------------------------------------")
	fmt.Println(" 请登录后立即修改密码 / please change the password after login")
	fmt.Println("============================================================")
	fmt.Println()
}

func printServeBanner(cfg *config, dir string) {
	fmt.Printf("\nvmworks %s 正在运行 / listening on %s\n", version, cfg.Addr)
	fmt.Printf("  版本 Version  : %s\n", version)
	for _, u := range accessURLs(cfg.Addr) {
		fmt.Printf("  控制台 Console: %s\n", u)
	}
	fmt.Printf("  数据目录 Data : %s\n\n", dir)
}
