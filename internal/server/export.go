package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// vmConnectionExport 是导出文件里单台虚机的连接信息（含密码，仅用于备份 / 迁移）。
type vmConnectionExport struct {
	ID       string `json:"id"`
	NodeID   string `json:"node_id"`
	NodeName string `json:"node_name"`
	Name     string `json:"name"`
	UUID     string `json:"uuid"`
	ExtID    string `json:"ext_id,omitempty"`
	State    string `json:"state"`
	IP       string `json:"ip,omitempty"`
	OS       string `json:"os,omitempty"`

	SSHHost string `json:"ssh_host,omitempty"`
	SSHPort int    `json:"ssh_port,omitempty"`
	SSHUser string `json:"ssh_user,omitempty"`
	SSHPass string `json:"ssh_password,omitempty"`

	RDPHost string `json:"rdp_host,omitempty"`
	RDPPort int    `json:"rdp_port,omitempty"`
	RDPUser string `json:"rdp_user,omitempty"`
	RDPPass string `json:"rdp_password,omitempty"`

	VNCUser string `json:"vnc_user,omitempty"`
	VNCHost string `json:"vnc_host,omitempty"`
	VNCPort int    `json:"vnc_port,omitempty"`
	VNCPass string `json:"vnc_password,omitempty"`

	SpiceUser string `json:"spice_user,omitempty"`
	SpiceHost string `json:"spice_host,omitempty"`
	SpicePort int    `json:"spice_port,omitempty"`
	SpicePass string `json:"spice_password,omitempty"`

	RustdeskID   string `json:"rustdesk_id,omitempty"`
	RustdeskHost string `json:"rustdesk_host,omitempty"`
	RustdeskPort int    `json:"rustdesk_port,omitempty"`
	RustdeskPass string `json:"rustdesk_password,omitempty"`

	Disks     []string `json:"disks,omitempty"`
	Notes     string   `json:"notes,omitempty"`
	UpdatedAt int64    `json:"updated_at"`
}

// vmConnExportNode 是导出文件里的节点信息（用于还原时对齐 node_id）。
type vmConnExportNode struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	OS      string `json:"os,omitempty"`
}

type vmConnExportDoc struct {
	Product    string               `json:"product"`
	Version    string               `json:"version"`
	ExportedAt string               `json:"exported_at"`
	Count      int                  `json:"count"`
	Nodes      []vmConnExportNode   `json:"nodes"`
	VMs        []vmConnectionExport `json:"vms"`
}

// handleExportVMConnections 导出所有虚机的连接信息（SSH / RDP / VNC / SPICE / RustDesk），用于备份。
func (s *Server) handleExportVMConnections(w http.ResponseWriter, r *http.Request) {
	vms, err := s.st.ListVMs("")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取虚机列表失败")
		return
	}
	nodes, err := s.st.ListNode()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取节点列表失败")
		return
	}
	doc := vmConnExportDoc{
		Product:    "vmworks",
		Version:    s.cfg.Version,
		ExportedAt: time.Now().Format(time.RFC3339),
		Count:      len(vms),
		Nodes:      make([]vmConnExportNode, 0, len(nodes)),
		VMs:        make([]vmConnectionExport, 0, len(vms)),
	}
	nodeName := make(map[string]string, len(nodes))
	for _, n := range nodes {
		nodeName[n.ID] = n.Name
		doc.Nodes = append(doc.Nodes, vmConnExportNode{ID: n.ID, Name: n.Name, Address: n.Address, OS: n.OS})
	}
	for _, v := range vms {
		doc.VMs = append(doc.VMs, vmConnectionExport{
			ID:       v.ID,
			NodeID:   v.NodeID,
			NodeName: nodeName[v.NodeID],
			Name:     v.Name,
			UUID:     v.UUID,
			ExtID:    v.ExtID,
			State:    v.State,
			IP:       v.IP,
			OS:       v.OS,

			SSHHost: v.SSHHost, SSHPort: v.SSHPort, SSHUser: v.SSHUser, SSHPass: v.SSHPass,
			RDPHost: v.RDPHost, RDPPort: v.RDPPort, RDPUser: v.RDPUser, RDPPass: v.RDPPass,
			VNCUser: v.VNCUser, VNCHost: v.VNCHost, VNCPort: v.VNCPort, VNCPass: v.VNCPass,
			SpiceUser: v.SpiceUser, SpiceHost: v.SpiceHost, SpicePort: v.SpicePort, SpicePass: v.SpicePass,

			RustdeskID:   v.RustdeskID,
			RustdeskHost: v.RustdeskHost,
			RustdeskPort: v.RustdeskPort,
			RustdeskPass: v.RustdeskPass,

			Disks:     v.Disks,
			Notes:     v.Notes,
			UpdatedAt: v.UpdatedAt,
		})
	}
	if doc.VMs == nil {
		doc.VMs = []vmConnectionExport{}
	}
	body, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成备份文件失败")
		return
	}
	name := "vmworks-vm-connections-" + time.Now().Format("20060102-150405") + ".json"
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(append(body, '\n'))
	s.st.AddEvent("info", "export", "", "",
		fmt.Sprintf("%s 导出虚机连接信息备份（%d 台）", s.clientName(r), doc.Count))
}
