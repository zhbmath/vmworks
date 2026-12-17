package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/zhbmath/vmworks/internal/agent"
	"github.com/zhbmath/vmworks/internal/auth"
	"github.com/zhbmath/vmworks/internal/protocol"
	"github.com/zhbmath/vmworks/internal/server"
	"github.com/zhbmath/vmworks/internal/store"
)

type testEnv struct {
	ts     *httptest.Server
	srv    *server.Server
	st     *store.Store
	client *http.Client
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "vmworks.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	hash, err := auth.HashPassword("secret-pass")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser("admin", hash, "admin"); err != nil {
		t.Fatal(err)
	}
	srv := server.New(server.Config{Version: "test", DataDir: t.TempDir()}, st, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(srv.Handler())
	jar, _ := cookiejar.New(nil)
	t.Cleanup(func() {
		srv.Close()
		ts.Close()
		_ = st.Close()
	})
	return &testEnv{ts: ts, srv: srv, st: st, client: &http.Client{Jar: jar, Timeout: 10 * time.Second}}
}

func (e *testEnv) do(t *testing.T, method, path string, body any, out any) int {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, e.ts.URL+path, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.client.Do(req)
	if err != nil {
		t.Fatalf("请求 %s %s 失败: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("解析 %s %s 响应失败: %v，原文: %s", method, path, err, data)
		}
	}
	return resp.StatusCode
}

func (e *testEnv) login(t *testing.T) {
	t.Helper()
	code := e.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": "secret-pass"}, nil)
	if code != http.StatusOK {
		t.Fatalf("登录失败，状态码 %d", code)
	}
}

func waitFor(t *testing.T, d time.Duration, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(40 * time.Millisecond)
	}
	return false
}

func TestHealthAndAuthGuard(t *testing.T) {
	e := newEnv(t)
	if code := e.do(t, "GET", "/healthz", nil, nil); code != http.StatusOK {
		t.Fatalf("healthz 状态码 %d", code)
	}
	if code := e.do(t, "GET", "/api/nodes", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("未登录访问应返回 401，实际 %d", code)
	}
	if code := e.do(t, "POST", "/api/login", map[string]string{"username": "admin", "password": "bad"}, nil); code != http.StatusUnauthorized {
		t.Fatalf("错误口令应返回 401，实际 %d", code)
	}
	e.login(t)
	if code := e.do(t, "GET", "/api/me", nil, nil); code != http.StatusOK {
		t.Fatalf("登录后 /api/me 状态码 %d", code)
	}
}

