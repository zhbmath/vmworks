package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"

	"github.com/zhbmath/vmworks/internal/hub"
	"github.com/zhbmath/vmworks/internal/protocol"
)

// wsWriter 串行化对浏览器 WebSocket 的写入。
type wsWriter struct {
	ws *websocket.Conn
	mu sync.Mutex
}

func (w *wsWriter) Text(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.ws.SetWriteDeadline(time.Now().Add(20 * time.Second))
	return w.ws.WriteMessage(websocket.TextMessage, b)
}

func (w *wsWriter) Binary(b []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.ws.SetWriteDeadline(time.Now().Add(20 * time.Second))
	return w.ws.WriteMessage(websocket.BinaryMessage, b)
}

func (w *wsWriter) Error(msg string) {
	_ = w.Text(map[string]string{"type": "error", "message": msg})
}

func (w *wsWriter) Exit(reason string) {
	_ = w.Text(map[string]string{"type": "exit", "message": reason})
}

func intQuery(r *http.Request, key string, def int) int {
	if v := r.URL.Query().Get(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

type wsControl struct {
	Type    string `json:"type"`
	Cols    int    `json:"cols"`
	Rows    int    `json:"rows"`
	Message string `json:"message"`
}

// handleNodeTerminal 通过 agent 在节点上打开一个 shell（无需节点开放入站端口）。
func (s *Server) handleNodeTerminal(w http.ResponseWriter, r *http.Request) {
	if s.wsAuth(w, r) == nil {
		return
	}
	nodeID := r.PathValue("id")
	node, err := s.st.GetNode(nodeID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "节点不存在")
		return
	}
	agentConn, ok := s.h.Get(nodeID)
	if !ok {
		writeErr(w, http.StatusConflict, "节点离线，无法打开终端")
		return
	}
	cols, rows := intQuery(r, "cols", 100), intQuery(r, "rows", 30)
	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	out := &wsWriter{ws: ws}

	stream := agentConn.OpenStream()
	defer agentConn.CloseStream(stream)
	if err := agentConn.Send(protocol.TypePTYOpen, stream.ID, protocol.PTYOpen{
		Shell: r.URL.Query().Get("shell"),
		Cols:  cols,
		Rows:  rows,
	}); err != nil {
		out.Error("下发终端请求失败: " + err.Error())
		return
	}
	_ = out.Text(map[string]any{"type": "ready", "node": node.Name})

	in := make(chan []byte, 64)
	go func() {
		defer close(in)
		for {
			mt, data, rerr := ws.ReadMessage()
			if rerr != nil {
				return
			}
			if mt == websocket.BinaryMessage {
				select {
				case in <- data:
				case <-time.After(5 * time.Second):
				}
				continue
			}
			var ctl wsControl
			if json.Unmarshal(data, &ctl) != nil {
				continue
			}
			switch ctl.Type {
			case "resize":
				if ctl.Cols > 0 && ctl.Rows > 0 {
					_ = agentConn.Send(protocol.TypePTYResize, stream.ID, protocol.PTYResize{Cols: ctl.Cols, Rows: ctl.Rows})
				}
			case "close":
				return
			}
		}
	}()

	for {
		select {
		case data, ok := <-in:
			if !ok {
				_ = agentConn.Send(protocol.TypePTYClose, stream.ID, nil)
				return
			}
			if err := agentConn.SendBinary(protocol.EncodeBinary(stream.ID, data)); err != nil {
				return
			}
		case f, ok := <-stream.Ch:
			if !ok {
				return
			}
			switch {
			case f.Bin != nil:
				if err := out.Binary(f.Bin); err != nil {
					return
				}
			case f.Type == protocol.TypePTYClose:
				out.Exit("会话已结束")
				return
			case f.Type == protocol.TypeError:
				out.Error(f.Error)
				return
			}
		}
	}
}

type sshInit struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	PrivateKey string `json:"private_key"`
	Cols       int    `json:"cols"`
	Rows       int    `json:"rows"`
}

