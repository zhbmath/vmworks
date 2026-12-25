// Package agent 实现 vmworks 节点代理：主动外连服务端，上报主机与虚拟机信息，
// 并接受终端、命令执行、TCP 隧道等指令。
package agent

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/zhbmath/vmworks/internal/hostprep"
	"github.com/zhbmath/vmworks/internal/protocol"
)

const (
	defaultInterval  = 15 * time.Second
	inventoryPeriod  = 60 * time.Second
	maxOutputBytes   = 256 * 1024
	heartbeatPongTTL = 120 * time.Second
)

// Config 是 agent 运行参数。
type Config struct {
	ServerURL      string
	Token          string
	Name           string
	Insecure       bool
	Interval       time.Duration
	ListenAddr     string
	Version        string
	AutoUpdate     bool          // 自动跟随服务端版本升级
	UpdateInterval time.Duration // 版本复查间隔（默认 1 小时）
	Logger         *log.Logger
}

// Agent 是节点代理。
type Agent struct {
	cfg      Config
	log      *log.Logger
	hostname string
	// plat 是启动时探测到的虚拟化平台：pve / libvirt / none。
	plat string

	mu            sync.Mutex // 保护 serverVersion
	serverVersion string
	upMu          sync.Mutex // 串行化自动升级
	lastUpgrade   time.Time
	upTries       int
	lastWant      string // 上次尝试升级到的目标版本，用于版本变化时重置退避
}

// New 创建 agent。
func New(cfg Config) *Agent {
	if cfg.Interval <= 0 {
		cfg.Interval = defaultInterval
	}
	lg := cfg.Logger
	if lg == nil {
		lg = log.New(os.Stderr, "[vmworks-agent] ", log.LstdFlags)
	}
	hn, _ := os.Hostname()
	if cfg.Name == "" {
		cfg.Name = hn
	}
	a := &Agent{cfg: cfg, log: lg, hostname: hn}
	// 启动时先探测宿主机用的是哪套虚拟化工具栈（PVE / 原生 libvirt / 无）
	a.plat = detectPlatform()
	if a.plat != platformNone {
		a.log.Printf("检测到虚拟化平台: %s", a.plat)
	} else {
		a.log.Printf("未检测到虚拟化平台（仅主机监控）")
	}
	return a
}

// platform 返回启动时探测到的虚拟化平台。
func (a *Agent) platform() string {
	if a.plat == "" {
		return platformNone
	}
	return a.plat
}

// Run 启动 agent。ListenAddr 非空时进入被动监听模式（由服务端连入），
// 否则主动外连服务端。
func (a *Agent) Run(ctx context.Context) error {
	if a.cfg.ListenAddr != "" {
		return a.serve(ctx)
	}
	return a.dialLoop(ctx)
}

