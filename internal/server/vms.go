package server

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/zhbmath/vmworks/internal/protocol"
	"github.com/zhbmath/vmworks/internal/store"
)

// vmView 是带节点名的虚拟机视图。
type vmView struct {
	*store.VM
	NodeName   string `json:"node_name"`
	NodeOnline bool   `json:"node_online"`
}

func (s *Server) vmViews(nodeID string, u *store.User) ([]*vmView, error) {
	vms, err := s.st.ListVMs(nodeID)
	if err != nil {
		return nil, err
	}
	nodes, err := s.st.ListNode()
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(nodes))
	for _, n := range nodes {
		names[n.ID] = n.Name
	}
	out := make([]*vmView, 0, len(vms))
	for _, v := range vms {
		if !userNodeAllowed(u, v.NodeID) {
			continue
		}
		out = append(out, &vmView{VM: v, NodeName: names[v.NodeID], NodeOnline: s.h.Online(v.NodeID)})
	}
	return out, nil
}

func (s *Server) handleListVM(w http.ResponseWriter, r *http.Request) {
	views, err := s.vmViews(r.URL.Query().Get("node_id"), s.currentUser(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取虚机失败: %v", err)
		return
	}
	writeOK(w, map[string]any{"vms": views})
}

func (s *Server) handleGetVM(w http.ResponseWriter, r *http.Request) {
	vm, node, err := s.loadVMScoped(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	writeOK(w, map[string]any{
		"vm":          vm,
		"node":        node,
		"node_online": s.h.Online(node.ID),
		"protocols":   buildProtocols(vm, node),
	})
}

func (s *Server) loadVM(id string) (*store.VM, *store.Node, error) {
	vm, err := s.st.GetVM(id)
	if err != nil {
		return nil, nil, err
	}
	node, err := s.st.GetNode(vm.NodeID)
	if err != nil {
		return vm, &store.Node{ID: vm.NodeID, Name: "unknown"}, nil
	}
	return vm, node, nil
}

// loadVMScoped 读取虚机并校验当前用户是否有权访问它所在的节点。
func (s *Server) loadVMScoped(r *http.Request, id string) (*store.VM, *store.Node, error) {
	vm, node, err := s.loadVM(id)
	if err != nil {
		return nil, nil, err
	}
	if !userNodeAllowed(s.currentUser(r), vm.NodeID) {
		return nil, nil, store.ErrNotFound
	}
	return vm, node, nil
}

func (s *Server) handleUpdateVM(w http.ResponseWriter, r *http.Request) {
	vm, node, err := s.loadVMScoped(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	var patch store.VMConnPatch
	if err := readJSON(r, &patch); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	updated, err := s.st.UpdateVMConn(vm.ID, patch)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败: %v", err)
		return
	}
	s.st.AddEvent("info", "vm.update", vm.NodeID, vm.ID, "更新虚机连接参数: "+vm.Name)
	writeOK(w, map[string]any{"vm": updated, "protocols": buildProtocols(updated, node)})
}

type vmActionReq struct {
	Action string `json:"action"`
}

func (s *Server) handleVMAction(w http.ResponseWriter, r *http.Request) {
	vm, node, err := s.loadVMScoped(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	if vm.Template {
		writeErr(w, http.StatusForbidden, "模板虚机不允许开关机等操作，请在 PVE 中先克隆或转换")
		return
	}
	var req vmActionReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	c, ok := s.h.Get(node.ID)
	if !ok {
		writeErr(w, http.StatusConflict, "节点离线，无法操作虚拟机")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
	defer cancel()
	frame, err := c.Call(ctx, protocol.TypeVMAction, protocol.VMAction{Name: vm.Name, ID: vm.ExtID, Action: req.Action}, 140*time.Second)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "操作失败: %v", err)
		return
	}
	var resp protocol.VMActionResp
	if err := frame.Decode(&resp); err != nil {
		writeErr(w, http.StatusBadGateway, "解析响应失败: %v", err)
		return
	}
	level := "info"
	if resp.ExitCode != 0 {
		level = "warn"
	}
	s.st.AddEvent(level, "vm.action", node.ID, vm.ID,
		fmt.Sprintf("%s 对 %s 执行 %s (exit %d)", s.clientName(r), vm.Name, req.Action, resp.ExitCode))
	writeOK(w, resp)
}

type vmHardwareReq struct {
	VCPUs           int                  `json:"vcpus"`
	MemoryMB        int64                `json:"memory_mb"`
	Disks           []string             `json:"disks"`
	DisksAdd        []protocol.DiskAdd   `json:"disks_add"`
	DisksRemove     []string             `json:"disks_remove"`
	RemoveDiskFiles []string             `json:"remove_disk_files"`
	HostDevs        *[]protocol.HostDev  `json:"hostdevs"`
	NICs            *[]protocol.NIC      `json:"nics"`
	Graphics        *protocol.VMGraphics `json:"graphics"`
	Storage         string               `json:"storage"`
}

var macAddrRe = regexp.MustCompile(`^([0-9a-fA-F]{2}:){5}[0-9a-fA-F]{2}$`)

// validateHardwareReq 校验硬件修改请求，尽量在服务端拦住明显错误的参数。
func validateHardwareReq(req *vmHardwareReq, isPVE bool) error {
	if req.VCPUs < 0 {
		return fmt.Errorf("vCPU 不能为负数")
	}
	if req.VCPUs > 256 {
		return fmt.Errorf("vCPU 不能超过 256")
	}
	if req.MemoryMB < 0 {
		return fmt.Errorf("内存不能为负数")
	}
	if req.MemoryMB > 0 && req.MemoryMB < 128 {
		return fmt.Errorf("内存不能小于 128MB")
	}
	if req.MemoryMB > 4*1024*1024 {
		return fmt.Errorf("内存不能超过 4TB")
	}
	for _, p := range req.Disks {
		if p = strings.TrimSpace(p); p != "" && !path.IsAbs(p) {
			return fmt.Errorf("磁盘路径必须是绝对路径: %s", p)
		}
	}
	if len(req.DisksAdd) > 8 {
		return fmt.Errorf("单次最多新增 8 块磁盘")
	}
	for _, a := range req.DisksAdd {
		if p := strings.TrimSpace(a.Path); p != "" && !path.IsAbs(p) {
			return fmt.Errorf("新增磁盘路径必须是绝对路径: %s", p)
		}
		if a.SizeGB < 0 || a.SizeGB > 64*1024 {
			return fmt.Errorf("磁盘大小不合法: %dGB", a.SizeGB)
		}
		if isPVE && a.SizeGB <= 0 {
			return fmt.Errorf("PVE 节点新增磁盘必须填写磁盘大小")
		}
	}
	if req.HostDevs != nil {
		if len(*req.HostDevs) > 16 {
			return fmt.Errorf("单台虚机最多 16 个直通设备")
		}
		for _, h := range *req.HostDevs {
			if strings.TrimSpace(h.Address) == "" && (h.VendorID == "" || h.DeviceID == "") {
				return fmt.Errorf("直通设备需要填写 PCI 地址或 vendor:device")
			}
		}
	}
	if req.NICs != nil {
		if len(*req.NICs) > 8 {
			return fmt.Errorf("单台虚机最多 8 块网卡")
		}
		for _, n := range *req.NICs {
			if strings.TrimSpace(n.Bridge) == "" {
				return fmt.Errorf("网卡需要选择网桥")
			}
			if mac := strings.TrimSpace(n.MAC); mac != "" && !macAddrRe.MatchString(mac) {
				return fmt.Errorf("网卡 MAC 格式错误: %s", mac)
			}
		}
	}
	if g := req.Graphics; g != nil {
		switch strings.ToLower(strings.TrimSpace(g.Type)) {
		case "vnc", "spice":
		default:
			return fmt.Errorf("图形接口只支持 vnc / spice")
		}
		if g.Port < 0 || g.Port > 65535 {
			return fmt.Errorf("图形接口端口不合法: %d", g.Port)
		}
	}
	return nil
}

// hardwareSummary 生成事件日志里的硬件变更摘要。
func hardwareSummary(req *vmHardwareReq) string {
	parts := make([]string, 0, 6)
	if req.VCPUs > 0 {
		parts = append(parts, fmt.Sprintf("vCPU %d", req.VCPUs))
	}
	if req.MemoryMB > 0 {
		parts = append(parts, fmt.Sprintf("内存 %dMB", req.MemoryMB))
	}
	if len(req.DisksAdd) > 0 {
		parts = append(parts, fmt.Sprintf("新增磁盘 %d", len(req.DisksAdd)))
	}
	if len(req.DisksRemove) > 0 {
		parts = append(parts, fmt.Sprintf("摘除磁盘 %d", len(req.DisksRemove)))
	}
	if req.HostDevs != nil {
		parts = append(parts, fmt.Sprintf("直通设备 %d", len(*req.HostDevs)))
	}
	if req.NICs != nil {
		parts = append(parts, fmt.Sprintf("网卡 %d", len(*req.NICs)))
	}
	if req.Graphics != nil {
		parts = append(parts, "图形接口 "+strings.ToLower(req.Graphics.Type))
	}
	if len(parts) == 0 {
		return "硬件配置"
	}
	return strings.Join(parts, " / ")
}

// handleVMHardware 修改虚机硬件配置（vCPU / 内存 / 磁盘 / 网卡 / 直通设备），彻底关机后开机生效。
func (s *Server) handleVMHardware(w http.ResponseWriter, r *http.Request) {
	vm, node, err := s.loadVMScoped(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	if vm.Template {
		writeErr(w, http.StatusForbidden, "模板虚机不允许修改硬件，请在 PVE 中克隆或转换")
		return
	}
	var req vmHardwareReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if req.VCPUs == 0 && req.MemoryMB == 0 && len(req.Disks) == 0 && len(req.DisksAdd) == 0 &&
		len(req.DisksRemove) == 0 && req.HostDevs == nil && req.NICs == nil && req.Graphics == nil {
		writeErr(w, http.StatusBadRequest, "没有需要修改的硬件项")
		return
	}
	if strings.EqualFold(vm.State, "running") {
		writeErr(w, http.StatusConflict, "虚机正在运行，请先彻底关机再修改硬件")
		return
	}
	isPVE := strings.EqualFold(node.Hypervisor, "pve")
	if err := validateHardwareReq(&req, isPVE); err != nil {
		writeErr(w, http.StatusBadRequest, "%v", err)
		return
	}
	c, ok := s.h.Get(node.ID)
	if !ok {
		writeErr(w, http.StatusConflict, "节点离线，无法修改硬件")
		return
	}
	hw := protocol.VMHardware{
		Name: vm.Name, ID: vm.ExtID, VCPUs: req.VCPUs, MemoryMB: req.MemoryMB, Disks: req.Disks,
		DisksAdd: req.DisksAdd, DisksRemove: req.DisksRemove, RemoveDiskFiles: req.RemoveDiskFiles,
		Storage: req.Storage,
	}
	if req.HostDevs != nil {
		hw.HostDevs = *req.HostDevs
	}
	if req.NICs != nil {
		hw.NICs = *req.NICs
	}
	if req.Graphics != nil {
		hw.Graphics = req.Graphics
	}
	ctx, cancel := context.WithTimeout(r.Context(), 150*time.Second)
	defer cancel()
	frame, err := c.Call(ctx, protocol.TypeVMHardware, hw, 140*time.Second)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "修改失败: %v", err)
		return
	}
	var resp protocol.VMHardwareResp
	if err := frame.Decode(&resp); err != nil {
		writeErr(w, http.StatusBadGateway, "解析响应失败: %v", err)
		return
	}
	level := "info"
	if resp.ExitCode != 0 {
		level = "warn"
	}
	s.st.AddEvent(level, "vm.hardware", node.ID, vm.ID,
		fmt.Sprintf("%s 修改 %s 硬件: %s (exit %d)", s.clientName(r), vm.Name, hardwareSummary(&req), resp.ExitCode))
	writeOK(w, resp)
}

/* ---------------- 虚拟机生命周期 ---------------- */

// handleCreateVM 在指定节点上创建一台虚拟机。
func (s *Server) handleCreateVM(w http.ResponseWriter, r *http.Request) {
	nodeID := r.PathValue("id")
	node, err := s.st.GetNode(nodeID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "节点不存在")
		return
	}
	var req protocol.VMCreateReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeErr(w, http.StatusBadRequest, "虚机名不能为空")
		return
	}
	c, ok := s.h.Get(nodeID)
	if !ok {
		writeErr(w, http.StatusConflict, "节点离线，无法创建虚拟机")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 320*time.Second)
	defer cancel()
	frame, err := c.Call(ctx, protocol.TypeVMCreate, req, 310*time.Second)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "创建虚拟机失败: %v", err)
		return
	}
	var resp protocol.VMCreateResp
	if err := frame.Decode(&resp); err != nil {
		writeErr(w, http.StatusBadGateway, "解析响应失败: %v", err)
		return
	}
	level := "info"
	if resp.ExitCode != 0 {
		level = "warn"
	}
	s.st.AddEvent(level, "vm.create", nodeID, "",
		fmt.Sprintf("%s 在节点 %s 创建虚拟机 %s (exit %d)", s.clientName(r), node.Name, req.Name, resp.ExitCode))
	_ = c.Send(protocol.TypeInventoryReq, "", nil)
	writeOK(w, resp)
}

