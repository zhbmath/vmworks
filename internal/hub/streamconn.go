package hub

import (
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/zhbmath/vmworks/internal/protocol"
)

// streamConn 把 hub.Stream 适配为 net.Conn，用于 SSH / VNC / RDP 等协议穿透。
type streamConn struct {
	c      *Conn
	s      *Stream
	buf    []byte
	once   sync.Once
	remote net.Addr

	mu      sync.Mutex
	readDL  time.Time
	writeDL time.Time
}

func (sc *streamConn) Read(p []byte) (int, error) {
	if len(sc.buf) > 0 {
		n := copy(p, sc.buf)
		sc.buf = sc.buf[n:]
		return n, nil
	}
	sc.mu.Lock()
	dl := sc.readDL
	sc.mu.Unlock()
	var timeout <-chan time.Time
	if !dl.IsZero() {
		t := time.NewTimer(time.Until(dl))
		defer t.Stop()
		timeout = t.C
	}
	for {
		select {
		case f := <-sc.s.Ch:
			switch {
			case f.Bin != nil:
				n := copy(p, f.Bin)
				if n < len(f.Bin) {
					sc.buf = append(sc.buf, f.Bin[n:]...)
				}
				return n, nil
			case f.Type == protocol.TypeError:
				return 0, errors.New(f.Error)
			case f.Type == protocol.TypeTunnelClose:
				return 0, io.EOF
			}
		case <-sc.s.done:
			return 0, io.EOF
		case <-sc.c.closed:
			return 0, io.EOF
		case <-timeout:
			return 0, errors.New("读超时")
		}
	}
}

func (sc *streamConn) Write(p []byte) (int, error) {
	// 必须拷贝：调用方可能会复用切片。
	b := make([]byte, len(p))
	copy(b, p)
	if err := sc.c.SendBinary(protocol.EncodeBinary(sc.s.ID, b)); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (sc *streamConn) Close() error {
	sc.once.Do(func() {
		_ = sc.c.Send(protocol.TypeTunnelClose, sc.s.ID, nil)
		sc.c.CloseStream(sc.s)
	})
	return nil
}

func (sc *streamConn) LocalAddr() net.Addr  { return &net.TCPAddr{IP: net.IPv4zero, Port: 0} }
func (sc *streamConn) RemoteAddr() net.Addr { return sc.remote }

func (sc *streamConn) SetDeadline(t time.Time) error {
	if err := sc.SetReadDeadline(t); err != nil {
		return err
	}
	return sc.SetWriteDeadline(t)
}

func (sc *streamConn) SetReadDeadline(t time.Time) error {
	sc.mu.Lock()
	sc.readDL = t
	sc.mu.Unlock()
	return nil
}

func (sc *streamConn) SetWriteDeadline(t time.Time) error {
	sc.mu.Lock()
	sc.writeDL = t
	sc.mu.Unlock()
	return nil
}
