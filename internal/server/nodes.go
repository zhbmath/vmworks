package server

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/zhbmath/vmworks/internal/protocol"
	"github.com/zhbmath/vmworks/internal/store"
)

// nodeView 是带实时在线状态的节点视图。
type nodeView struct {
	*store.Node
	Online    bool     `json:"online"`
	VMCount   int      `json:"vm_count"`
	VMRunning int      `json:"vms_running"`
	GPUs      []string `json:"gpus"`
}

// gpuLabels 按 vid:pid 识别计算卡型号，只给已知型号打标记（ASPEED 等 BMC 显卡忽略）。
func gpuLabels(devs []protocol.PCIDevice) []string {
	seen := make(map[string]bool, 4)
	out := make([]string, 0, 2)
	for _, d := range devs {
		switch strings.ToLower(d.Class) {
		case "0300", "0302", "0380":
		default:
			continue
		}
		var label string
		switch strings.ToLower(strings.TrimSpace(d.VendorID)) + ":" + strings.ToLower(strings.TrimSpace(d.DeviceID)) {
		case "10de:26ba":
			label = "L20"
		case "10de:2bb9":
			label = "RTX 6000D"
		}
		if label != "" && !seen[label] {
			seen[label] = true
			out = append(out, label)
		}
	}
	return out
}

func (s *Server) nodeViews(u *store.User) ([]*nodeView, error) {
	nodes, err := s.st.ListNode()
	if err != nil {
		return nil, err
	}
	vmCount := map[string]struct{ total, running int }{}
	vms, err := s.st.ListVMs("")
	if err == nil {
		for _, v := range vms {
			c := vmCount[v.NodeID]
			c.total++
			if v.State == "running" {
				c.running++
			}
			vmCount[v.NodeID] = c
		}
	}
	out := make([]*nodeView, 0, len(nodes))
	for _, n := range nodes {
		if !userNodeAllowed(u, n.ID) {
			continue
		}
		online := s.h.Online(n.ID)
		status := n.Status
		if online {
			status = "online"
		} else if status == "online" {
			status = "offline"
		}
		n.Status = status
		c := vmCount[n.ID]
		gpus := []string{}
		if a, err := s.st.NodeAssets(n.ID); err == nil {
			gpus = gpuLabels(a.PCIDevices)
		}
		out = append(out, &nodeView{Node: n, Online: online, VMCount: c.total, VMRunning: c.running, GPUs: gpus})
	}
	return out, nil
}

func (s *Server) handleListNode(w http.ResponseWriter, r *http.Request) {
	views, err := s.nodeViews(s.currentUser(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取节点失败: %v", err)
		return
	}
	writeOK(w, map[string]any{"nodes": views})
}

type createNodeReq struct {
	Name       string `json:"name"`
	Mode       string `json:"mode"`
	ListenAddr string `json:"listen_addr"`
}

// nodeNameTaken 返回与 name 重名的节点（忽略大小写、首尾空格），excludeID 用于改名时排除自身。
func (s *Server) nodeNameTaken(name, excludeID string) *store.Node {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	nodes, err := s.st.ListNode()
	if err != nil {
		return nil
	}
	for _, n := range nodes {
		if n.ID == excludeID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(n.Name), name) {
			return n
		}
	}
	return nil
}

func (s *Server) handleCreateNode(w http.ResponseWriter, r *http.Request) {
	var req createNodeReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		req.Name = "node-" + time.Now().Format("0102-150405")
	}
	// 同名节点不允许重复创建：同一个宿主机重复接出多条记录会让节点列表混乱、虚机归属不清
	if dup := s.nodeNameTaken(req.Name, ""); dup != nil {
		writeErr(w, http.StatusConflict,
			fmt.Sprintf("节点名 %s 已存在（%s），请换一个名称，或先在节点页删除旧记录", dup.Name, dup.ID))
		return
	}
	if req.Mode != "listen" {
		req.Mode = "dial"
	}
	node, token, err := s.st.CreateNode(req.Name, req.Mode, strings.TrimSpace(req.ListenAddr))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建节点失败: %v", err)
		return
	}
	base := s.baseURL(r)
	cmd := fmt.Sprintf("curl -fsSL %s/install.sh | sudo sh -s -- --server %s --token %s", base, base, token)
	s.st.AddEvent("info", "node.create", node.ID, "", "创建节点 "+node.Name)
	writeOK(w, map[string]any{
		"node":            node,
		"token":           token,
		"install_command": cmd,
		"download_url":    base + "/dl/vmworks-agent-linux-amd64",
	})
}