type deleteVMReq struct {
	RemoveDisks bool `json:"remove_disks"`
	Force       bool `json:"force"`
}

// handleDeleteVM 删除虚拟机；remove_disks=true 时连带删除 qcow2 磁盘文件。
func (s *Server) handleDeleteVM(w http.ResponseWriter, r *http.Request) {
	vm, node, err := s.loadVMScoped(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	if vm.Template {
		writeErr(w, http.StatusForbidden, "模板虚机不允许删除，请在 PVE 中确认后操作")
		return
	}
	var req deleteVMReq
	_ = readJSON(r, &req)
	c, ok := s.h.Get(node.ID)
	if !ok {
		writeErr(w, http.StatusConflict, "节点离线，无法删除虚拟机")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 190*time.Second)
	defer cancel()
	frame, err := c.Call(ctx, protocol.TypeVMDelete,
		protocol.VMDeleteReq{Name: vm.Name, ID: vm.ExtID, RemoveDisks: req.RemoveDisks, Force: req.Force}, 180*time.Second)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "删除失败: %v", err)
		return
	}
	var resp protocol.VMDeleteResp
	if err := frame.Decode(&resp); err != nil {
		writeErr(w, http.StatusBadGateway, "解析响应失败: %v", err)
		return
	}
	level := "info"
	if resp.ExitCode != 0 {
		level = "warn"
	} else {
		_ = s.st.DeleteVMRecord(vm.ID)
		if len(resp.Removed) > 0 {
			level = "warn"
		}
	}
	what := "删除虚拟机定义"
	if req.RemoveDisks {
		what = "彻底删除虚拟机（含磁盘）"
	}
	msg := fmt.Sprintf("%s 对 %s 执行%s (exit %d)", s.clientName(r), vm.Name, what, resp.ExitCode)
	if len(resp.Removed) > 0 {
		msg += "，删除磁盘: " + strings.Join(resp.Removed, ", ")
	}
	s.st.AddEvent(level, "vm.delete", node.ID, vm.ID, msg)
	_ = c.Send(protocol.TypeInventoryReq, "", nil)
	writeOK(w, resp)
}