func (a *Agent) wsURL() (string, error) {
	raw := strings.TrimSpace(a.cfg.ServerURL)
	if raw == "" {
		return "", errors.New("必须通过 --server 指定服务端地址")
	}
	if !strings.Contains(raw, "://") {
		raw = "wss://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	case "ws", "wss":
	default:
		u.Scheme = "wss"
	}
	u.Path = "/ws/agent"
	q := u.Query()
	q.Set("token", a.cfg.Token)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (a *Agent) dial(ctx context.Context) (*websocket.Conn, error) {
	target, err := a.wsURL()
	if err != nil {
		return nil, err
	}
	d := websocket.Dialer{
		HandshakeTimeout: 20 * time.Second,
		TLSClientConfig:  &tls.Config{InsecureSkipVerify: a.cfg.Insecure}, //nolint:gosec // 由 --insecure 显式开启
	}
	ws, resp, err := d.DialContext(ctx, target, nil)
	if err != nil {
		if resp != nil {
			return nil, fmt.Errorf("%w (HTTP %d)", err, resp.StatusCode)
		}
		return nil, err
	}
	return ws, nil
}

func (a *Agent) dialLoop(ctx context.Context) error {
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ws, err := a.dial(ctx)
		if err != nil {
			a.log.Printf("连接服务端失败: %v，%s 后重试", err, backoff)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(backoff):
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = time.Second
		a.log.Printf("已连接服务端 %s", a.cfg.ServerURL)
		err = a.session(ctx, ws)
		_ = ws.Close()
		if err != nil && ctx.Err() == nil {
			a.log.Printf("会话结束: %v，1 秒后重连", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// serve 在被动监听模式下等待服务端连入。
func (a *Agent) serve(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/ws/agent", func(w http.ResponseWriter, r *http.Request) {
		if a.cfg.Token != "" && r.URL.Query().Get("token") != a.cfg.Token {
			http.Error(w, "token 无效", http.StatusUnauthorized)
			return
		}
		up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }, ReadBufferSize: 32 << 10, WriteBufferSize: 32 << 10}
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		a.log.Printf("服务端连入: %s", r.RemoteAddr)
		_ = a.session(ctx, ws)
		_ = ws.Close()
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	// 被动模式下同时允许主动外连，便于服务端双向可达时优先使用主动连接。
	go func() {
		if err := a.dialLoop(ctx); err != nil && ctx.Err() == nil {
			a.log.Printf("主动连接模式退出: %v", err)
		}
	}()
	srv := &http.Server{Addr: a.cfg.ListenAddr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shCtx)
	}()
	a.log.Printf("被动监听模式: %s", a.cfg.ListenAddr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

type outMsg struct {
	mt   int
	data []byte
}

type session struct {
	a        *Agent
	ws       *websocket.Conn
	out      chan outMsg
	mu       sync.Mutex
	ptys     map[string]*shell
	tunnels  map[string]net.Conn
	pending  map[string][][]byte
	pendingN int
	closed   chan struct{}
	once     sync.Once
}

func (a *Agent) session(ctx context.Context, ws *websocket.Conn) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s := &session{
		a:       a,
		ws:      ws,
		out:     make(chan outMsg, 512),
		ptys:    make(map[string]*shell),
		tunnels: make(map[string]net.Conn),
		pending: make(map[string][][]byte),
		closed:  make(chan struct{}),
	}
	go s.writePump()
	defer s.cleanup()

	s.send(protocol.TypeHello, "", protocol.Hello{
		HostInfo:  collectHost(a.cfg.Version, a.platform()),
		AgentName: a.cfg.Name,
	})
	go s.loop(ctx)

	ws.SetReadLimit(16 << 20)
	setupHeartbeat(ws, heartbeatPongTTL)
	for {
		mt, data, err := ws.ReadMessage()
		if err != nil {
			return nil
		}
		_ = ws.SetReadDeadline(time.Now().Add(heartbeatPongTTL))
		switch mt {
		case websocket.BinaryMessage:
			if sid, payload, derr := protocol.DecodeBinary(data); derr == nil {
				s.writeStream(sid, payload)
			}
		case websocket.TextMessage:
			var m protocol.Message
			if jerr := json.Unmarshal(data, &m); jerr == nil {
				s.handle(ctx, m)
			}
		}
	}
}

func (s *session) writePump() {
	for {
		select {
		case <-s.closed:
			return
		case m := <-s.out:
			_ = s.ws.SetWriteDeadline(time.Now().Add(30 * time.Second))
			if err := s.ws.WriteMessage(m.mt, m.data); err != nil {
				s.close()
				return
			}
		}
	}
}

func (s *session) close() {
	s.once.Do(func() { close(s.closed) })
}

func (s *session) cleanup() {
	s.close()
	s.mu.Lock()
	for id, sh := range s.ptys {
		_ = sh.Close()
		delete(s.ptys, id)
	}
	for id, c := range s.tunnels {
		_ = c.Close()
		delete(s.tunnels, id)
	}
	s.mu.Unlock()
}

func (s *session) send(t protocol.Type, id string, v any) {
	m, err := protocol.NewID(t, id, v)
	if err != nil {
		return
	}
	s.sendMsg(m)
}

func (s *session) sendMsg(m *protocol.Message) {
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	select {
	case s.out <- outMsg{mt: websocket.TextMessage, data: b}:
	case <-s.closed:
	}
}

func (s *session) sendErr(id, format string, a ...any) {
	s.sendMsg(&protocol.Message{Type: protocol.TypeError, ID: id, Error: fmt.Sprintf(format, a...)})
}

func (s *session) sendBinary(b []byte) {
	select {
	case s.out <- outMsg{mt: websocket.BinaryMessage, data: b}:
	case <-s.closed:
	}
}

// setupHeartbeat 绑定读超时与 ping / pong 处理：服务端每 30s 下发控制帧 ping，
// 收到 ping 或 pong 都续期读超时。只依赖 PongHandler 会漏掉 ping（gorilla 内部处理
// 控制帧，不会返回给 ReadMessage），空闲 120s 后连接会被本端读超时掐断。
func setupHeartbeat(ws *websocket.Conn, ttl time.Duration) {
	_ = ws.SetReadDeadline(time.Now().Add(ttl))
	ws.SetPongHandler(func(string) error {
		return ws.SetReadDeadline(time.Now().Add(ttl))
	})
	ws.SetPingHandler(func(appData string) error {
		_ = ws.SetReadDeadline(time.Now().Add(ttl))
		return ws.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(10*time.Second))
	})
}

func (s *session) loop(ctx context.Context) {
	hb := time.NewTicker(s.a.cfg.Interval)
	inv := time.NewTicker(inventoryPeriod)
	upd := time.NewTicker(s.a.updatePeriod())
	defer hb.Stop()
	defer inv.Stop()
	defer upd.Stop()
	s.sendInventory(ctx, "")
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.closed:
			return
		case <-hb.C:
			s.send(protocol.TypeHeartbeat, "", collectHeartbeat(s.a.platform()))
		case <-inv.C:
			s.sendInventory(ctx, "")
		case <-upd.C:
			s.a.maybeUpgrade()
		}
	}
}

