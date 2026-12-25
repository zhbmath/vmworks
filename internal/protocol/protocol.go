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
	TypeHello             Type = "hello"
	TypeWelcome           Type = "welcome"
	TypeHeartbeat         Type = "heartbeat"
	TypeInventory         Type = "inventory"
	TypeInventoryReq      Type = "inventory.req"
	TypeExecReq           Type = "exec.req"
	TypeExecResp          Type = "exec.resp"
	TypeVMAction          Type = "vm.action"
	TypeVMActionResp      Type = "vm.action.resp"
	TypeVMHardware        Type = "vm.hardware"
	TypeVMHardwareResp    Type = "vm.hardware.resp"
	TypeVMCreate          Type = "vm.create"
	TypeVMCreateResp      Type = "vm.create.resp"
	TypeStorageCreate     Type = "node.storage.create"
	TypeStorageCreateResp Type = "node.storage.create.resp"
	TypeVMDelete          Type = "vm.delete"
	TypeVMDeleteResp      Type = "vm.delete.resp"
	TypeVMQGA             Type = "vm.qga"
	TypeVMQGAResp         Type = "vm.qga.resp"
	TypeHostPrepare       Type = "host.prepare"
	TypeHostPrepareResp   Type = "host.prepare.resp"
	TypePTYOpen           Type = "pty.open"
	TypePTYResize         Type = "pty.resize"
	TypePTYClose          Type = "pty.close"
	TypeTunnelOpen        Type = "tunnel.open"
	TypeTunnelReady       Type = "tunnel.ready"
	TypeTunnelClose       Type = "tunnel.close"
	TypePing              Type = "ping"
	TypePong              Type = "pong"
	TypeError             Type = "error"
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
	Hostname    string  `json:"hostname"`
	OS          string  `json:"os"`
	Arch        string  `json:"arch"`
	Kernel      string  `json:"kernel"`
	CPUCores    int     `json:"cpu_cores"`
	MemTotalMB  int64   `json:"mem_total_mb"`
	DiskTotalGB int64   `json:"disk_total_gb"`
	DiskFreeGB  int64   `json:"disk_free_gb"`
	Load1       float64 `json:"load1"`
	UptimeSec   int64   `json:"uptime_sec"`
	Libvirt     bool    `json:"libvirt"`
	KVM         bool    `json:"kvm"`
	// Platform 是节点虚拟化平台类型：pve（Proxmox VE）/ libvirt（原生 virsh）/ none。
	Platform     string `json:"platform,omitempty"`
	AgentVersion string `json:"agent_version"`
}

// Hello 是 agent 建立连接后发送的第一条业务消息。
type Hello struct {
	HostInfo
	AgentName string `json:"agent_name"`
}

// VM 是节点上的虚拟机快照。
type VM struct {
	Name string `json:"name"`
	UUID string `json:"uuid"`
	// ExtID 是平台侧的原生 ID：PVE 为 vmid，libvirt 为空（用 UUID / 名称）。
	ExtID     string `json:"ext_id,omitempty"`
	State     string `json:"state"`
	VCPUs     int    `json:"vcpus"`
	MemoryMB  int64  `json:"memory_mb"`
	IP        string `json:"ip"`
	VNCPort   int    `json:"vnc_port"`
	OS        string `json:"os"`
	Autostart bool   `json:"autostart"`
	// Template 表示该虚机是平台模板（PVE 的 template: 1），只读标记，避免误操作。
	Template   bool     `json:"template,omitempty"`
	Disks      []string `json:"disks,omitempty"`    // 磁盘文件路径（不含光驱）
	Networks   []string `json:"networks,omitempty"` // 挂载的网桥设备名或 libvirt 网络名
	NICs       []NIC    `json:"nics,omitempty"`     // 网卡明细：型号 / MAC / 网桥
	QGA        bool     `json:"qga"`                // 是否已配置 qemu-guest-agent 通道
	QGARunning bool     `json:"qga_running"`        // guest 内 agent 是否真的在运行（guest-ping 通）
	// QGAVersion 是 guest 内 qemu-guest-agent 的版本（来自 guest-info），拿不到时为空。
	QGAVersion string    `json:"qga_version,omitempty"`
	HostDevs   []HostDev `json:"hostdevs,omitempty"` // 直通给虚机的宿主机设备（PCI 显卡等）
}