type vmQGAReq struct {
	Action string `json:"action"`
	OSType string `json:"os_type"`
	ISO    string `json:"iso"`
	Attach bool   `json:"attach"`
}

// handleVMQGA 检查 / 安装虚拟机的 qemu-guest-agent。
func (s *Server) handleVMQGA(w http.ResponseWriter, r *http.Request) {
	vm, node, err := s.loadVMScoped(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	var req vmQGAReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "install", "enable-rdp", "rdp", "osinfo", "os":
	default:
		action = "status"
	}
	c, ok := s.h.Get(node.ID)
	if !ok {
		writeErr(w, http.StatusConflict, "节点离线，无法操作虚拟机")
		return
	}
	timeout := 60 * time.Second
	switch action {
	case "install":
		timeout = 620 * time.Second
	case "enable-rdp", "rdp":
		timeout = 260 * time.Second
	case "osinfo", "os":
		timeout = 20 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout+10*time.Second)
	defer cancel()
	frame, err := c.Call(ctx, protocol.TypeVMQGA, protocol.QGAReq{
		Action: action,
		Name:   vm.Name,
		ID:     vm.ExtID,
		OSType: req.OSType,
		ISO:    req.ISO,
		Attach: req.Attach,
	}, timeout)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "操作失败: %v", err)
		return
	}
	var resp protocol.QGAResp
	if err := frame.Decode(&resp); err != nil {
		writeErr(w, http.StatusBadGateway, "解析响应失败: %v", err)
		return
	}
	if action == "install" {
		s.st.AddEvent("info", "vm.qga", node.ID, vm.ID,
			fmt.Sprintf("%s 为 %s 安装 qemu-guest-agent (exit %d)", s.clientName(r), vm.Name, resp.ExitCode))
	}
	// 开启 RDP 成功后，自动把连接参数写进虚机的 RDP 设置
	if (action == "enable-rdp" || action == "rdp") && resp.RDPEnabled {
		host := strings.TrimSpace(vm.RDPHost)
		if host == "" {
			host = vm.IP
		}
		port := resp.RDPPort
		if port <= 0 {
			port = 3389
		}
		patch := store.VMConnPatch{RDPHost: &host, RDPPort: &port}
		if resp.RDPUser != "" {
			user := resp.RDPUser
			patch.RDPUser = &user
		}
		if _, err := s.st.UpdateVMConn(vm.ID, patch); err == nil {
			s.st.AddEvent("info", "vm.rdp", node.ID, vm.ID,
				fmt.Sprintf("%s 为 %s 开启 GNOME 远程桌面（%s:%d，用户 %s）",
					s.clientName(r), vm.Name, host, port, resp.RDPUser))
		}
	}
	// 探测到 guest 的操作系统后写回虚机的 OS 字段，概要里直接可见
	if (action == "osinfo" || action == "os") && resp.OSInfo != "" {
		osName := resp.OSInfo
		if _, err := s.st.UpdateVMConn(vm.ID, store.VMConnPatch{OS: &osName}); err == nil {
			s.st.AddEvent("info", "vm.os", node.ID, vm.ID,
				fmt.Sprintf("%s 为 %s 探测到系统：%s", s.clientName(r), vm.Name, resp.OSInfo))
		}
	}
	// 记录 guest 内 agent 是否真的在运行，前端据此决定「安装 / 配置」按钮是否变灰
	_ = s.st.SetVMQGARunning(vm.ID, resp.Running)
	writeOK(w, resp)
}