func (s *Server) handleGetNode(w http.ResponseWriter, r *http.Request) {
	node, err := s.st.GetNode(r.PathValue("id"))
	if err != nil || !userNodeAllowed(s.currentUser(r), node.ID) {
		writeErr(w, http.StatusNotFound, "节点不存在")
		return
	}
	vms, _ := s.st.ListVMs(node.ID)
	events, _ := s.st.ListEvents(50)
	filtered := make([]*store.Event, 0, 20)
	for _, e := range events {
		if e.NodeID == node.ID {
			filtered = append(filtered, e)
		}
	}
	assets, aerr := s.st.NodeAssets(node.ID)
	if aerr != nil || assets == nil {
		assets = &store.NodeAssets{
			Bridges: []protocol.Bridge{}, Pools: []protocol.Pool{}, Ifaces: []protocol.Iface{},
			PCIDevices: []protocol.PCIDevice{}, USBDevices: []protocol.USBDevice{},
		}
	}
	writeOK(w, map[string]any{
		"node":        node,
		"online":      s.h.Online(node.ID),
		"vms":         vms,
		"events":      filtered,
		"bridges":     assets.Bridges,
		"pools":       assets.Pools,
		"ifaces":      assets.Ifaces,
		"pci_devices": assets.PCIDevices,
		"usb_devices": assets.USBDevices,
		"gpus":        gpuLabels(assets.PCIDevices),
	})
}

type updateNodeReq struct {
	Name       *string `json:"name"`
	ListenAddr *string `json:"listen_addr"`
	Mode       *string `json:"mode"`
}

func (s *Server) handleUpdateNode(w http.ResponseWriter, r *http.Request) {
	node, err := s.st.GetNode(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "节点不存在")
		return
	}
	var req updateNodeReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	name, addr, mode := node.Name, node.ListenAddr, node.Mode
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		name = strings.TrimSpace(*req.Name)
	}
	// 改名同样不能与其它节点重名
	if dup := s.nodeNameTaken(name, node.ID); dup != nil {
		writeErr(w, http.StatusConflict,
			fmt.Sprintf("节点名 %s 已存在（%s），请换一个名称", dup.Name, dup.ID))
		return
	}
	if req.ListenAddr != nil {
		addr = strings.TrimSpace(*req.ListenAddr)
	}
	if req.Mode != nil {
		mode = *req.Mode
	}
	if err := s.st.UpdateNodeSettings(node.ID, name, addr, mode); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存节点失败: %v", err)
		return
	}
	updated, _ := s.st.GetNode(node.ID)
	writeOK(w, map[string]any{"node": updated})
}

func (s *Server) handleDeleteNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	node, err := s.st.GetNode(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "节点不存在")
		return
	}
	if c, ok := s.h.Get(id); ok {
		c.Close()
	}
	if err := s.st.DeleteNode(id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除节点失败: %v", err)
		return
	}
	s.st.AddEvent("info", "node.delete", id, "", "删除节点 "+node.Name)
	writeOK(w, map[string]bool{"ok": true})
}

// handleConnectNode 由服务端主动连入节点（节点无法外连时的兜底模式）。
func (s *Server) handleConnectNode(w http.ResponseWriter, r *http.Request) {
	node, err := s.st.GetNode(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "节点不存在")
		return
	}
	if strings.TrimSpace(node.ListenAddr) == "" {
		writeErr(w, http.StatusBadRequest, "该节点未配置监听地址")
		return
	}
	if s.h.Online(node.ID) {
		writeOK(w, map[string]any{"ok": true, "message": "节点已在线"})
		return
	}
	target, err := nodeWSURL(node.ListenAddr)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "监听地址无效: %v", err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	d := websocket.Dialer{HandshakeTimeout: 15 * time.Second, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}} //nolint:gosec
	ws, resp, err := d.DialContext(ctx, target, nil)
	if err != nil {
		status := "连接失败"
		if resp != nil {
			status = fmt.Sprintf("连接失败 (HTTP %d)", resp.StatusCode)
		}
		writeErr(w, http.StatusBadGateway, "%s: %v", status, err)
		return
	}
	s.h.Attach(node.ID, node.ListenAddr, ws, s.agentControl)
	s.st.AddEvent("info", "node.connect", node.ID, "", "服务端主动连入 "+node.ListenAddr)
	writeOK(w, map[string]any{"ok": true})
}

