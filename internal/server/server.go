// Package server 实现 vmworks 服务端：Web 控制台、REST API、agent 接入与协议穿透。
package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/zhbmath/vmworks/internal/assets"
	"github.com/zhbmath/vmworks/internal/auth"
	"github.com/zhbmath/vmworks/internal/hub"
	"github.com/zhbmath/vmworks/internal/protocol"
	"github.com/zhbmath/vmworks/internal/selfupdate"
	"github.com/zhbmath/vmworks/internal/store"
)

// Config 是服务端运行配置。
type Config struct {
	Addr       string
	DataDir    string
	Version    string
	PublicURL  string
	AgentDir   string
	MCPEnabled bool
	MCPToken   string
	SessionTTL time.Duration
	Debug      bool
	Updater    *selfupdate.Manager // 自动升级管理器，nil 表示未启用
}

// Server 是 vmworks 服务端。
type Server struct {
	cfg      Config
	st       *store.Store
	h        *hub.Hub
	log      *log.Logger
	started  time.Time
	mux      *http.ServeMux
	upgrader websocket.Upgrader
}

type ctxKey string

const userKey ctxKey = "vmworks_user"

// New 创建服务端并注册路由。
func New(cfg Config, st *store.Store, lg *log.Logger) *Server {
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 7 * 24 * time.Hour
	}
	if lg == nil {
		lg = log.Default()
	}
	s := &Server{
		cfg:     cfg,
		st:      st,
		h:       hub.New(),
		log:     lg,
		started: time.Now(),
		mux:     http.NewServeMux(),
		upgrader: websocket.Upgrader{
			ReadBufferSize:  32 << 10,
			WriteBufferSize: 32 << 10,
			CheckOrigin:     sameOrigin,
		},
	}
	s.h.SetCallbacks(s.nodeUp, s.nodeDown)
	s.routes()
	return s
}

// Hub 返回连接管理中心（测试用）。
func (s *Server) Hub() *hub.Hub { return s.h }

// SetUpdater 注入自动升级管理器（在开始监听前调用）。
func (s *Server) SetUpdater(u *selfupdate.Manager) { s.cfg.Updater = u }