func (s *session) handle(ctx context.Context, m protocol.Message) {
	switch m.Type {
	case protocol.TypeWelcome:
		var w struct {
			ServerVersion string `json:"server_version"`
		}
		_ = m.Decode(&w)
		if w.ServerVersion != "" {
			s.a.log.Printf("服务端已接受注册（服务端 %s / agent %s）", w.ServerVersion, s.a.cfg.Version)
			s.a.checkServerVersion(w.ServerVersion)
		} else {
			s.a.log.Printf("服务端已接受注册")
		}
	case protocol.TypePing:
		s.send(protocol.TypePong, m.ID, nil)
	case protocol.TypeInventoryReq:
		go s.sendInventory(ctx, m.ID)
	case protocol.TypeExecReq:
		var req protocol.ExecReq
		if err := m.Decode(&req); err != nil {
			s.sendErr(m.ID, "参数错误: %v", err)
			return
		}
		go s.runExec(ctx, m.ID, req)
	case protocol.TypeVMAction:
		var req protocol.VMAction
		if err := m.Decode(&req); err != nil {
			s.sendErr(m.ID, "参数错误: %v", err)
			return
		}
		go s.runVMAction(ctx, m.ID, req)
	case protocol.TypeVMHardware:
		var req protocol.VMHardware
		if err := m.Decode(&req); err != nil {
			s.sendErr(m.ID, "参数错误: %v", err)
			return
		}
		go s.runVMHardware(ctx, m.ID, req)
	case protocol.TypeStorageCreate:
		var req protocol.StorageCreateReq
		if err := m.Decode(&req); err != nil {
			s.sendErr(m.ID, "参数错误: %v", err)
			return
		}
		go s.runStorageCreate(ctx, m.ID, req)
	case protocol.TypeVMCreate:
		var req protocol.VMCreateReq
		if err := m.Decode(&req); err != nil {
			s.sendErr(m.ID, "参数错误: %v", err)
			return
		}
		go s.runVMCreate(ctx, m.ID, req)
	case protocol.TypeVMDelete:
		var req protocol.VMDeleteReq
		if err := m.Decode(&req); err != nil {
			s.sendErr(m.ID, "参数错误: %v", err)
			return
		}
		go s.runVMDelete(ctx, m.ID, req)
	case protocol.TypeVMQGA:
		var req protocol.QGAReq
		if err := m.Decode(&req); err != nil {
			s.sendErr(m.ID, "参数错误: %v", err)
			return
		}
		go s.runVMQGA(ctx, m.ID, req)
	case protocol.TypeHostPrepare:
		var req protocol.HostPrepareReq
		if err := m.Decode(&req); err != nil {
			s.sendErr(m.ID, "参数错误: %v", err)
			return
		}
		go s.runHostPrepare(ctx, m.ID, req)
	case protocol.TypePTYOpen:
		var req protocol.PTYOpen
		_ = m.Decode(&req)
		go s.openPTY(m.ID, req)
	case protocol.TypePTYResize:
		var req protocol.PTYResize
		if err := m.Decode(&req); err == nil {
			s.resizePTY(m.ID, req)
		}
	case protocol.TypePTYClose:
		s.closePTY(m.ID)
	case protocol.TypeTunnelOpen:
		var req protocol.TunnelOpen
		if err := m.Decode(&req); err != nil {
			s.sendErr(m.ID, "参数错误: %v", err)
			return
		}
		go s.openTunnel(m.ID, req)
	case protocol.TypeTunnelClose:
		s.closeTunnel(m.ID)
	}
}

