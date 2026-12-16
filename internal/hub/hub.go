// Package hub 维护服务端与所有 agent 之间的长连接。
package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/zhbmath/vmworks/internal/idgen"
	"github.com/zhbmath/vmworks/internal/protocol"
)

// 连接相关错误。
var (
	ErrClosed  = errors.New("连接已关闭")
	ErrOffline = errors.New("节点离线")
	ErrTimeout = errors.New("操作超时")
)

const (
	writeWait      = 30 * time.Second
	pongWait       = 120 * time.Second
	pingPeriod     = 30 * time.Second
	streamBufSize  = 1024
	sendChanBuffer = 512
)

// Frame 是从 agent 收到的一帧。
type Frame struct {
	Type  protocol.Type
	ID    string
	Error string
	Data  json.RawMessage
	Bin   []byte
}

// Decode 把 Data 解析到 v。
func (f Frame) Decode(v any) error {
	if len(f.Data) == 0 {
		return nil
	}
	return json.Unmarshal(f.Data, v)
}

// Stream 是一条逻辑流（终端或 TCP 隧道）。
type Stream struct {
	ID   string
	Ch   chan Frame
	done chan struct{}
	once sync.Once
}

func newStream(id string) *Stream {
	return &Stream{ID: id, Ch: make(chan Frame, streamBufSize), done: make(chan struct{})}
}

func (s *Stream) close() {
	s.once.Do(func() { close(s.done) })
}

type outMsg struct {
	mt   int
	data []byte
}

// Conn 是单个 agent 的连接。
type Conn struct {
	NodeID     string
	RemoteAddr string

	ws      *websocket.Conn
	send    chan outMsg
	mu      sync.Mutex
	streams map[string]*Stream
	closed  chan struct{}
	once    sync.Once
	control func(*Conn, Frame)
	hub     *Hub

	version   string
	hostname  string
	connected time.Time
}

// Hub 管理全部 agent 连接。
type Hub struct {
	mu      sync.RWMutex
	conns   map[string]*Conn
	onUp    func(nodeID string)
	onDown  func(nodeID string)
	started time.Time
}

// New 创建空 Hub。
func New() *Hub {
	return &Hub{conns: make(map[string]*Conn), started: time.Now()}
}

// SetCallbacks 设置上线 / 下线回调。
func (h *Hub) SetCallbacks(up, down func(nodeID string)) {
	h.onUp = up
	h.onDown = down
}

// Attach 把一个已升级的 WebSocket 注册为节点的连接。
func (h *Hub) Attach(nodeID, remoteAddr string, ws *websocket.Conn, control func(*Conn, Frame)) *Conn {
	c := &Conn{
		NodeID:     nodeID,
		RemoteAddr: remoteAddr,
		ws:         ws,
		send:       make(chan outMsg, sendChanBuffer),
		streams:    make(map[string]*Stream),
		closed:     make(chan struct{}),
		control:    control,
		hub:        h,
		connected:  time.Now(),
	}
	h.mu.Lock()
	old := h.conns[nodeID]
	h.conns[nodeID] = c
	h.mu.Unlock()
	if old != nil {
		old.Close()
	}
	if h.onUp != nil {
		h.onUp(nodeID)
	}
	go c.writePump()
	go c.readPump()
	return c
}

func (h *Hub) detach(c *Conn) {
	h.mu.Lock()
	if cur, ok := h.conns[c.NodeID]; ok && cur == c {
		delete(h.conns, c.NodeID)
		down := h.onDown
		h.mu.Unlock()
		if down != nil {
			down(c.NodeID)
		}
		return
	}
	h.mu.Unlock()
}

// Get 返回节点的连接。
func (h *Hub) Get(nodeID string) (*Conn, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	c, ok := h.conns[nodeID]
	return c, ok
}

// Online 返回节点是否在线。
func (h *Hub) Online(nodeID string) bool {
	_, ok := h.Get(nodeID)
	return ok
}

// Count 返回在线节点数量。
func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.conns)
}

// CloseAll 关闭全部连接。
func (h *Hub) CloseAll() {
	h.mu.RLock()
	conns := make([]*Conn, 0, len(h.conns))
	for _, c := range h.conns {
		conns = append(conns, c)
	}
	h.mu.RUnlock()
	for _, c := range conns {
		c.Close()
	}
}

/* ---------------- Conn ---------------- */

// SetVersion 记录 agent 上报的版本与主机名。
func (c *Conn) SetVersion(version, hostname string) {
	c.mu.Lock()
	c.version = version
	c.hostname = hostname
	c.mu.Unlock()
}

// Version 返回 agent 版本。
func (c *Conn) Version() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.version
}

// Hostname 返回 agent 主机名。
func (c *Conn) Hostname() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hostname
}

// Closed 返回连接关闭信号。
func (c *Conn) Closed() <-chan struct{} { return c.closed }

// Close 关闭连接。
func (c *Conn) Close() {
	c.once.Do(func() {
		close(c.closed)
		_ = c.ws.Close()
		c.mu.Lock()
		for _, s := range c.streams {
			s.close()
		}
		c.streams = make(map[string]*Stream)
		c.mu.Unlock()
		c.hub.detach(c)
	})
}