// HostDev 是直通给虚机的宿主机设备（目前主要是 PCI / VGA 设备）。
type HostDev struct {
	Type     string `json:"type"`                // pci / usb
	Address  string `json:"address,omitempty"`   // PCI 地址，例如 0000:3b:00.0
	VendorID string `json:"vendor_id,omitempty"` // 厂商 ID，例如 10de
	DeviceID string `json:"device_id,omitempty"` // 设备 ID，例如 2684
	Name     string `json:"name,omitempty"`      // 型号，例如 NVIDIA GeForce RTX 4090
	Driver   string `json:"driver,omitempty"`    // 使用的驱动，例如 vfio-pci
}

// PCIDevice 是宿主机上的一块 PCI 设备，供「添加硬件」时挑选直通。
type PCIDevice struct {
	Address   string `json:"address"`              // 0000:3b:00.0
	Class     string `json:"class,omitempty"`      // class code，例如 0300（VGA）/ 0302（3D）
	ClassName string `json:"class_name,omitempty"` // 类别名，例如 VGA compatible controller
	VendorID  string `json:"vendor_id,omitempty"`  // 厂商 ID，例如 10de
	DeviceID  string `json:"device_id,omitempty"`  // 设备 ID，例如 2684
	Name      string `json:"name,omitempty"`       // 设备名
	Driver    string `json:"driver,omitempty"`     // 当前绑定驱动，例如 vfio-pci / nvidia
}

// USBDevice 是宿主机上的一个 USB 设备，供「添加硬件」时挑选直通。
type USBDevice struct {
	VendorID string `json:"vendor_id"` // 046d
	DeviceID string `json:"device_id"` // c52b
	Name     string `json:"name,omitempty"`
	Bus      string `json:"bus,omitempty"`
	Device   string `json:"device,omitempty"`
}

// NIC 是虚机的一块网卡（前端硬件页的网卡条目）。
type NIC struct {
	Model  string `json:"model,omitempty"`  // virtio / e1000 / rtl8139 / vmxnet3
	MAC    string `json:"mac,omitempty"`    // 网卡 MAC，新增时留空由平台生成
	Bridge string `json:"bridge,omitempty"` // 网桥设备名或 libvirt 网络名
	Type   string `json:"type,omitempty"`   // bridge / network（libvirt 接口类型，PVE 不用）
	Target string `json:"target,omitempty"` // 宿主侧接口名（运行中才有，例如 vnet3）
}

// Iface 是宿主机上的一个网络接口（网桥、物理网卡、vlan、vnet 等）。
type Iface struct {
	Name   string   `json:"name"`
	Kind   string   `json:"kind"`  // bridge / physical / vlan / veth / tun / vnet / loopback / other
	State  string   `json:"state"` // UP / DOWN / UNKNOWN
	MAC    string   `json:"mac,omitempty"`
	MTU    int      `json:"mtu,omitempty"`
	Master string   `json:"master,omitempty"` // 所属网桥设备名
	Addrs  []string `json:"addrs,omitempty"`
	VM     string   `json:"vm,omitempty"` // vnetX 对应的虚拟机
}

// Bridge 是宿主机上的网桥（libvirt 网络或纯内核网桥）。
type Bridge struct {
	Name      string   `json:"name"`           // 展示名：libvirt 网络名或网桥名
	Device    string   `json:"device"`         // 网桥设备，例如 br0 / virbr0
	Type      string   `json:"type"`           // network（libvirt 网络）/ bridge（内核网桥）
	Mode      string   `json:"mode,omitempty"` // nat / route / bridge / isolated
	Active    bool     `json:"active"`
	Autostart bool     `json:"autostart"`
	STP       bool     `json:"stp,omitempty"`
	Subnet    string   `json:"subnet,omitempty"` // 例如 192.168.122.1/24
	DHCP      string   `json:"dhcp,omitempty"`   // 例如 192.168.122.2-192.168.122.254
	VMs       []string `json:"vms,omitempty"`    // 挂在该网桥 / 网络上的虚拟机
	Ports     []string `json:"ports,omitempty"`  // 成员接口（物理网卡 / vnetX）
	Addresses []string `json:"addresses,omitempty"`
	Purpose   string   `json:"purpose,omitempty"` // 网络性质：mgmt / storage / compute / business
}