// sshDial 通过 agent 的 TCP 隧道 + SSH 客户端连接虚拟机。
func sshDial(ctx context.Context, c *hub.Conn, host string, port int, user, password, privateKey string) (*ssh.Client, error) {
	user = strings.TrimSpace(user)
	if user == "" {
		return nil, errors.New("请填写 SSH 用户名")
	}
	if password == "" && strings.TrimSpace(privateKey) == "" {
		return nil, errors.New("请填写密码或私钥")
	}
	rawConn, err := c.Dial(ctx, host, port)
	if err != nil {
		return nil, err
	}
	auths := make([]ssh.AuthMethod, 0, 2)
	if password != "" {
		auths = append(auths, ssh.Password(password))
	}
	if strings.TrimSpace(privateKey) != "" {
		signer, perr := ssh.ParsePrivateKey([]byte(privateKey))
		if perr != nil {
			_ = rawConn.Close()
			return nil, fmt.Errorf("解析私钥失败: %w", perr)
		}
		auths = append(auths, ssh.PublicKeys(signer))
	}
	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            auths,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // 内网批管理场景，暂不做主机指纹校验
		Timeout:         20 * time.Second,
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	cc, chans, reqs, err := ssh.NewClientConn(rawConn, addr, cfg)
	if err != nil {
		_ = rawConn.Close()
		return nil, fmt.Errorf("SSH 认证失败: %w", err)
	}
	return ssh.NewClient(cc, chans, reqs), nil
}

// handleVMTerminal 在浏览器中提供虚拟机的 SSH 终端（经节点代理穿透，无需直连虚机）。
func (s *Server) handleVMTerminal(w http.ResponseWriter, r *http.Request) {
	if s.wsAuth(w, r) == nil {
		return
	}
	vm, node, err := s.loadVMScoped(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	agentConn, ok := s.h.Get(node.ID)
	if !ok {
		writeErr(w, http.StatusConflict, "节点离线，无法连接虚拟机")
		return
	}
	if strings.TrimSpace(vm.IP) == "" && strings.TrimSpace(vm.SSHHost) == "" {
		writeErr(w, http.StatusBadRequest, "尚未获取到虚机 IP，请在连接设置中填写")
		return
	}
	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	out := &wsWriter{ws: ws}

	// 等待浏览器提交认证信息（可留空，留空时使用「连接设置」里保存的账号密码）
	_ = ws.SetReadDeadline(time.Now().Add(45 * time.Second))
	init := sshInit{Cols: 100, Rows: 30}
	got := false
	for !got {
		mt, data, rerr := ws.ReadMessage()
		if rerr != nil {
			return
		}
		if mt != websocket.TextMessage {
			continue
		}
		var ctl wsControl
		_ = json.Unmarshal(data, &ctl)
		if ctl.Type != "init" {
			continue
		}
		if uerr := json.Unmarshal(data, &init); uerr != nil {
			out.Error("初始化参数错误: " + uerr.Error())
			return
		}
		if init.Cols <= 0 {
			init.Cols = 100
		}
		if init.Rows <= 0 {
			init.Rows = 30
		}
		got = true
	}
	_ = ws.SetReadDeadline(time.Time{})

	// 未提交的字段回落到「连接设置」中保存的 SSH 参数
	user := strings.TrimSpace(init.Username)
	if user == "" {
		user = strings.TrimSpace(vm.SSHUser)
	}
	password := init.Password
	if password == "" {
		password = vm.SSHPass
	}
	host := strings.TrimSpace(vm.SSHHost)
	if host == "" {
		host = vm.IP
	}
	if strings.TrimSpace(vm.IP) == "" && host == "" {
		out.Error("尚未获取到虚机 IP，请在「设置 → 连接设置」里填写地址")
		return
	}
	if user == "" || (password == "" && strings.TrimSpace(init.PrivateKey) == "") {
		out.Error("缺少 SSH 账号或密码，请在「设置 → 连接设置」里填写并保存（或在此处临时输入）")
		return
	}

	port := portOr(vm.SSHPort, 22)
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	client, err := sshDial(ctx, agentConn, host, port, user, password, init.PrivateKey)
	if err != nil {
		out.Error(fmt.Sprintf("连接 %s:%d 失败: %v", host, port, err))
		return
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		out.Error("创建 SSH 会话失败: " + err.Error())
		return
	}
	defer sess.Close()

	modes := ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 14400, ssh.TTY_OP_OSPEED: 14400}
	if err := sess.RequestPty("xterm-256color", init.Rows, init.Cols, modes); err != nil {
		out.Error("申请伪终端失败: " + err.Error())
		return
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		out.Error(err.Error())
		return
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		out.Error(err.Error())
		return
	}
	stderr, err := sess.StderrPipe()
	if err != nil {
		out.Error(err.Error())
		return
	}
	if err := sess.Shell(); err != nil {
		out.Error("启动 shell 失败: " + err.Error())
		return
	}
	_ = out.Text(map[string]any{"type": "ready", "vm": vm.Name, "host": vm.IP, "port": port})

	done := make(chan struct{})
	var once sync.Once
	finish := func() { once.Do(func() { close(done) }) }
	pipe := func(rd io.Reader) {
		buf := make([]byte, 32*1024)
		for {
			n, rerr := rd.Read(buf)
			if n > 0 {
				if werr := out.Binary(buf[:n]); werr != nil {
					finish()
					return
				}
			}
			if rerr != nil {
				finish()
				return
			}
		}
	}
	go pipe(stdout)
	go pipe(stderr)

	go func() {
		for {
			mt, data, rerr := ws.ReadMessage()
			if rerr != nil {
				finish()
				return
			}
			if mt == websocket.BinaryMessage {
				if _, werr := stdin.Write(data); werr != nil {
					finish()
					return
				}
				continue
			}
			var ctl wsControl
			if json.Unmarshal(data, &ctl) != nil {
				continue
			}
			switch ctl.Type {
			case "resize":
				if ctl.Cols > 0 && ctl.Rows > 0 {
					_ = sess.WindowChange(ctl.Rows, ctl.Cols)
				}
			case "close":
				finish()
				return
			}
		}
	}()

	waitCh := make(chan error, 1)
	go func() { waitCh <- sess.Wait() }()

	select {
	case <-done:
		out.Exit("会话已结束")
	case werr := <-waitCh:
		if werr != nil {
			out.Exit("会话结束: " + werr.Error())
		} else {
			out.Exit("会话已结束")
		}
	}
}

