package agent

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// TestHeartbeatPingKeepsSessionAlive 回归「节点每 2 分钟掉线重连一次」：
// 服务端空闲时只发控制帧 ping、不发任何数据帧，客户端必须在收到 ping 时续期读超时，
// 否则会在 ttl 到期时被自己掐断连接。旧实现只注册 PongHandler，本用例会失败。
func TestHeartbeatPingKeepsSessionAlive(t *testing.T) {
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		// 约 2.4s 内每 40ms 发一次 ping，始终不发数据帧
		for i := 0; i < 60; i++ {
			time.Sleep(40 * time.Millisecond)
			if err := c.WriteControl(websocket.PingMessage, nil, time.Now().Add(time.Second)); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	ws, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("建立连接失败: %v", err)
	}
	defer ws.Close()

	const ttl = 300 * time.Millisecond
	setupHeartbeat(ws, ttl)

	done := make(chan error, 1)
	go func() {
		for {
			if _, _, rerr := ws.ReadMessage(); rerr != nil {
				done <- rerr
				return
			}
		}
	}()

	select {
	case err := <-done:
		t.Fatalf("收到 ping 未能续期，连接被断开: %v", err)
	case <-time.After(4 * ttl):
		// 存活时间超过 4 倍 ttl，说明 ping 续期生效
	}
}