// Volume 是存储池里的卷。
type Volume struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Format     string `json:"format"`
	CapacityGB int64  `json:"capacity_gb"`
	AllocGB    int64  `json:"alloc_gb"`
	SizeBytes  int64  `json:"size_bytes,omitempty"` // 文件实际大小（目录扫描时给出）
}

// Pool 是宿主机上的存储（libvirt 存储池或探测到的本地目录 / LVM / NFS）。
type Pool struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`   // dir / logical / netfs / fs / iscsi / scsi / disk
	Target     string   `json:"target"` // 目录或挂载点
	Source     string   `json:"source,omitempty"`
	State      string   `json:"state"`
	Autostart  bool     `json:"autostart"`
	Managed    bool     `json:"managed"` // true=libvirt 存储池，false=宿主机探测
	CapacityGB int64    `json:"capacity_gb"`
	AllocGB    int64    `json:"alloc_gb"`
	AvailGB    int64    `json:"avail_gb"`
	Note       string   `json:"note,omitempty"` // 备注（标准目录的就绪状态 / 错误原因）
	Volumes    []Volume `json:"volumes,omitempty"`
}

// Inventory 是节点上报的清单。
type Inventory struct {
	TS         int64    `json:"ts"`
	Hypervisor string   `json:"hypervisor"`
	Host       HostInfo `json:"host"`
	VMs        []VM     `json:"vms"`
	Bridges    []Bridge `json:"bridges,omitempty"`
	Pools      []Pool   `json:"pools,omitempty"`
	Ifaces     []Iface  `json:"ifaces,omitempty"`
	// PCIDevices / USBDevices 是宿主机上可用于直通的设备清单。
	PCIDevices []PCIDevice `json:"pci_devices,omitempty"`
	USBDevices []USBDevice `json:"usb_devices,omitempty"`
	Error      string      `json:"error,omitempty"`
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
	ID     string `json:"id,omitempty"` // 平台原生 ID（PVE 为 vmid）
	Action string `json:"action"`
}

// VMActionResp 是虚拟机操作结果。
type VMActionResp struct {
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output"`
	State    string `json:"state"`
}

// DiskAdd 描述要新增的一块磁盘。
type DiskAdd struct {
	Path   string `json:"path,omitempty"`    // 磁盘文件路径；留空由 agent 在存储目录里生成
	SizeGB int64  `json:"size_gb,omitempty"` // 新建磁盘大小（GB）；文件已存在时忽略
}

// VMHardware 请求修改虚机硬件配置（需彻底关机，重新开机后生效）。
type VMHardware struct {
	Name     string   `json:"name"`
	ID       string   `json:"id,omitempty"` // 平台原生 ID（PVE 为 vmid）
	VCPUs    int      `json:"vcpus"`
	MemoryMB int64    `json:"memory_mb"`
	Disks    []string `json:"disks,omitempty"` // 与当前磁盘顺序一致的新路径，空串表示保持原样
	// DisksAdd 新增磁盘；DisksRemove 摘除磁盘（按当前磁盘路径 / PVE 卷标识匹配）。
	DisksAdd    []DiskAdd `json:"disks_add,omitempty"`
	DisksRemove []string  `json:"disks_remove,omitempty"`
	// RemoveDiskFiles 摘除磁盘时同时删除底层磁盘文件。
	RemoveDiskFiles []string `json:"remove_disk_files,omitempty"`
	// HostDevs 是期望的直通设备完整列表；nil（JSON null）表示不修改，空数组表示取消全部直通。
	HostDevs []HostDev `json:"hostdevs"`
	// NICs 是期望的网卡完整列表；nil 表示不修改。
	NICs []NIC `json:"nics,omitempty"`
	// Graphics 是期望的图形接口（显示协议）；nil 表示不修改。
	Graphics *VMGraphics `json:"graphics,omitempty"`
	// Storage 是 PVE 新增磁盘使用的存储（例如 local-lvm），留空沿用现有磁盘的存储。
	Storage string `json:"storage,omitempty"`
}

// VMGraphics 描述虚机的图形接口类型（VNC / SPICE）。
type VMGraphics struct {
	Type string `json:"type"`           // vnc / spice
	Port int    `json:"port,omitempty"` // 显式端口；留空表示自动分配
}

