package server

import (
	"net/http"

	"github.com/zhbmath/vmworks/internal/protocol"
	"github.com/zhbmath/vmworks/internal/store"
)

// nodeAssetsView 是某个节点的网络 / 存储 / 可直通设备清单。
type nodeAssetsView struct {
	NodeID     string               `json:"node_id"`
	NodeName   string               `json:"node_name"`
	Online     bool                 `json:"online"`
	AgentVer   string               `json:"agent_version,omitempty"`
	TS         int64                `json:"ts"`
	Bridges    []protocol.Bridge    `json:"bridges"`
	Pools      []protocol.Pool      `json:"pools"`
	Ifaces     []protocol.Iface     `json:"ifaces"`
	PCIDevices []protocol.PCIDevice `json:"pci_devices"`
	USBDevices []protocol.USBDevice `json:"usb_devices"`
}

// assetsViews 汇总所有节点上报的网络与存储清单。
func (s *Server) assetsViews(u *store.User) ([]*nodeAssetsView, error) {
	nodes, err := s.st.ListNode()
	if err != nil {
		return nil, err
	}
	out := make([]*nodeAssetsView, 0, len(nodes))
	for _, n := range nodes {
		if !userNodeAllowed(u, n.ID) {
			continue
		}
		a, err := s.st.NodeAssets(n.ID)
		if err != nil {
			continue
		}
		out = append(out, &nodeAssetsView{
			NodeID:     n.ID,
			NodeName:   n.Name,
			Online:     s.h.Online(n.ID),
			AgentVer:   n.AgentVersion,
			TS:         a.TS,
			Bridges:    a.Bridges,
			Pools:      a.Pools,
			Ifaces:     a.Ifaces,
			PCIDevices: a.PCIDevices,
			USBDevices: a.USBDevices,
		})
	}
	return out, nil
}

// handleNetworks 返回全部节点的网桥清单（含挂载的虚拟机）。
func (s *Server) handleNetworks(w http.ResponseWriter, r *http.Request) {
	views, err := s.assetsViews(s.currentUser(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取网络失败: %v", err)
		return
	}
	writeOK(w, map[string]any{"nodes": views})
}

// handleStorage 返回全部节点的存储清单（本地目录 / LVM / NFS）。
func (s *Server) handleStorage(w http.ResponseWriter, r *http.Request) {
	views, err := s.assetsViews(s.currentUser(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取存储失败: %v", err)
		return
	}
	writeOK(w, map[string]any{"nodes": views})
}