func (s *Server) routes() {
	// 静态资源与控制台
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /install.sh", s.handleAgentInstallScript)
	s.mux.HandleFunc("GET /dl/{name}", s.handleAgentDownload)
	s.mux.HandleFunc("GET /api/agents", s.requireAuth(s.handleAgentList))
	s.mux.HandleFunc("GET /", s.handleStatic)

	// agent 接入
	s.mux.HandleFunc("GET /ws/agent", s.handleAgentWS)

	// 认证
	s.mux.HandleFunc("POST /api/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/logout", s.handleLogout)
	s.mux.HandleFunc("GET /api/me", s.requireAuth(s.handleMe))
	s.mux.HandleFunc("POST /api/password", s.requireAuth(s.handleChangePassword))

	// 总览与事件
	s.mux.HandleFunc("GET /api/overview", s.requireAuth(s.handleOverview))
	s.mux.HandleFunc("GET /api/events", s.requireAuth(s.handleEvents))

	// 服务端自动升级（仅管理员）
	s.mux.HandleFunc("GET /api/update", s.requireAuth(s.handleUpdateStatus))
	s.mux.HandleFunc("POST /api/update/check", s.requireAdmin(s.handleUpdateCheck))
	s.mux.HandleFunc("PATCH /api/update", s.requireAdmin(s.handleUpdateSettings))

	// 用户管理（仅管理员）
	s.mux.HandleFunc("GET /api/users", s.requireAdmin(s.handleListUsers))
	s.mux.HandleFunc("POST /api/users", s.requireAdmin(s.handleCreateUser))
	s.mux.HandleFunc("PATCH /api/users/{id}", s.requireAdmin(s.handleUpdateUser))
	s.mux.HandleFunc("DELETE /api/users/{id}", s.requireAdmin(s.handleDeleteUser))

	// 节点
	s.mux.HandleFunc("GET /api/nodes", s.requireAuth(s.handleListNode))
	s.mux.HandleFunc("POST /api/nodes", s.requireAdmin(s.handleCreateNode))
	s.mux.HandleFunc("GET /api/nodes/{id}", s.requireAuth(s.handleGetNode))
	s.mux.HandleFunc("PATCH /api/nodes/{id}", s.requireAdmin(s.handleUpdateNode))
	s.mux.HandleFunc("DELETE /api/nodes/{id}", s.requireAdmin(s.handleDeleteNode))
	s.mux.HandleFunc("POST /api/nodes/{id}/connect", s.requireAdmin(s.handleConnectNode))
	s.mux.HandleFunc("POST /api/nodes/{id}/exec", s.requireWrite(s.handleNodeExec))
	s.mux.HandleFunc("POST /api/nodes/{id}/inventory", s.requireWrite(s.handleNodeInventory))
	s.mux.HandleFunc("POST /api/nodes/{id}/storage", s.requireWrite(s.handleNodeStorage))
	s.mux.HandleFunc("POST /api/nodes/{id}/prepare", s.requireAdmin(s.handleNodePrepare))
	s.mux.HandleFunc("GET /api/nodes/{id}/terminal", s.requireWrite(s.handleNodeTerminal))
	s.mux.HandleFunc("POST /api/nodes/{id}/vms", s.requireWrite(s.handleCreateVM))

	// 数据中心 · 网络与存储
	s.mux.HandleFunc("GET /api/networks", s.requireAuth(s.handleNetworks))
	s.mux.HandleFunc("GET /api/storage", s.requireAuth(s.handleStorage))

	// 备份：导出虚机连接信息
	s.mux.HandleFunc("GET /api/export/vm-connections", s.requireAuth(s.handleExportVMConnections))

	// 虚拟机
	s.mux.HandleFunc("GET /api/vms", s.requireAuth(s.handleListVM))
	s.mux.HandleFunc("GET /api/vms/{id}", s.requireAuth(s.handleGetVM))
	s.mux.HandleFunc("PATCH /api/vms/{id}", s.requireWrite(s.handleUpdateVM))
	s.mux.HandleFunc("DELETE /api/vms/{id}", s.requireWrite(s.handleDeleteVM))
	s.mux.HandleFunc("POST /api/vms/{id}/action", s.requireWrite(s.handleVMAction))
	s.mux.HandleFunc("POST /api/vms/{id}/hardware", s.requireWrite(s.handleVMHardware))
	s.mux.HandleFunc("POST /api/vms/{id}/qga", s.requireWrite(s.handleVMQGA))
	s.mux.HandleFunc("GET /api/vms/{id}/connection", s.requireAuth(s.handleVMConnection))
	s.mux.HandleFunc("GET /api/vms/{id}/remote.rdp", s.requireAuth(s.handleVMRDPFile))
	s.mux.HandleFunc("GET /api/vms/{id}/remote.vnc", s.requireAuth(s.handleVMVNCFile))
	s.mux.HandleFunc("GET /api/vms/{id}/terminal", s.requireAuth(s.handleVMTerminal))
	s.mux.HandleFunc("GET /api/vms/{id}/tunnel", s.requireAuth(s.handleVMTunnel))

	// 只读 MCP（默认关闭）
	s.mux.HandleFunc("POST /mcp", s.handleMCP)
}

// Handler 返回带中间件的 HTTP 处理器。
func (s *Server) Handler() http.Handler {
	return s.recoverer(s.logger(s.securityHeaders(s.mux)))
}

// Close 关闭全部 agent 连接。
func (s *Server) Close() { s.h.CloseAll() }

// StartMaintenance 启动后台维护任务。
func (s *Server) StartMaintenance(ctx context.Context) {
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n, err := s.st.MarkOffline(time.Now().Add(-90 * time.Second).Unix()); err == nil && n > 0 {
				s.log.Printf("已将 %d 个无心跳节点标记为离线", n)
			}
			_ = s.st.PurgeExpiredSessions()
		}
	}
}

/* ---------------- 中间件 ---------------- */

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Hijack 让 WebSocket 升级等需要接管连接的场景仍可正常工作。
func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, errors.New("底层 ResponseWriter 不支持 Hijack")
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *Server) logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.cfg.Debug && (strings.HasPrefix(r.URL.Path, "/static/") || r.URL.Path == "/") {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		s.log.Printf("%s %s %d %s", r.Method, r.URL.Path, sw.status, time.Since(start).Truncate(time.Millisecond))
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.log.Printf("panic: %v (%s %s)", rec, r.Method, r.URL.Path)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

/* ---------------- 辅助函数 ---------------- */

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeOK(w http.ResponseWriter, v any) { writeJSON(w, http.StatusOK, v) }

func writeErr(w http.ResponseWriter, status int, format string, a ...any) {
	writeJSON(w, status, map[string]string{"error": fmt.Sprintf(format, a...)})
}

func readJSON(r *http.Request, v any) error {
	defer func() { _, _ = io.Copy(io.Discard, r.Body) }()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	return dec.Decode(v)
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := s.st.SessionUser(auth.SessionID(r))
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "未登录或会话已过期")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userKey, u)))
	}
}