func (s *session) sendInventory(ctx context.Context, id string) {
	inv := collectInventory(ctx, s.a.platform(), s.a.cfg.Version)
	s.send(protocol.TypeInventory, id, inv)
}

func (s *session) runExec(parent context.Context, id string, req protocol.ExecReq) {
	start := time.Now()
	timeout := req.TimeoutSec
	if timeout <= 0 {
		timeout = 60
	}
	if timeout > 1800 {
		timeout = 1800
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(timeout)*time.Second)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := shellCommand(ctx, req.Command)
	cmd.Stdout = &limitedWriter{w: &stdout, left: maxOutputBytes}
	cmd.Stderr = &limitedWriter{w: &stderr, left: maxOutputBytes}

	exitCode := 0
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			exitCode = ee.ExitCode()
		} else {
			exitCode = -1
			if stderr.Len() == 0 {
				fmt.Fprintf(&stderr, "%v", err)
			}
		}
	}
	s.send(protocol.TypeExecResp, id, protocol.ExecResp{
		ExitCode:   exitCode,
		Stdout:     stdout.String(),
		Stderr:     stderr.String(),
		DurationMS: time.Since(start).Milliseconds(),
	})
}

func (s *session) runVMAction(ctx context.Context, id string, req protocol.VMAction) {
	action := strings.ToLower(strings.TrimSpace(req.Action))
	allowed := map[string]bool{
		"start": true, "shutdown": true, "reboot": true, "destroy": true,
		"reset": true, "suspend": true, "resume": true,
	}
	if !allowed[action] {
		s.sendErr(id, "不支持的操作: %s", req.Action)
		return
	}
	// PVE 节点：用 qm 工具栈操作，需要 vmid（ExtID）
	if s.a.platform() == platformPVE {
		vmid, err := resolvePVEVMID(ctx, req.ID, req.Name)
		if err != nil {
			s.sendErr(id, "%v", err)
			return
		}
		code, msg := runPVEAction(ctx, vmid, action)
		s.send(protocol.TypeVMActionResp, id, protocol.VMActionResp{
			ExitCode: code,
			Output:   truncate(msg, maxOutputBytes),
			State:    pveVMState(ctx, vmid),
		})
		s.sendInventory(ctx, "")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		s.sendErr(id, "虚机名不能为空")
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "virsh", "-c", "qemu:///system", action, req.Name).CombinedOutput()
	code := 0
	msg := strings.TrimSpace(string(out))
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			code = -1
			msg = err.Error()
		}
	}
	s.send(protocol.TypeVMActionResp, id, protocol.VMActionResp{
		ExitCode: code,
		Output:   truncate(msg, maxOutputBytes),
		State:    vmState(ctx, req.Name),
	})
	// 状态变化后立即刷新清单。
	s.sendInventory(ctx, "")
}

// runVMHardware 修改虚机硬件（vCPU / 内存 / 磁盘路径），关机后重新开机生效。
func (s *session) runVMHardware(ctx context.Context, id string, req protocol.VMHardware) {
	var resp protocol.VMHardwareResp
	if s.a.platform() == platformPVE {
		vmid, err := resolvePVEVMID(ctx, req.ID, req.Name)
		if err != nil {
			s.sendErr(id, "%v", err)
			return
		}
		resp = pveSetHardware(ctx, vmid, req)
	} else {
		resp = setVMHardware(ctx, req)
	}
	s.send(protocol.TypeVMHardwareResp, id, resp)
	s.sendInventory(ctx, "")
}