func nodeWSURL(addr string) (string, error) {
	raw := addr
	if !strings.Contains(raw, "://") {
		raw = "ws://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "ws", "wss":
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	default:
		return "", fmt.Errorf("不支持的协议 %q", u.Scheme)
	}
	u.Path = "/ws/agent"
	return u.String(), nil
}

type execReq struct {
	Command    string `json:"command"`
	TimeoutSec int    `json:"timeout_sec"`
}

func (s *Server) handleNodeExec(w http.ResponseWriter, r *http.Request) {
	nodeID := r.PathValue("id")
	node, err := s.st.GetNode(nodeID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "节点不存在")
		return
	}
	var req execReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if strings.TrimSpace(req.Command) == "" {
		writeErr(w, http.StatusBadRequest, "命令不能为空")
		return
	}
	c, ok := s.h.Get(nodeID)
	if !ok {
		writeErr(w, http.StatusConflict, "节点离线")
		return
	}
	timeout := req.TimeoutSec
	if timeout <= 0 || timeout > 600 {
		timeout = 120
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(timeout+10)*time.Second)
	defer cancel()
	frame, err := c.Call(ctx, protocol.TypeExecReq, protocol.ExecReq{Command: req.Command, TimeoutSec: timeout},
		time.Duration(timeout+5)*time.Second)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "执行失败: %v", err)
		return
	}
	var resp protocol.ExecResp
	if err := frame.Decode(&resp); err != nil {
		writeErr(w, http.StatusBadGateway, "解析响应失败: %v", err)
		return
	}
	s.st.AddEvent("info", "node.exec", nodeID, "", fmt.Sprintf("%s 在节点 %s 执行命令: %s (exit %d)",
		s.clientName(r), node.Name, req.Command, resp.ExitCode))
	writeOK(w, resp)
}

func (s *Server) handleNodeInventory(w http.ResponseWriter, r *http.Request) {
	nodeID := r.PathValue("id")
	c, ok := s.h.Get(nodeID)
	if !ok {
		writeErr(w, http.StatusConflict, "节点离线")
		return
	}
	if err := c.Send(protocol.TypeInventoryReq, "", nil); err != nil {
		writeErr(w, http.StatusBadGateway, "下发刷新指令失败: %v", err)
		return
	}
	writeOK(w, map[string]bool{"ok": true})
}

// handleNodeStorage 在节点上新建存储池（libvirt: virsh pool-define-as；PVE: pvesm add dir）。
func (s *Server) handleNodeStorage(w http.ResponseWriter, r *http.Request) {
	node, err := s.st.GetNode(r.PathValue("id"))
	if err != nil || !userNodeAllowed(s.currentUser(r), node.ID) {
		writeErr(w, http.StatusNotFound, "节点不存在")
		return
	}
	var req protocol.StorageCreateReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Target = strings.TrimSpace(req.Target)
	if req.Name == "" || req.Target == "" {
		writeErr(w, http.StatusBadRequest, "存储名称与路径不能为空")
		return
	}
	c, ok := s.h.Get(node.ID)
	if !ok {
		writeErr(w, http.StatusConflict, "节点离线，无法新建存储")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	frame, err := c.Call(ctx, protocol.TypeStorageCreate, req, 110*time.Second)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "新建存储失败: %v", err)
		return
	}
	var resp protocol.StorageCreateResp
	if err := frame.Decode(&resp); err != nil {
		writeErr(w, http.StatusBadGateway, "解析响应失败: %v", err)
		return
	}
	level := "info"
	if resp.ExitCode != 0 {
		level = "warn"
	}
	s.st.AddEvent(level, "node.storage", node.ID, "",
		fmt.Sprintf("%s 在节点 %s 新建存储 %s（%s）", s.clientName(r), node.Name, req.Name, req.Target))
	writeOK(w, resp)
}

// clientName 返回当前操作者名称，用于审计事件。
func (s *Server) clientName(r *http.Request) string {
	if u := s.currentUser(r); u != nil {
		return u.Username
	}
	return "控制台"
}