func (s *Server) currentUser(r *http.Request) *store.User {
	u, _ := r.Context().Value(userKey).(*store.User)
	return u
}

// wsAuth 在升级前校验会话，失败时直接返回 HTTP 错误。
func (s *Server) wsAuth(w http.ResponseWriter, r *http.Request) *store.User {
	u, err := s.st.SessionUser(auth.SessionID(r))
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "未登录或会话已过期")
		return nil
	}
	return u
}

// baseURL 推断本服务的对外访问地址。
func (s *Server) baseURL(r *http.Request) string {
	if s.cfg.PublicURL != "" {
		return strings.TrimRight(s.cfg.PublicURL, "/")
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if p := r.Header.Get("X-Forwarded-Proto"); p != "" {
		scheme = p
	}
	host := r.Host
	if h := r.Header.Get("X-Forwarded-Host"); h != "" {
		host = h
	}
	return scheme + "://" + host
}

var mimeTypes = map[string]string{
	".html":  "text/html; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".json":  "application/json; charset=utf-8",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".ico":   "image/x-icon",
	".woff2": "font/woff2",
	".txt":   "text/plain; charset=utf-8",
}

/* ---------------- 静态资源 ---------------- */

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if p == "" || p == "." || strings.HasSuffix(p, "/") {
		p = "index.html"
	}
	root := assets.Web()
	data, err := fs.ReadFile(root, p)
	if err != nil {
		data, err = fs.ReadFile(root, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		p = "index.html"
	}
	ct := mimeTypes[strings.ToLower(path.Ext(p))]
	if ct == "" {
		ct = "application/octet-stream"
	}
	// 前端资源不带版本号，升级后必须立即生效，因此统一 no-cache（只做 ETag/Last-Modified 协商）
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Type", ct)
	_, _ = w.Write(data)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeOK(w, map[string]any{
		"status":       "ok",
		"version":      s.cfg.Version,
		"nodes_online": s.h.Count(),
		"uptime_sec":   int64(time.Since(s.started).Seconds()),
	})
}

func (s *Server) handleOverview(w http.ResponseWriter, _ *http.Request) {
	stats, err := s.st.Stats()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取统计信息失败: %v", err)
		return
	}
	events, _ := s.st.ListEvents(20)
	writeOK(w, map[string]any{
		"stats":       stats,
		"version":     s.cfg.Version,
		"uptime_sec":  int64(time.Since(s.started).Seconds()),
		"events":      events,
		"agents":      assets.AgentList(),
		"mcp_enabled": s.cfg.MCPEnabled,
		"count":       s.h.Count(),
	})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	events, err := s.st.ListEvents(limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取事件失败: %v", err)
		return
	}
	// 只返回当前用户授权节点上的事件
	u := s.currentUser(r)
	visible := make([]*store.Event, 0, len(events))
	for _, e := range events {
		if e.NodeID == "" || userNodeAllowed(u, e.NodeID) {
			visible = append(visible, e)
		}
	}
	writeOK(w, map[string]any{"events": visible})
}

func (s *Server) handleAgentList(w http.ResponseWriter, _ *http.Request) {
	writeOK(w, map[string]any{"agents": assets.AgentList()})
}

/* ---------------- agent 接入 ---------------- */

func (s *Server) handleAgentWS(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	node, err := s.st.NodeByToken(token)
	if err != nil {
		s.log.Printf("agent 鉴权失败，来源 %s", r.RemoteAddr)
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	}
	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	s.log.Printf("agent 已连接: 节点 %s (%s) 来源 %s", node.Name, node.ID, r.RemoteAddr)
	_ = s.st.UpdateNodeAddress(node.ID, r.RemoteAddr)
	s.h.Attach(node.ID, r.RemoteAddr, ws, s.agentControl)
}