// protoView 描述一种远程协议的连接方式。
type protoView struct {
	Name        string `json:"name"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	User        string `json:"user,omitempty"`
	URI         string `json:"uri,omitempty"`
	Command     string `json:"command,omitempty"`
	Enabled     bool   `json:"enabled"`
	Note        string `json:"note,omitempty"`
	Link        string `json:"link,omitempty"`
	PasswordSet bool   `json:"password_set,omitempty"`
	// Hint 是卡片在「未配置」状态下展示的提示（例如 PVE 控制台的 SSH 隧道命令）。
	Hint string `json:"hint,omitempty"`
}

func portOr(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

// hostOr 手工填写的地址优先，其次用 agent 上报的虚机 IP。
func hostOr(manual, fallback string) string {
	if h := strings.TrimSpace(manual); h != "" {
		return h
	}
	return strings.TrimSpace(fallback)
}

// normalizeVNCPort 把 libvirt 的显示号（:1）换算成 TCP 端口（5901）。
func normalizeVNCPort(p int) int {
	if p == 0 {
		return 5900
	}
	if p < 5900 {
		return 5900 + p
	}
	return p
}

// pveSocketConsole 判断该虚机的 VNC 是否走 PVE 的 Unix Socket 控制台。
// PVE 默认用 -vnc unix:/var/run/qemu-server/<vmid>.vnc 启动 QEMU，不监听 5900 等 TCP 端口，
// 此时不能用虚机 IP 兜底生成 VNC 地址，只能通过 SSH 隧道转发该 socket。
// 若 agent 从 qm showcmd 里解析到了 TCP 端口（-vnc 0.0.0.0:xxx），说明控制台已暴露在 TCP 上。
func pveSocketConsole(vm *store.VM, node *store.Node) bool {
	if node == nil || !strings.EqualFold(node.Hypervisor, "pve") {
		return false
	}
	if strings.TrimSpace(vm.ExtID) == "" || vm.VNCPort > 0 {
		return false
	}
	return true
}

// nodeAddr 返回 SSH 隧道使用的节点地址：优先 agent 上报地址，其次主机名 / 节点名。
func nodeAddr(node *store.Node) string {
	if node == nil {
		return ""
	}
	if a := strings.TrimSpace(node.Address); a != "" {
		return a
	}
	if h := strings.TrimSpace(node.Hostname); h != "" {
		return h
	}
	return strings.TrimSpace(node.Name)
}

// pveTunnelCommand 生成 PVE 控制台的 SSH 隧道命令（本地端口 -> <vmid>.vnc socket）。
func pveTunnelCommand(node *store.Node, vm *store.VM, localPort int) string {
	addr := nodeAddr(node)
	if addr == "" {
		addr = "<PVE地址>"
	}
	return fmt.Sprintf("ssh -L %d:/var/run/qemu-server/%s.vnc root@%s", localPort, vm.ExtID, addr)
}

// defaultPVETunnelPort 是 PVE 控制台 SSH 隧道建议使用的本地端口。
const defaultPVETunnelPort = 5999

func buildProtocols(vm *store.VM, node *store.Node) []protoView {
	ip := strings.TrimSpace(vm.IP)
	sshHost := hostOr(vm.SSHHost, ip)
	rdpHost := hostOr(vm.RDPHost, ip)
	vncHost := hostOr(vm.VNCHost, ip)
	spiceHost := hostOr(vm.SpiceHost, ip)
	rdHost := hostOr(vm.RustdeskHost, ip)

	sshPort := portOr(vm.SSHPort, 22)
	rdpPort := portOr(vm.RDPPort, 3389)
	vncPort := normalizeVNCPort(vm.VNCPort)
	spicePort := portOr(vm.SpicePort, 5930)

	// 「已配置」= 用户为该协议填过地址/端口/账号/密码/ID，或平台探测到端口；
	// 只是拿虚机 IP 兜底出来的协议算未配置，卡片上不显示 OK。
	sshConfigured := strings.TrimSpace(vm.SSHHost) != "" || vm.SSHPort > 0 || vm.SSHUser != "" || vm.SSHPass != ""
	rdpConfigured := strings.TrimSpace(vm.RDPHost) != "" || vm.RDPPort > 0 || vm.RDPUser != "" || vm.RDPPass != ""
	vncConfigured := strings.TrimSpace(vm.VNCHost) != "" || vm.VNCPort > 0 || vm.VNCUser != "" || vm.VNCPass != ""
	spiceConfigured := strings.TrimSpace(vm.SpiceHost) != "" || vm.SpicePort > 0 || vm.SpiceUser != "" || vm.SpicePass != ""
	rdConfigured := strings.TrimSpace(vm.RustdeskHost) != "" || strings.TrimSpace(vm.RustdeskID) != "" ||
		vm.RustdeskPort > 0 || vm.RustdeskPass != ""

	noHost := "未配置：可在下方「连接设置」中填写地址"
	out := make([]protoView, 0, 5)

	ssh := protoView{Name: "ssh", Host: sshHost, Port: sshPort, User: vm.SSHUser, Enabled: sshConfigured, PasswordSet: vm.SSHPass != ""}
	if sshConfigured {
		at := ""
		if vm.SSHUser != "" {
			at = url.QueryEscape(vm.SSHUser) + "@"
		}
		ssh.URI = fmt.Sprintf("ssh://%s%s:%d", at, sshHost, sshPort)
		ssh.Command = fmt.Sprintf("ssh -p %d %s@%s", sshPort, usrOr(vm.SSHUser), sshHost)
		if vm.SSHUser == "" {
			ssh.Command = fmt.Sprintf("ssh -p %d %s", sshPort, sshHost)
		}
	} else {
		ssh.Note = noHost
	}
	out = append(out, ssh)

	rdpUser := vm.RDPUser
	if rdpUser == "" {
		rdpUser = vm.SSHUser
	}
	rdp := protoView{Name: "rdp", Host: rdpHost, Port: rdpPort, User: rdpUser, Enabled: rdpConfigured}
	if rdpConfigured {
		rdp.URI = fmt.Sprintf("rdp://%s:%d", rdpHost, rdpPort)
		rdp.Command = fmt.Sprintf("mstsc /v:%s:%d", rdpHost, rdpPort)
		rdp.Link = "/api/vms/" + vm.ID + "/remote.rdp"
		rdp.PasswordSet = vm.RDPPass != ""
		if vm.RDPPass != "" {
			rdp.Note = "密码已保存，连接时按提示输入（不会写进 .rdp 文件）"
		}
	} else {
		rdp.Note = noHost
	}
	out = append(out, rdp)

	vnc := protoView{Name: "vnc", Host: vncHost, Port: vncPort, User: vm.VNCUser, Enabled: vncConfigured}
	if vncConfigured {
		vnc.URI = fmt.Sprintf("vnc://%s:%d", vncHost, vncPort)
		vnc.Command = fmt.Sprintf("vncviewer %s:%d", vncHost, vncPort)
		vnc.Link = "/api/vms/" + vm.ID + "/remote.vnc"
		vnc.PasswordSet = vm.VNCPass != ""
		if vm.VNCPass != "" {
			vnc.Note = "连接时输入已保存的 VNC 密码"
		} else {
			vnc.Note = "未设置密码"
		}
	} else if pveSocketConsole(vm, node) {
		// PVE 的 noVNC 控制台走 Unix Socket，虚机 IP:5900 并没有服务在听：
		// 不能拿虚机 IP 兜底，改为给出手工填隧道地址的指引（界面结构不变，只换卡片提示）。
		vnc.Host = ""
		vnc.Port = 0
		vnc.Hint = pveTunnelCommand(node, vm, defaultPVETunnelPort)
		vnc.Note = fmt.Sprintf("PVE 控制台走 Unix Socket：先执行上面的 SSH 隧道命令，再把连接设置里的 VNC 地址填 127.0.0.1、端口填 %d", defaultPVETunnelPort)
	} else {
		vnc.Note = noHost
	}
	out = append(out, vnc)

	spice := protoView{Name: "spice", Host: spiceHost, Port: spicePort, User: vm.SpiceUser, Enabled: spiceConfigured}
	if spiceConfigured {
		spice.URI = fmt.Sprintf("spice://%s:%d", spiceHost, spicePort)
		spice.Command = fmt.Sprintf("remote-viewer spice://%s:%d", spiceHost, spicePort)
		spice.PasswordSet = vm.SpicePass != ""
		if vm.SpicePass != "" {
			spice.Note = "连接时输入已保存的 SPICE 密码"
		}
	} else {
		spice.Note = noHost
	}
	out = append(out, spice)

	target := vm.RustdeskID
	if target == "" && rdHost != "" {
		if vm.RustdeskPort > 0 {
			target = fmt.Sprintf("%s:%d", rdHost, vm.RustdeskPort)
		} else {
			target = rdHost
		}
	}
	rd := protoView{Name: "rustdesk", Host: rdHost, Port: vm.RustdeskPort, Enabled: rdConfigured}
	if rdConfigured {
		rd.URI = "rustdesk://" + target
		rd.Command = target
		rd.PasswordSet = vm.RustdeskPass != ""
		if vm.RustdeskID != "" {
			rd.Note = "在 RustDesk 客户端中填入该 ID"
		} else {
			rd.Note = "在 RustDesk 客户端中按 IP 直连"
		}
		if vm.RustdeskPass != "" {
			rd.Note += "；密码已保存"
		}
	} else {
		rd.Note = "填写 RustDesk ID 或地址后可用"
	}
	out = append(out, rd)

	return out
}

func usrOr(s string) string {
	if s == "" {
		return "root"
	}
	return s
}

func (s *Server) handleVMConnection(w http.ResponseWriter, r *http.Request) {
	vm, node, err := s.loadVMScoped(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	writeOK(w, map[string]any{
		"vm":          vm,
		"node":        node,
		"node_online": s.h.Online(node.ID),
		"protocols":   buildProtocols(vm, node),
		"terminal_ws": fmt.Sprintf("/api/vms/%s/terminal", vm.ID),
		"tunnel_ws":   fmt.Sprintf("/api/vms/%s/tunnel", vm.ID),
	})
}

func (s *Server) handleVMRDPFile(w http.ResponseWriter, r *http.Request) {
	vm, node, err := s.loadVMScoped(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	host := hostOr(vm.RDPHost, vm.IP)
	if host == "" {
		writeErr(w, http.StatusBadRequest, "尚未获取到虚机 IP")
		return
	}
	port := portOr(vm.RDPPort, 3389)
	user := vm.RDPUser
	if user == "" {
		user = vm.SSHUser
	}
	// 分辨率与全屏：默认 1920x1080 窗口，?full=1 为全屏，?w=&h= 可自定义
	vw := intQuery(r, "w", 1920)
	vh := intQuery(r, "h", 1080)
	if vw < 640 || vw > 7680 {
		vw = 1920
	}
	if vh < 480 || vh > 4320 {
		vh = 1080
	}
	full := r.URL.Query().Get("full") == "1"

	body := rdpFileContent(host, port, user, vw, vh, full)
	filename := downloadName(vm.Name, node.Name, ".rdp")
	w.Header().Set("Content-Type", "application/rdp; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	_, _ = w.Write([]byte(body))
}

// downloadName 生成连接文件的下载名：<虚机名>_<节点名>.<ext>，
// 便于分辨虚机所在节点，也避免不同节点上的同名虚机下载后互相覆盖。
func downloadName(vmName, nodeName, ext string) string {
	repl := strings.NewReplacer(
		" ", "_", "/", "_", "\\", "_", ":", "_", "*", "_",
		"?", "_", `"`, "_", "<", "_", ">", "_", "|", "_",
	)
	base := strings.Trim(repl.Replace(strings.TrimSpace(vmName)), "_")
	if base == "" {
		base = "vm"
	}
	if node := strings.Trim(repl.Replace(strings.TrimSpace(nodeName)), "_"); node != "" {
		base += "_" + node
	}
	return base + ext
}

