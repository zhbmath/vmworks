package server

import (
	"net/http"

	"github.com/zhbmath/vmworks/internal/selfupdate"
)

// updateDisabled 是未启用自动升级时返回给控制台的状态。
func updateDisabled(version string) selfupdate.Status {
	return selfupdate.Status{Current: version, Mode: selfupdate.ModeManual}
}

// updateStatus 返回自动升级状态（未启用时给出占位值）。
func (s *Server) updateStatus() selfupdate.Status {
	if s.cfg.Updater == nil {
		return updateDisabled(s.cfg.Version)
	}
	return s.cfg.Updater.Status()
}

// handleUpdateStatus 查询自动升级状态。
func (s *Server) handleUpdateStatus(w http.ResponseWriter, _ *http.Request) {
	writeOK(w, map[string]any{"update": s.updateStatus(), "enabled": s.cfg.Updater != nil})
}

type updateCheckReq struct {
	Upgrade *bool `json:"upgrade"` // 缺省 true：发现新版本即下载升级；false 只查询最新版本
}

// handleUpdateCheck 立即检查一次（异步；前端轮询状态）。
func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Updater == nil {
		writeErr(w, http.StatusBadRequest, "自动升级未启用（服务端以 --auto-update=false 启动）")
		return
	}
	req := updateCheckReq{}
	_ = readJSON(r, &req) // 允许空 body
	upgrade := req.Upgrade == nil || *req.Upgrade
	s.cfg.Updater.CheckNow(upgrade)
	writeOK(w, map[string]any{"update": s.cfg.Updater.Status(), "enabled": true})
}

type updateModeReq struct {
	Mode string `json:"mode"`
}

// handleUpdateSettings 保存检查周期（每天 / 每周 / 手动）。
func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req updateModeReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	mode := selfupdate.NormalizeMode(req.Mode)
	if err := s.st.SetSetting("update_mode", mode); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存检查周期失败: %v", err)
		return
	}
	if s.cfg.Updater != nil {
		s.cfg.Updater.SetMode(mode)
	}
	label := map[string]string{
		selfupdate.ModeDaily:  "每天",
		selfupdate.ModeWeekly: "每周",
		selfupdate.ModeManual: "手动",
	}[mode]
	s.st.AddEvent("info", "server.update_mode", "", "", "自动检查更新周期改为："+label)
	writeOK(w, map[string]any{"update": s.updateStatus(), "enabled": s.cfg.Updater != nil})
}