// runVMCreate 在节点上创建一台虚拟机。
func (s *session) runVMCreate(ctx context.Context, id string, req protocol.VMCreateReq) {
	if s.a.platform() == platformPVE {
		s.send(protocol.TypeVMCreateResp, id, protocol.VMCreateResp{
			ExitCode: 1,
			Output:   "PVE 节点请在 PVE 中创建虚机（vmworks 会自动纳管），暂不支持在控制台直接创建",
		})
		return
	}
	resp := createVM(ctx, req)
	s.send(protocol.TypeVMCreateResp, id, resp)
	s.sendInventory(ctx, "")
}

// runVMDelete 删除虚拟机（可选连同磁盘一起删除）。
func (s *session) runVMDelete(ctx context.Context, id string, req protocol.VMDeleteReq) {
	if s.a.platform() == platformPVE {
		vmid, err := resolvePVEVMID(ctx, req.ID, req.Name)
		if err != nil {
			s.sendErr(id, "%v", err)
			return
		}
		resp := pveDeleteVM(ctx, vmid, req.RemoveDisks)
		s.send(protocol.TypeVMDeleteResp, id, resp)
		s.sendInventory(ctx, "")
		return
	}
	resp := deleteVM(ctx, req)
	s.send(protocol.TypeVMDeleteResp, id, resp)
	s.sendInventory(ctx, "")
}

// runVMQGA 检查 / 安装 qemu-guest-agent，或在 guest 内开启 RDP。
func (s *session) runVMQGA(ctx context.Context, id string, req protocol.QGAReq) {
	action := strings.ToLower(strings.TrimSpace(req.Action))
	// PVE 节点：通过 qm agent 与 qm set 操作
	if s.a.platform() == platformPVE {
		resp := pveQGA(ctx, req)
		s.send(protocol.TypeVMQGAResp, id, resp)
		s.sendInventory(ctx, "")
		return
	}
	var resp protocol.QGAResp
	switch action {
	case "install":
		resp = qgaInstall(ctx, req)
	case "enable-rdp", "rdp":
		resp = enableGuestRDP(ctx, strings.TrimSpace(req.Name))
	case "osinfo", "os":
		name := strings.TrimSpace(req.Name)
		resp = qgaStatus(ctx, name)
		if resp.Running {
			resp.OSInfo, resp.OSFamily = qgaOSInfo(ctx, name, 6*time.Second)
			if resp.OSInfo == "" {
				resp.Hint = "guest-get-osinfo 没有返回内容，guest 内的 qemu-guest-agent 可能版本过旧"
			}
		}
	default:
		resp = qgaStatus(ctx, strings.TrimSpace(req.Name))
	}
	s.send(protocol.TypeVMQGAResp, id, resp)
	s.sendInventory(ctx, "")
}

// runHostPrepare 检查 / 配置宿主机的 IOMMU、VFIO 直通环境。
func (s *session) runHostPrepare(_ context.Context, id string, req protocol.HostPrepareReq) {
	opts := hostprep.Options{Apply: req.Apply, Reboot: req.Reboot, User: req.User}
	var rep *hostprep.Report
	if opts.Apply {
		rep = hostprep.Apply(opts)
	} else {
		rep = hostprep.Check(opts)
	}
	b, err := json.Marshal(rep)
	if err != nil {
		s.sendErr(id, "序列化环境报告失败: %v", err)
		return
	}
	s.send(protocol.TypeHostPrepareResp, id, protocol.HostPrepareResp{Report: b, Applied: rep.Applied})
}