// handleVMVNCFile 下发 UltraVNC Viewer 可直接打开的 .vnc 连接文件。
func (s *Server) handleVMVNCFile(w http.ResponseWriter, r *http.Request) {
	vm, node, err := s.loadVMScoped(r, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	host := hostOr(vm.VNCHost, vm.IP)
	if host == "" {
		writeErr(w, http.StatusBadRequest, "尚未获取到虚机 IP")
		return
	}
	// PVE 控制台走 Unix Socket 且未手工指定地址时，虚机 IP:5900 上并没有服务，
	// 直接下发这个 .vnc 文件会连不通，改为提示先建隧道再填写隧道地址。
	if strings.TrimSpace(vm.VNCHost) == "" && pveSocketConsole(vm, node) {
		writeErr(w, http.StatusBadRequest, "PVE 控制台走 Unix Socket，不监听 TCP：先执行 %s，再把连接设置里的 VNC 地址填 127.0.0.1、端口填 %d",
			pveTunnelCommand(node, vm, defaultPVETunnelPort), defaultPVETunnelPort)
		return
	}
	port := normalizeVNCPort(vm.VNCPort)
	filename := downloadName(vm.Name, node.Name, ".vnc")
	w.Header().Set("Content-Type", "application/x-vnc; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	_, _ = w.Write([]byte(vncFileContent(host, port)))
}

// vncFileContent 生成 UltraVNC Viewer 的连接文件（.vnc）内容。
func vncFileContent(host string, port int) string {
	return fmt.Sprintf("[Connection]\r\nhost=%s\r\nport=%d\r\n", host, port)
}

// rdpFileContent 生成 .rdp 连接文件内容（含分辨率 / 全屏设置）。
func rdpFileContent(host string, port int, user string, vw, vh int, full bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "full address:s:%s:%d\r\n", host, port)
	if user != "" {
		fmt.Fprintf(&b, "username:s:%s\r\n", user)
	}
	b.WriteString("prompt for credentials:i:1\r\n")
	if full {
		b.WriteString("screen mode id:i:2\r\n")
	} else {
		b.WriteString("screen mode id:i:1\r\n")
	}
	fmt.Fprintf(&b, "desktopwidth:i:%d\r\n", vw)
	fmt.Fprintf(&b, "desktopheight:i:%d\r\n", vh)
	b.WriteString("smart sizing:i:1\r\n")
	b.WriteString("dynamic resolution:i:1\r\n")
	b.WriteString("use multimon:i:0\r\n")
	b.WriteString("session bpp:i:32\r\n")
	b.WriteString("compression:i:1\r\n")
	b.WriteString("bandwidthautodetect:i:1\r\n")
	b.WriteString("networkautodetect:i:1\r\n")
	b.WriteString("redirectclipboard:i:1\r\n")
	b.WriteString("audiomode:i:0\r\n")
	b.WriteString("authentication level:i:0\r\n")
	return b.String()
}

// 供终端与隧道处理器复用：解析目标地址。
func tunnelTarget(vm *store.VM, proto string, q url.Values) (string, int, error) {
	proto = strings.ToLower(proto)
	host := strings.TrimSpace(q.Get("host"))
	if host == "" {
		switch proto {
		case "ssh":
			host = hostOr(vm.SSHHost, vm.IP)
		case "rdp":
			host = hostOr(vm.RDPHost, vm.IP)
		case "vnc":
			host = hostOr(vm.VNCHost, vm.IP)
		case "spice":
			host = hostOr(vm.SpiceHost, vm.IP)
		case "rustdesk":
			host = hostOr(vm.RustdeskHost, vm.IP)
		default:
			host = strings.TrimSpace(vm.IP)
		}
	}
	if host == "" {
		return "", 0, fmt.Errorf("虚拟机没有可用 IP，请在连接设置中手工填写地址")
	}
	port := 0
	if p := q.Get("port"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n <= 0 || n > 65535 {
			return "", 0, fmt.Errorf("端口 %q 无效", p)
		}
		port = n
	}
	if port == 0 {
		switch proto {
		case "ssh":
			port = portOr(vm.SSHPort, 22)
		case "rdp":
			port = portOr(vm.RDPPort, 3389)
		case "vnc":
			port = normalizeVNCPort(vm.VNCPort)
		case "spice":
			port = portOr(vm.SpicePort, 5930)
		case "rustdesk":
			if vm.RustdeskPort > 0 {
				port = vm.RustdeskPort
			} else {
				port = 21118
			}
		default:
			return "", 0, fmt.Errorf("未知协议 %q，请显式指定 port", proto)
		}
	}
	return host, port, nil
}