// Send 发送一条 JSON 控制消息。
func (c *Conn) Send(t protocol.Type, id string, v any) error {
	m, err := protocol.NewID(t, id, v)
	if err != nil {
		return err
	}
	return c.SendMsg(m)
}

// SendMsg 发送已有消息。
func (c *Conn) SendMsg(m *protocol.Message) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return c.push(outMsg{mt: websocket.TextMessage, data: b})
}

// SendBinary 发送原始二进制帧（调用方负责 EncodeBinary）。
func (c *Conn) SendBinary(b []byte) error {
	return c.push(outMsg{mt: websocket.BinaryMessage, data: b})
}

func (c *Conn) push(m outMsg) error {
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	select {
	case c.send <- m:
		return nil
	case <-c.closed:
		return ErrClosed
	case <-timer.C:
		return ErrTimeout
	}
}

func (c *Conn) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer ticker.Stop()
	for {
		select {
		case <-c.closed:
			return
		case m := <-c.send:
			_ = c.ws.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.ws.WriteMessage(m.mt, m.data); err != nil {
				c.Close()
				return
			}
		case <-ticker.C:
			if err := c.ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(writeWait)); err != nil {
				c.Close()
				return
			}
		}
	}
}

func (c *Conn) readPump() {
	defer c.Close()
	c.ws.SetReadLimit(16 << 20)
	_ = c.ws.SetReadDeadline(time.Now().Add(pongWait))
	c.ws.SetPongHandler(func(string) error {
		return c.ws.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		mt, data, err := c.ws.ReadMessage()
		if err != nil {
			return
		}
		_ = c.ws.SetReadDeadline(time.Now().Add(pongWait))
		switch mt {
		case websocket.BinaryMessage:
			sid, payload, err := protocol.DecodeBinary(data)
			if err != nil {
				continue
			}
			c.deliver(Frame{ID: sid, Bin: payload})
		case websocket.TextMessage:
			var m protocol.Message
			if err := json.Unmarshal(data, &m); err != nil {
				continue
			}
			f := Frame{Type: m.Type, ID: m.ID, Error: m.Error, Data: m.Data}
			if m.ID != "" && c.hasStream(m.ID) {
				c.deliver(f)
				continue
			}
			if c.control != nil {
				c.control(c, f)
			}
		}
	}
}

func (c *Conn) hasStream(id string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.streams[id]
	return ok
}

func (c *Conn) deliver(f Frame) {
	if f.ID == "" {
		return
	}
	c.mu.Lock()
	s := c.streams[f.ID]
	c.mu.Unlock()
	if s == nil {
		return
	}
	select {
	case s.Ch <- f:
	case <-s.done:
	case <-c.closed:
	}
}

// OpenStream 打开一条逻辑流。
func (c *Conn) OpenStream() *Stream {
	s := newStream(idgen.ShortID(12))
	c.mu.Lock()
	c.streams[s.ID] = s
	c.mu.Unlock()
	return s
}

// CloseStream 关闭逻辑流。
func (c *Conn) CloseStream(s *Stream) {
	if s == nil {
		return
	}
	c.mu.Lock()
	delete(c.streams, s.ID)
	c.mu.Unlock()
	s.close()
}

// Call 发送请求并等待同 ID 的第一条响应。
func (c *Conn) Call(ctx context.Context, t protocol.Type, v any, timeout time.Duration) (Frame, error) {
	s := c.OpenStream()
	defer c.CloseStream(s)
	if err := c.Send(t, s.ID, v); err != nil {
		return Frame{}, err
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case f, ok := <-s.Ch:
			if !ok {
				return Frame{}, ErrClosed
			}
			if f.Type == protocol.TypeError {
				return f, errors.New(f.Error)
			}
			return f, nil
		case <-ctx.Done():
			return Frame{}, ctx.Err()
		case <-c.closed:
			return Frame{}, ErrClosed
		case <-timer.C:
			return Frame{}, ErrTimeout
		}
	}
}

// Dial 通过 agent 建立到目标地址的 TCP 隧道。
func (c *Conn) Dial(ctx context.Context, host string, port int) (net.Conn, error) {
	s := c.OpenStream()
	sc := &streamConn{c: c, s: s, remote: &net.TCPAddr{IP: net.ParseIP("0.0.0.0"), Port: port}}
	if err := c.Send(protocol.TypeTunnelOpen, s.ID, protocol.TunnelOpen{Host: host, Port: port}); err != nil {
		c.CloseStream(s)
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for {
		select {
		case f := <-s.Ch:
			switch {
			case f.Type == protocol.TypeTunnelReady:
				return sc, nil
			case f.Type == protocol.TypeError:
				c.CloseStream(s)
				return nil, fmt.Errorf("节点代理拒绝连接 %s:%d: %s", host, port, f.Error)
			case f.Bin != nil:
				sc.buf = append(sc.buf, f.Bin...)
				return sc, nil
			}
		case <-ctx.Done():
			c.CloseStream(s)
			return nil, ErrTimeout
		case <-c.closed:
			return nil, ErrClosed
		}
	}
}