func (s *session) openPTY(id string, req protocol.PTYOpen) {
	if req.Cols <= 0 {
		req.Cols = 100
	}
	if req.Rows <= 0 {
		req.Rows = 30
	}
	sh, err := startShell(req.Shell, req.Cols, req.Rows)
	if err != nil {
		s.sendErr(id, "打开终端失败: %v", err)
		return
	}
	s.mu.Lock()
	s.ptys[id] = sh
	s.mu.Unlock()
	// 处理 shell 启动前就到达的按键（例如脚本/粘贴立即输入）。
	for _, b := range s.takePending(id) {
		_, _ = sh.Write(b)
	}
	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, rerr := sh.Read(buf)
			if n > 0 {
				s.sendBinary(protocol.EncodeBinary(id, buf[:n]))
			}
			if rerr != nil {
				break
			}
		}
		s.mu.Lock()
		delete(s.ptys, id)
		s.mu.Unlock()
		_ = sh.Close()
		s.sendMsg(&protocol.Message{Type: protocol.TypePTYClose, ID: id, Error: "eof"})
	}()
}

func (s *session) resizePTY(id string, req protocol.PTYResize) {
	s.mu.Lock()
	sh := s.ptys[id]
	s.mu.Unlock()
	if sh != nil && req.Cols > 0 && req.Rows > 0 {
		_ = sh.Resize(req.Cols, req.Rows)
	}
}

func (s *session) closePTY(id string) {
	s.mu.Lock()
	sh := s.ptys[id]
	delete(s.ptys, id)
	s.mu.Unlock()
	if sh != nil {
		_ = sh.Close()
	}
}

func (s *session) openTunnel(id string, req protocol.TunnelOpen) {
	if req.Host == "" || req.Port <= 0 || req.Port > 65535 {
		s.sendErr(id, "目标地址无效: %s:%d", req.Host, req.Port)
		return
	}
	d := net.Dialer{Timeout: 10 * time.Second}
	conn, err := d.Dial("tcp", net.JoinHostPort(req.Host, strconv.Itoa(req.Port)))
	if err != nil {
		s.sendErr(id, "连接 %s:%d 失败: %v", req.Host, req.Port, err)
		return
	}
	s.mu.Lock()
	s.tunnels[id] = conn
	s.mu.Unlock()
	s.send(protocol.TypeTunnelReady, id, nil)
	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, rerr := conn.Read(buf)
			if n > 0 {
				s.sendBinary(protocol.EncodeBinary(id, buf[:n]))
			}
			if rerr != nil {
				break
			}
		}
		s.mu.Lock()
		delete(s.tunnels, id)
		s.mu.Unlock()
		_ = conn.Close()
		s.sendMsg(&protocol.Message{Type: protocol.TypeTunnelClose, ID: id})
	}()
}

func (s *session) closeTunnel(id string) {
	s.mu.Lock()
	c := s.tunnels[id]
	delete(s.tunnels, id)
	s.mu.Unlock()
	if c != nil {
		_ = c.Close()
	}
}

// writeStream 把流数据写入对应的 pty / 隧道。
// 若目标尚未建立（例如 shell 还在启动），先缓存少量数据，建立后补写。
func (s *session) writeStream(id string, payload []byte) {
	s.mu.Lock()
	if sh := s.ptys[id]; sh != nil {
		s.mu.Unlock()
		_, _ = sh.Write(payload)
		return
	}
	if tc := s.tunnels[id]; tc != nil {
		s.mu.Unlock()
		_, _ = tc.Write(payload)
		return
	}
	if s.pendingN < 256*1024 {
		buf := make([]byte, len(payload))
		copy(buf, payload)
		s.pending[id] = append(s.pending[id], buf)
		s.pendingN += len(buf)
	}
	s.mu.Unlock()
}

func (s *session) takePending(id string) [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.pending[id]
	delete(s.pending, id)
	for _, b := range out {
		s.pendingN -= len(b)
	}
	return out
}

// shellCommand 依据当前平台构造执行命令。
func shellCommand(ctx context.Context, command string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.CommandContext(ctx, "cmd.exe", "/C", command)
	}
	sh := "/bin/sh"
	if _, err := os.Stat("/bin/bash"); err == nil {
		sh = "/bin/bash"
	}
	return exec.CommandContext(ctx, sh, "-c", command)
}

type limitedWriter struct {
	w    *bytes.Buffer
	left int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.left <= 0 {
		return len(p), nil
	}
	if len(p) > l.left {
		p = p[:l.left]
	}
	n, err := l.w.Write(p)
	l.left -= n
	return n, err
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "\n...(输出已截断)"
}