// StorageCreateReq 是新建节点存储池的请求。
// dir/logical 使用 Target；NFS/iSCSI 另带服务器与导出路径/IQN；FC 使用 HBA 的 WWNN/WWPN，
// PVE 的 FC 通过已有 FC 卷组（SourceName）创建 LVM 存储。
type StorageCreateReq struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	Target       string `json:"target"`
	SourceHost   string `json:"source_host,omitempty"`
	SourcePath   string `json:"source_path,omitempty"`
	SourceDevice string `json:"source_device,omitempty"`
	SourceName   string `json:"source_name,omitempty"`
	AdapterWWNN  string `json:"adapter_wwnn,omitempty"`
	AdapterWWPN  string `json:"adapter_wwpn,omitempty"`
}

// StorageCreateResp 是新建存储池的结果。
type StorageCreateResp struct {
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output"`
}

// VMHardwareResp 是硬件修改结果。
type VMHardwareResp struct {
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output"`
}

// VMCreateReq 请求在节点上创建一台虚拟机。
type VMCreateReq struct {
	Name       string `json:"name"`
	VCPUs      int    `json:"vcpus"`
	MemoryMB   int64  `json:"memory_mb"`
	DiskSizeGB int64  `json:"disk_size_gb"`
	DiskPath   string `json:"disk_path,omitempty"` // 留空则由节点在存储池目录里生成
	Pool       string `json:"pool,omitempty"`      // 存储池名（决定默认磁盘目录）
	ISO        string `json:"iso,omitempty"`       // 安装 ISO（可选）
	OSVariant  string `json:"os_variant,omitempty"`
	Network    string `json:"network,omitempty"` // 网桥设备名或 libvirt 网络名
	MAC        string `json:"mac,omitempty"`
	Autostart  bool   `json:"autostart"`
	Start      bool   `json:"start"`
}

// VMCreateResp 是创建虚拟机的结果。
type VMCreateResp struct {
	ExitCode int    `json:"exit_code"`
	Output   string `json:"output"`
	Name     string `json:"name"`
	DiskPath string `json:"disk_path"`
	State    string `json:"state"`
}

// VMDeleteReq 请求删除虚拟机；RemoveDisks=true 时连同磁盘文件一起删除。
type VMDeleteReq struct {
	Name        string `json:"name"`
	ID          string `json:"id,omitempty"` // 平台原生 ID（PVE 为 vmid）
	RemoveDisks bool   `json:"remove_disks"`
	Force       bool   `json:"force"`
}

// VMDeleteResp 是删除虚拟机的结果。
type VMDeleteResp struct {
	ExitCode int      `json:"exit_code"`
	Output   string   `json:"output"`
	Removed  []string `json:"removed,omitempty"` // 已删除的磁盘文件
}

// QGAReq 请求检查或安装 qemu-guest-agent。
type QGAReq struct {
	Action string `json:"action"` // status / install
	Name   string `json:"name"`
	ID     string `json:"id,omitempty"`      // 平台原生 ID（PVE 为 vmid）
	OSType string `json:"os_type,omitempty"` // linux / windows
	Attach bool   `json:"attach,omitempty"`  // install 时是否自动附加 virtio-win ISO
	ISO    string `json:"iso,omitempty"`
}

// QGAResp 是 qemu-guest-agent 检测 / 安装结果。
type QGAResp struct {
	Configured bool   `json:"configured"` // 虚机 XML 中是否存在 qga 通道
	Running    bool   `json:"running"`    // guest-ping 是否成功（即 guest 内已安装并运行）
	ExitCode   int    `json:"exit_code"`
	Output     string `json:"output"`
	Hint       string `json:"hint,omitempty"`
	// 以下字段用于「开启 RDP（GNOME Remote Desktop）」场景
	Desktop    bool   `json:"desktop,omitempty"`     // guest 是否为桌面版
	RDPEnabled bool   `json:"rdp_enabled,omitempty"` // guest 内 GRD RDP 是否已开启
	RDPUser    string `json:"rdp_user,omitempty"`    // GRD 的登录用户名
	RDPPort    int    `json:"rdp_port,omitempty"`    // GRD 监听端口（默认 3389）
	// 以下字段用于「探测 guest 操作系统」场景（guest-get-osinfo）
	OSInfo   string `json:"os_info,omitempty"`   // 例如 Ubuntu 22.04.3 LTS / Windows 11 Pro
	OSFamily string `json:"os_family,omitempty"` // linux / windows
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