func TestNodeLifecycleWithFakeAgent(t *testing.T) {
	e := newEnv(t)
	e.login(t)

	var created struct {
		Node           store.Node `json:"node"`
		Token          string     `json:"token"`
		InstallCommand string     `json:"install_command"`
	}
	if code := e.do(t, "POST", "/api/nodes", map[string]string{"name": "fake-node"}, &created); code != http.StatusOK {
		t.Fatalf("创建节点失败，状态码 %d", code)
	}
	if created.Token == "" {
		t.Fatal("创建节点应返回接入令牌")
	}
	if !strings.Contains(created.InstallCommand, created.Token) || !strings.Contains(created.InstallCommand, "/install.sh") {
		t.Fatalf("安装命令不正确: %s", created.InstallCommand)
	}

	// 伪造一个 agent 连上来。
	wsURL := "ws" + strings.TrimPrefix(e.ts.URL, "http") + "/ws/agent?token=" + created.Token
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("agent 连接失败: %v", err)
	}
	defer ws.Close()

	hello, _ := protocol.NewID(protocol.TypeHello, "", protocol.Hello{
		HostInfo: protocol.HostInfo{
			Hostname: "fake-host", OS: "linux", Arch: "amd64", CPUCores: 8,
			MemTotalMB: 16384, DiskTotalGB: 500, DiskFreeGB: 200, Libvirt: true, AgentVersion: "test",
		},
	})
	if err := ws.WriteJSON(hello); err != nil {
		t.Fatalf("发送 hello 失败: %v", err)
	}

	// 单写者：所有响应都在这个 goroutine 内写回。
	go func() {
		for {
			_, data, rerr := ws.ReadMessage()
			if rerr != nil {
				return
			}
			var m protocol.Message
			if json.Unmarshal(data, &m) != nil {
				continue
			}
			switch m.Type {
			case protocol.TypeInventoryReq:
				inv, _ := protocol.NewID(protocol.TypeInventory, "", protocol.Inventory{
					Hypervisor: "libvirt",
					VMs: []protocol.VM{{
						Name: "vm-1", UUID: "uuid-1", State: "running",
						VCPUs: 4, MemoryMB: 4096, IP: "10.0.0.9", VNCPort: 5900,
					}},
				})
				_ = ws.WriteJSON(inv)
			case protocol.TypeExecReq:
				var req protocol.ExecReq
				_ = m.Decode(&req)
				resp, _ := protocol.NewID(protocol.TypeExecResp, m.ID, protocol.ExecResp{
					ExitCode: 0, Stdout: "ran: " + req.Command,
				})
				_ = ws.WriteJSON(resp)
			case protocol.TypeHeartbeat, protocol.TypePing:
				// 忽略
			}
		}
	}()

	// 节点应上线
	online := waitFor(t, 5*time.Second, func() bool {
		var nodes struct {
			Nodes []struct {
				ID       string `json:"id"`
				Online   bool   `json:"online"`
				Hostname string `json:"hostname"`
			} `json:"nodes"`
		}
		if e.do(t, "GET", "/api/nodes", nil, &nodes) != http.StatusOK {
			return false
		}
		for _, n := range nodes.Nodes {
			if n.ID == created.Node.ID {
				return n.Online && n.Hostname == "fake-host"
			}
		}
		return false
	})
	if !online {
		t.Fatal("节点未在预期时间内上线")
	}

	// 清单同步
	var vms struct {
		VMs []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			State  string `json:"state"`
			IP     string `json:"ip"`
			NodeID string `json:"node_id"`
		} `json:"vms"`
	}
	synced := waitFor(t, 5*time.Second, func() bool {
		if e.do(t, "GET", "/api/vms", nil, &vms) != http.StatusOK {
			return false
		}
		return len(vms.VMs) == 1 && vms.VMs[0].Name == "vm-1"
	})
	if !synced {
		t.Fatalf("虚机清单未同步: %+v", vms.VMs)
	}
	if vms.VMs[0].IP != "10.0.0.9" || vms.VMs[0].State != "running" {
		t.Fatalf("虚机字段不正确: %+v", vms.VMs[0])
	}

	// 连接方式
	var conn struct {
		Protocols []struct {
			Name    string `json:"name"`
			Port    int    `json:"port"`
			Enabled bool   `json:"enabled"`
		} `json:"protocols"`
	}
	if code := e.do(t, "GET", "/api/vms/"+vms.VMs[0].ID+"/connection", nil, &conn); code != http.StatusOK {
		t.Fatalf("读取连接方式失败: %d", code)
	}
	if len(conn.Protocols) < 5 {
		t.Fatalf("应返回 ssh/rdp/vnc/spice/rustdesk 五种协议: %+v", conn.Protocols)
	}
	for _, p := range conn.Protocols {
		if p.Name == "ssh" && p.Port != 22 {
			t.Fatalf("SSH 默认端口应为 22: %+v", p)
		}
		if p.Name == "vnc" && p.Port != 5900 {
			t.Fatalf("VNC 端口应取自采集结果: %+v", p)
		}
	}

	// 命令执行（请求/响应关联）
	var execResp protocol.ExecResp
	if code := e.do(t, "POST", "/api/nodes/"+created.Node.ID+"/exec",
		map[string]any{"command": "uptime", "timeout_sec": 10}, &execResp); code != http.StatusOK {
		t.Fatalf("执行命令失败: %d", code)
	}
	if execResp.Stdout != "ran: uptime" {
		t.Fatalf("命令回显不正确: %+v", execResp)
	}

	// 重复 hello / 断线后节点应变为离线
	ws.Close()
	offline := waitFor(t, 5*time.Second, func() bool {
		var nodes struct {
			Nodes []struct {
				ID     string `json:"id"`
				Online bool   `json:"online"`
			} `json:"nodes"`
		}
		if e.do(t, "GET", "/api/nodes", nil, &nodes) != http.StatusOK {
			return false
		}
		for _, n := range nodes.Nodes {
			if n.ID == created.Node.ID {
				return !n.Online
			}
		}
		return false
	})
	if !offline {
		t.Fatal("agent 断开后节点应显示离线")
	}
}