// handleVMTunnel 把浏览器 WebSocket 与虚机 TCP 端口互转（VNC / RDP / SPICE 等原始协议穿透）。
func (s *Server) handleVMTunnel(w http.ResponseWriter, r *http.Request) {
	if s.wsAuth(w, r) == nil {
		return
	}
	vm, node, err := s.loadVMScoped(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	proto := r.URL.Query().Get("proto")
	host, port, err := tunnelTarget(vm, proto, r.URL.Query())
	if err != nil {
		writeErr(w, http.StatusBadRequest, "%v", err)
		return
	}
	agentConn, ok := s.h.Get(node.ID)
	if !ok {
		writeErr(w, http.StatusConflict, "节点离线，无法建立隧道")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	tcpConn, err := agentConn.Dial(ctx, host, port)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "建立隧道失败: %v", err)
		return
	}
	defer tcpConn.Close()

	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()
	out := &wsWriter{ws: ws}
	_ = out.Text(map[string]any{"type": "connected", "host": host, "port": port, "proto": proto})

	done := make(chan struct{})
	var once sync.Once
	finish := func() { once.Do(func() { close(done) }) }

	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, rerr := tcpConn.Read(buf)
			if n > 0 {
				if werr := out.Binary(buf[:n]); werr != nil {
					finish()
					return
				}
			}
			if rerr != nil {
				finish()
				return
			}
		}
	}()
	go func() {
		for {
			mt, data, rerr := ws.ReadMessage()
			if rerr != nil {
				finish()
				return
			}
			if mt != websocket.BinaryMessage {
				continue
			}
			if _, werr := tcpConn.Write(data); werr != nil {
				finish()
				return
			}
		}
	}()

	<-done
}