func (s *Server) agentControl(c *hub.Conn, f hub.Frame) {
	switch f.Type {
	case protocol.TypeHello:
		var h protocol.Hello
		if err := f.Decode(&h); err != nil {
			return
		}
		c.SetVersion(h.AgentVersion, h.Hostname)
		_ = s.st.UpdateNodeHost(c.NodeID, h.HostInfo, h.Platform)
		_ = c.Send(protocol.TypeWelcome, "", map[string]any{
			"server_version": s.cfg.Version,
			"interval_sec":   15,
		})
		_ = c.Send(protocol.TypeInventoryReq, "", nil)
	case protocol.TypeHeartbeat:
		var hb protocol.Heartbeat
		if err := f.Decode(&hb); err != nil {
			return
		}
		_ = s.st.TouchNode(c.NodeID, time.Now().Unix(), hb.DiskFreeGB)
	case protocol.TypeInventory:
		var inv protocol.Inventory
		if err := f.Decode(&inv); err != nil {
			return
		}
		// 空上报（例如测试桩）不应把已有的主机信息覆盖成空值
		if inv.Host.Hostname != "" {
			_ = s.st.UpdateNodeHost(c.NodeID, inv.Host, inv.Hypervisor)
		}
		if err := s.st.UpsertVMs(c.NodeID, inv.VMs); err != nil {
			s.log.Printf("保存节点 %s 的虚机清单失败: %v", c.NodeID, err)
		}
		if err := s.st.SetNodeAssets(c.NodeID, inv.Bridges, inv.Pools, inv.Ifaces, inv.PCIDevices, inv.USBDevices); err != nil {
			s.log.Printf("保存节点 %s 的网络 / 存储清单失败: %v", c.NodeID, err)
		}
		if inv.Error != "" {
			s.st.AddEvent("warn", "inventory", c.NodeID, "", "清单采集异常: "+inv.Error)
		}
	case protocol.TypeError:
		s.log.Printf("节点 %s 报错: %s", c.NodeID, f.Error)
	}
}

func (s *Server) nodeUp(nodeID string) {
	_ = s.st.UpdateNodeStatus(nodeID, "online", time.Now().Unix())
	s.st.AddEvent("info", "node.online", nodeID, "", "节点已连接")
}

func (s *Server) nodeDown(nodeID string) {
	_ = s.st.UpdateNodeStatus(nodeID, "offline", time.Now().Unix())
	s.st.AddEvent("warn", "node.offline", nodeID, "", "节点连接断开")
}

/* ---------------- agent 分发 ---------------- */

func agentFilename(goos, goarch string) string {
	return "vmworks-agent-" + goos + "-" + goarch
}

func (s *Server) handleAgentDownload(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	name = strings.TrimSuffix(name, ".exe")
	base := strings.TrimPrefix(name, "vmworks-agent-")
	idx := strings.LastIndex(base, "-")
	if idx <= 0 {
		http.NotFound(w, r)
		return
	}
	goos, goarch := base[:idx], base[idx+1:]

	// 开发模式优先读取 --agent-dir
	if s.cfg.AgentDir != "" {
		for _, cand := range []string{
			filepath.Join(s.cfg.AgentDir, agentFilename(goos, goarch)),
			filepath.Join(s.cfg.AgentDir, agentFilename(goos, goarch)+".gz"),
		} {
			if st, err := os.Stat(cand); err == nil && !st.IsDir() {
				f, err := os.Open(cand)
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				defer f.Close()
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Content-Disposition", `attachment; filename="`+agentFilename(goos, goarch)+`"`)
				if strings.HasSuffix(cand, ".gz") {
					gz, err := gzipReader(f)
					if err != nil {
						http.Error(w, err.Error(), http.StatusInternalServerError)
						return
					}
					defer gz.Close()
					_, _ = io.Copy(w, gz)
					return
				}
				http.ServeContent(w, r, name, st.ModTime(), f)
				return
			}
		}
	}

	data, size, ok := assets.AgentBinary(goos, goarch)
	if !ok {
		writeErr(w, http.StatusNotFound,
			"未内置 %s/%s 的节点程序；请在有网络的环境用 releases 中的对应版本安装，或用 make build 重新打包", goos, goarch)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+agentFilename(goos, goarch)+`"`)
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	_, _ = w.Write(data)
}

func (s *Server) handleAgentInstallScript(w http.ResponseWriter, r *http.Request) {
	base := s.baseURL(r)
	token := r.URL.Query().Get("token")
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	script := strings.NewReplacer("{{SERVER_URL}}", base, "{{TOKEN}}", token).Replace(agentInstallScript)
	_, _ = io.WriteString(w, script)
}