// 导出接口应把 SQLite 里的虚机连接信息（含密码）整体打包成 JSON 备份。
func TestExportVMConnections(t *testing.T) {
	e := newEnv(t)
	e.login(t)

	var created struct {
		Node store.Node `json:"node"`
	}
	if code := e.do(t, "POST", "/api/nodes", map[string]string{"name": "backup-node"}, &created); code != http.StatusOK {
		t.Fatalf("创建节点失败: %d", code)
	}
	if err := e.st.UpsertVMs(created.Node.ID, []protocol.VM{{
		Name: "u2204-backup", UUID: "uuid-backup", State: "running", IP: "10.0.0.20",
	}}); err != nil {
		t.Fatalf("写入虚机失败: %v", err)
	}
	vms, err := e.st.ListVMs(created.Node.ID)
	if err != nil || len(vms) != 1 {
		t.Fatalf("读取虚机失败: %v (%d 台)", err, len(vms))
	}
	str := func(s string) *string { return &s }
	if _, err := e.st.UpdateVMConn(vms[0].ID, store.VMConnPatch{
		SSHHost: str("10.0.0.21"), SSHUser: str("ubuntu"), SSHPass: str("ssh-pass"),
		RDPHost: str("10.0.0.22"), RDPUser: str("Administrator"), RDPPass: str("rdp-pass"),
		VNCHost: str("10.0.0.23"), VNCPass: str("vnc-pass"),
	}); err != nil {
		t.Fatalf("写入连接参数失败: %v", err)
	}

	var doc struct {
		Product string `json:"product"`
		Count   int    `json:"count"`
		Nodes   []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"nodes"`
		VMs []struct {
			Name     string `json:"name"`
			NodeName string `json:"node_name"`
			SSHHost  string `json:"ssh_host"`
			SSHPass  string `json:"ssh_password"`
			RDPPass  string `json:"rdp_password"`
			VNCHost  string `json:"vnc_host"`
			VNCPass  string `json:"vnc_password"`
		} `json:"vms"`
	}
	if code := e.do(t, "GET", "/api/export/vm-connections", nil, &doc); code != http.StatusOK {
		t.Fatalf("导出失败，状态码 %d", code)
	}
	if doc.Product != "vmworks" || doc.Count != 1 || len(doc.VMs) != 1 {
		t.Fatalf("导出内容不正确: %+v", doc)
	}
	if len(doc.Nodes) != 1 || doc.Nodes[0].Name != "backup-node" {
		t.Fatalf("导出文件应包含节点信息: %+v", doc.Nodes)
	}
	v := doc.VMs[0]
	if v.Name != "u2204-backup" || v.NodeName != "backup-node" {
		t.Fatalf("虚机基本信息不正确: %+v", v)
	}
	if v.SSHHost != "10.0.0.21" || v.SSHPass != "ssh-pass" || v.RDPPass != "rdp-pass" ||
		v.VNCHost != "10.0.0.23" || v.VNCPass != "vnc-pass" {
		t.Fatalf("连接参数未完整导出: %+v", v)
	}

	// 未登录不应拿到备份文件
	e2 := newEnv(t)
	if code := e2.do(t, "GET", "/api/export/vm-connections", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("未登录导出应返回 401，实际 %d", code)
	}
}

func TestMCPDisabledByDefault(t *testing.T) {
	e := newEnv(t)
	e.login(t)
	code := e.do(t, "POST", "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, nil)
	if code != http.StatusNotFound {
		t.Fatalf("未启用 MCP 时应返回 404，实际 %d", code)
	}
}

func TestLoginPageServed(t *testing.T) {
	e := newEnv(t)
	resp, err := e.client.Get(e.ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("首页状态码 %d", resp.StatusCode)
	}
	if !bytes.Contains(body, []byte("vmworks")) {
		t.Fatal("首页应包含前端资源引用")
	}
}

func (e *testEnv) cookieHeader(t *testing.T) string {
	t.Helper()
	u, err := url.Parse(e.ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range e.client.Jar.Cookies(u) {
		if c.Name == auth.CookieName {
			return c.Name + "=" + c.Value
		}
	}
	t.Fatal("会话 Cookie 缺失")
	return ""
}

// TestNodeTerminalPTY 启动真实 agent，验证浏览器终端链路（pty / 命令回显）。
func TestNodeTerminalPTY(t *testing.T) {
	e := newEnv(t)
	e.login(t)

	var created struct {
		Node  store.Node `json:"node"`
		Token string     `json:"token"`
	}
	if code := e.do(t, "POST", "/api/nodes", map[string]string{"name": "pty-node"}, &created); code != http.StatusOK {
		t.Fatalf("创建节点失败: %d", code)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ag := agent.New(agent.Config{
		ServerURL: e.ts.URL,
		Token:     created.Token,
		Name:      "pty-node",
		Interval:  time.Second,
		Version:   "test",
	})
	go func() { _ = ag.Run(ctx) }()

	online := waitFor(t, 6*time.Second, func() bool {
		var nodes struct {
			Nodes []struct {
				ID     string `json:"id"`
				Online bool   `json:"online"`
			} `json:"nodes"`
		}
		if e.do(t, "GET", "/api/nodes", nil, &nodes) != http.StatusOK {
			return false
		}
		for _, n := range nodes.Nodes {
			if n.ID == created.Node.ID {
				return n.Online
			}
		}
		return false
	})
	if !online {
		t.Fatal("agent 未在预期时间内上线")
	}

	wsURL := "ws" + strings.TrimPrefix(e.ts.URL, "http") + "/api/nodes/" + created.Node.ID + "/terminal?cols=80&rows=24"
	hdr := http.Header{}
	hdr.Set("Cookie", e.cookieHeader(t))
	ws, resp, err := websocket.DefaultDialer.Dial(wsURL, hdr)
	if err != nil {
		if resp != nil {
			t.Fatalf("打开终端失败: %v (HTTP %d)", err, resp.StatusCode)
		}
		t.Fatalf("打开终端失败: %v", err)
	}
	defer ws.Close()

	marker := "VMWORKS_PTY_OK"
	_ = ws.WriteMessage(websocket.BinaryMessage, []byte("echo "+marker+"\r"))

	deadline := time.Now().Add(8 * time.Second)
	acc := strings.Builder{}
	for time.Now().Before(deadline) {
		_ = ws.SetReadDeadline(time.Now().Add(2 * time.Second))
		mt, data, rerr := ws.ReadMessage()
		if rerr != nil {
			break
		}
		if mt == websocket.BinaryMessage {
			acc.Write(data)
			if strings.Contains(acc.String(), marker) {
				return
			}
		}
	}
	t.Fatalf("终端未返回预期输出，收到: %q", acc.String())
}
