// Package protocol 定义 server 与 agent 之间的线协议。
//
// 控制消息使用 JSON 文本帧，流数据（终端 / TCP 隧道）使用二进制帧：
//
//	[1 字节 streamID 长度][streamID][payload]
package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Type 是消息类型。
type Type string

const (
	TypeHello           Type = "hello"
	TypeWelcome         Type = "welcome"
	TypeHeartbeat       Type = "heartbeat"
	TypeInventory       Type = "inventory"
	TypeInventoryReq    Type = "inventory.req"
	TypeExecReq         Type = "exec.req"
	TypeExecResp        Type = "exec.resp"
	TypeVMAction        Type = "vm.action"
	TypeVMActionResp    Type = "vm.action.resp"
	TypeHostPrepare     Type = "host.prepare"
	TypeHostPrepareResp Type = "host.prepare.resp"
	TypePTYOpen         Type = "pty.open"
	TypePTYResize       Type = "pty.resize"
	TypePTYClose        Type = "pty.close"
	TypeTunnelOpen      Type = "tunnel.open"
	TypeTunnelReady     Type = "tunnel.ready"
	TypeTunnelClose     Type = "tunnel.close"
	TypePing            Type = "ping"
	TypePong            Type = "pong"
	TypeError           Type = "error"
)

// Message 是控制消息信封。ID 用于把响应与请求、流关联起来。
type Message struct {
	Type  Type            `json:"type"`
	ID    string          `json:"id,omitempty"`
	Error string          `json:"error,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}

// New 构造一个不带 ID 的消息。
func New(t Type, v any) (*Message, error) {
	return NewID(t, "", v)
}

// NewID 构造一个带 ID 的消息。
func NewID(t Type, id string, v any) (*Message, error) {
	m := &Message{Type: t, ID: id}
	if v != nil {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		m.Data = b
	}
	return m, nil
}

// Must 构造消息，失败时 panic（仅用于静态负载）。
func Must(t Type, id string, v any) *Message {
	m, err := NewID(t, id, v)
	if err != nil {
		panic(err)
	}
	return m
}

// Decode 把 Data 解析到 v。
func (m *Message) Decode(v any) error {
	if len(m.Data) == 0 {
		return nil
	}
	return json.Unmarshal(m.Data, v)
}

// HostInfo 描述节点主机信息。
type HostInfo struct {
	Hostname     string  `json:"hostname"`
	OS           string  `json:"os"`
	Arch         string  `json:"arch"`
	Kernel       string  `json:"kernel"`
	CPUCores     int     `json:"cpu_cores"`
	MemTotalMB   int64   `json:"mem_total_mb"`
	DiskTotalGB  int64   `json:"disk_total_gb"`
	DiskFreeGB   int64   `json:"disk_free_gb"`
	Load1        float64 `json:"load1"`
	UptimeSec    int64   `json:"uptime_sec"`
	Libvirt      bool    `json:"libvirt"`
	KVM          bool    `json:"kvm"`
	AgentVersion string  `json:"agent_version"`
}

// Hello 是 agent 建立连接后发送的第一条业务消息。
type Hello struct {
	HostInfo
	AgentName string `json:"agent_name"`
}

// VM 是节点上的虚拟机快照。
type VM struct {
	Name      string `json:"name"`
	UUID      string `json:"uuid"`
	State     string `json:"state"`
	VCPUs     int    `json:"vcpus"`
	MemoryMB  int64  `json:"memory_mb"`
	IP        string `json:"ip"`
	VNCPort   int    `json:"vnc_port"`
	OS        string `json:"os"`
	Autostart bool   `json:"autostart"`
}

// Inventory 是节点上报的清单。
type Inventory struct {
	TS         int64    `json:"ts"`
	Hypervisor string   `json:"hypervisor"`
	Host       HostInfo `json:"host"`
	VMs        []VM     `json:"vms"`
	Error      string   `json:"error,omitempty"`
}

// Heartbeat 是周期性心跳。
type Heartbeat struct {
	TS         int64   `json:"ts"`
	Load1      float64 `json:"load1"`
	MemUsedMB  int64   `json:"mem_used_mb"`
	MemTotalMB int64   `json:"mem_total_mb"`
	DiskFreeGB int64   `json:"disk_free_gb"`
	VMsRunning int     `json:"vms_running"`
}

// ExecReq 请求在节点上执行一条 shell 命令。
type ExecReq struct {
	Command    string `json:"command"`
	TimeoutSec int    `json:"timeout_sec"`
}

// ExecResp 是命令执行结果。
type ExecResp struct {
	ExitCode   int    `json:"exit_code"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	DurationMS int64  `json:"duration_ms"`
}

// VMAction 请求对虚拟机执行操作（start/shutdown/reboot/destroy/reset/suspend/resume）。
type VMAction struct {
	Name   string `json:"name"`
	Action string `json:"action"`
}

// VMActionResp 是虚拟机操作结果。
type VMActionResp struct {
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output"`
	State    string `json:"state"`
}

// PTYOpen 请求打开一个终端。
type PTYOpen struct {
	Shell string `json:"shell"`
	Cols  int    `json:"cols"`
	Rows  int    `json:"rows"`
}

// PTYResize 调整终端尺寸。
type PTYResize struct {
	Cols int `json:"cols"`
	Rows int `json:"rows"`
}

// TunnelOpen 请求建立到目标地址的 TCP 隧道。
type TunnelOpen struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

// HostPrepareReq 请求节点检查 / 配置虚拟化宿主机环境（IOMMU、VFIO、软件包等）。
type HostPrepareReq struct {
	Apply  bool   `json:"apply"`
	Reboot bool   `json:"reboot"`
	User   string `json:"user,omitempty"`
}

// HostPrepareResp 返回宿主机环境报告，Report 为 internal/hostprep.Report 的 JSON。
type HostPrepareResp struct {
	Report  json.RawMessage `json:"report"`
	Applied []string        `json:"applied,omitempty"`
}

// ErrShortFrame 表示二进制帧不完整。
var ErrShortFrame = errors.New("protocol: 二进制帧不完整")

// EncodeBinary 把流 ID 与载荷编码为二进制帧。
func EncodeBinary(streamID string, payload []byte) []byte {
	if len(streamID) > 255 {
		streamID = streamID[:255]
	}
	out := make([]byte, 1+len(streamID)+len(payload))
	out[0] = byte(len(streamID))
	copy(out[1:], streamID)
	copy(out[1+len(streamID):], payload)
	return out
}

// DecodeBinary 解析二进制帧。
func DecodeBinary(b []byte) (string, []byte, error) {
	if len(b) < 1 {
		return "", nil, ErrShortFrame
	}
	n := int(b[0])
	if len(b) < 1+n {
		return "", nil, ErrShortFrame
	}
	return string(b[1 : 1+n]), b[1+n:], nil
}

// Errorf 构造一条错误消息。
func Errorf(id string, format string, a ...any) *Message {
	return &Message{Type: TypeError, ID: id, Error: fmt.Sprintf(format, a...)}
}
