package server

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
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

func (s *Server) vmViews(nodeID string) ([]*vmView, error) {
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
		out = append(out, &vmView{VM: v, NodeName: names[v.NodeID], NodeOnline: s.h.Online(v.NodeID)})
	}
	return out, nil
}

func (s *Server) handleListVM(w http.ResponseWriter, r *http.Request) {
	views, err := s.vmViews(r.URL.Query().Get("node_id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取虚机失败: %v", err)
		return
	}
	writeOK(w, map[string]any{"vms": views})
}

func (s *Server) handleGetVM(w http.ResponseWriter, r *http.Request) {
	vm, node, err := s.loadVM(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	writeOK(w, map[string]any{
		"vm":          vm,
		"node":        node,
		"node_online": s.h.Online(node.ID),
		"protocols":   buildProtocols(vm),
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

func (s *Server) handleUpdateVM(w http.ResponseWriter, r *http.Request) {
	vm, _, err := s.loadVM(r.PathValue("id"))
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
	writeOK(w, map[string]any{"vm": updated, "protocols": buildProtocols(updated)})
}

type vmActionReq struct {
	Action string `json:"action"`
}

func (s *Server) handleVMAction(w http.ResponseWriter, r *http.Request) {
	vm, node, err := s.loadVM(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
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
	frame, err := c.Call(ctx, protocol.TypeVMAction, protocol.VMAction{Name: vm.Name, Action: req.Action}, 140*time.Second)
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

// protoView 描述一种远程协议的连接方式。
type protoView struct {
	Name    string `json:"name"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	User    string `json:"user,omitempty"`
	URI     string `json:"uri,omitempty"`
	Command string `json:"command,omitempty"`
	Enabled bool   `json:"enabled"`
	Note    string `json:"note,omitempty"`
	Link    string `json:"link,omitempty"`
}

func portOr(v, def int) int {
	if v > 0 {
		return v
	}
	return def
}

func buildProtocols(vm *store.VM) []protoView {
	host := strings.TrimSpace(vm.IP)
	sshPort := portOr(vm.SSHPort, 22)
	rdpPort := portOr(vm.RDPPort, 3389)
	vncPort := portOr(vm.VNCPort, 5900)
	spicePort := portOr(vm.SpicePort, 5930)

	noHost := "尚未获取到虚机 IP，可在「连接设置」中手动填写"
	out := make([]protoView, 0, 5)

	ssh := protoView{Name: "ssh", Host: host, Port: sshPort, User: vm.SSHUser, Enabled: host != ""}
	if host != "" {
		at := ""
		if vm.SSHUser != "" {
			at = url.QueryEscape(vm.SSHUser) + "@"
		}
		ssh.URI = fmt.Sprintf("ssh://%s%s:%d", at, host, sshPort)
		if vm.SSHUser != "" {
			ssh.Command = fmt.Sprintf("ssh -p %d %s@%s", sshPort, vm.SSHUser, host)
		} else {
			ssh.Command = fmt.Sprintf("ssh -p %d %s", sshPort, host)
		}
	} else {
		ssh.Note = noHost
	}
	out = append(out, ssh)

	rdp := protoView{Name: "rdp", Host: host, Port: rdpPort, User: vm.SSHUser, Enabled: host != ""}
	if host != "" {
		rdp.URI = fmt.Sprintf("rdp://%s:%d", host, rdpPort)
		rdp.Command = fmt.Sprintf("mstsc /v:%s:%d", host, rdpPort)
		rdp.Link = "/api/vms/" + vm.ID + "/remote.rdp"
	} else {
		rdp.Note = noHost
	}
	out = append(out, rdp)

	vnc := protoView{Name: "vnc", Host: host, Port: vncPort, Enabled: host != ""}
	if host != "" {
		vnc.URI = fmt.Sprintf("vnc://%s:%d", host, vncPort)
		vnc.Command = fmt.Sprintf("vncviewer %s:%d", host, vncPort)
		vnc.Note = "端口来自 libvirt 的 VNC 显示配置"
	} else {
		vnc.Note = noHost
	}
	out = append(out, vnc)

	spice := protoView{Name: "spice", Host: host, Port: spicePort, Enabled: host != ""}
	if host != "" {
		spice.URI = fmt.Sprintf("spice://%s:%d", host, spicePort)
		spice.Command = fmt.Sprintf("remote-viewer spice://%s:%d", host, spicePort)
	} else {
		spice.Note = noHost
	}
	out = append(out, spice)

	rd := protoView{Name: "rustdesk", Host: host, Enabled: vm.RustdeskID != ""}
	if vm.RustdeskID != "" {
		rd.URI = "rustdesk://" + vm.RustdeskID
		rd.Command = vm.RustdeskID
		rd.Note = "在 RustDesk 客户端中填入该 ID"
	} else {
		rd.Note = "在连接设置中填写 RustDesk ID 后可用"
	}
	out = append(out, rd)

	return out
}

func (s *Server) handleVMConnection(w http.ResponseWriter, r *http.Request) {
	vm, node, err := s.loadVM(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	writeOK(w, map[string]any{
		"vm":          vm,
		"node":        node,
		"node_online": s.h.Online(node.ID),
		"protocols":   buildProtocols(vm),
		"terminal_ws": fmt.Sprintf("/api/vms/%s/terminal", vm.ID),
		"tunnel_ws":   fmt.Sprintf("/api/vms/%s/tunnel", vm.ID),
	})
}

func (s *Server) handleVMRDPFile(w http.ResponseWriter, r *http.Request) {
	vm, _, err := s.loadVM(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "虚拟机不存在")
		return
	}
	host := strings.TrimSpace(vm.IP)
	if host == "" {
		writeErr(w, http.StatusBadRequest, "尚未获取到虚机 IP")
		return
	}
	port := portOr(vm.RDPPort, 3389)
	var b strings.Builder
	fmt.Fprintf(&b, "full address:s:%s:%d\r\n", host, port)
	if vm.SSHUser != "" {
		fmt.Fprintf(&b, "username:s:%s\r\n", vm.SSHUser)
	}
	b.WriteString("prompt for credentials:i:1\r\n")
	b.WriteString("screen mode id:i:2\r\n")
	b.WriteString("session bpp:i:32\r\n")
	b.WriteString("redirectclipboard:i:1\r\n")
	b.WriteString("audiomode:i:0\r\n")
	b.WriteString("authentication level:i:0\r\n")
	filename := strings.NewReplacer(" ", "_", "/", "_", "\\", "_").Replace(vm.Name) + ".rdp"
	w.Header().Set("Content-Type", "application/rdp; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	_, _ = w.Write([]byte(b.String()))
}

// 供终端与隧道处理器复用：解析目标地址。
func tunnelTarget(vm *store.VM, proto string, q url.Values) (string, int, error) {
	host := strings.TrimSpace(q.Get("host"))
	if host == "" {
		host = strings.TrimSpace(vm.IP)
	}
	if host == "" {
		return "", 0, fmt.Errorf("虚拟机没有可用 IP")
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
		switch strings.ToLower(proto) {
		case "ssh":
			port = portOr(vm.SSHPort, 22)
		case "rdp":
			port = portOr(vm.RDPPort, 3389)
		case "vnc":
			port = portOr(vm.VNCPort, 5900)
		case "spice":
			port = portOr(vm.SpicePort, 5930)
		default:
			return "", 0, fmt.Errorf("未知协议 %q，请显式指定 port", proto)
		}
	}
	return host, port, nil
}
