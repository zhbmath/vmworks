package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/zhbmath/vmworks/internal/hostprep"
	"github.com/zhbmath/vmworks/internal/protocol"
)

// handleNodePrepare 检查或一键配置节点的虚拟化 / GPU 直通环境。
func (s *Server) handleNodePrepare(w http.ResponseWriter, r *http.Request) {
	nodeID := r.PathValue("id")
	node, err := s.st.GetNode(nodeID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "节点不存在")
		return
	}
	var req protocol.HostPrepareReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	c, ok := s.h.Get(nodeID)
	if !ok {
		writeErr(w, http.StatusConflict, "节点离线，无法执行环境检查")
		return
	}

	timeout := 150 * time.Second
	if req.Apply {
		timeout = 25 * time.Minute // 安装软件包、重建 initramfs 都可能较慢
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout+15*time.Second)
	defer cancel()

	frame, err := c.Call(ctx, protocol.TypeHostPrepare, req, timeout)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "执行失败: %v", err)
		return
	}
	var resp protocol.HostPrepareResp
	if err := frame.Decode(&resp); err != nil {
		writeErr(w, http.StatusBadGateway, "解析响应失败: %v", err)
		return
	}
	var rep hostprep.Report
	if err := json.Unmarshal(resp.Report, &rep); err != nil {
		writeErr(w, http.StatusBadGateway, "解析环境报告失败: %v", err)
		return
	}

	action := "环境检查"
	if req.Apply {
		action = "一键配置"
	}
	level := "info"
	if rep.Summary.Fail > 0 {
		level = "warn"
	}
	s.st.AddEvent(level, "node.prepare", nodeID, "",
		fmt.Sprintf("%s 对节点 %s 执行%s：通过 %d · 警告 %d · 失败 %d",
			s.clientName(r), node.Name, action, rep.Summary.OK, rep.Summary.Warn, rep.Summary.Fail))

	writeOK(w, map[string]any{"report": rep})
}
