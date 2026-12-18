package server

import (
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/zhbmath/vmworks/internal/assets"
	"github.com/zhbmath/vmworks/internal/auth"
)

type loginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		writeErr(w, http.StatusBadRequest, "用户名和密码不能为空")
		return
	}
	u, err := s.st.UserByUsername(req.Username)
	if err != nil || !auth.CheckPassword(u.PasswordHash, req.Password) {
		time.Sleep(400 * time.Millisecond)
		s.st.AddEvent("warn", "auth.failed", "", "", "登录失败: "+req.Username)
		writeErr(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	sid, err := s.st.CreateSession(u.ID, s.cfg.SessionTTL, clientIP(r), r.UserAgent())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建会话失败: %v", err)
		return
	}
	auth.SetSessionCookie(w, sid, s.cfg.SessionTTL, r.TLS != nil)
	s.st.AddEvent("info", "auth.login", "", "", "登录成功: "+u.Username)
	writeOK(w, map[string]any{"user": u, "version": s.cfg.Version})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if sid := auth.SessionID(r); sid != "" {
		_ = s.st.DeleteSession(sid)
	}
	auth.ClearSessionCookie(w)
	writeOK(w, map[string]bool{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	writeOK(w, map[string]any{
		"user":           u,
		"version":        s.cfg.Version,
		"mcp_enabled":    s.cfg.MCPEnabled,
		"agents":         assets.AgentList(),
		"data_dir":       s.cfg.DataDir,
		"update":         s.updateStatus(),
		"update_enabled": s.cfg.Updater != nil,
	})
}

type passwordReq struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	var req passwordReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if len(req.NewPassword) < 8 {
		writeErr(w, http.StatusBadRequest, "新密码至少 8 位")
		return
	}
	if !auth.CheckPassword(u.PasswordHash, req.OldPassword) {
		writeErr(w, http.StatusForbidden, "原密码错误")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成口令哈希失败: %v", err)
		return
	}
	if err := s.st.UpdatePassword(u.ID, hash); err != nil {
		writeErr(w, http.StatusInternalServerError, "更新密码失败: %v", err)
		return
	}
	_ = s.st.DeleteUserSessions(u.ID)
	s.st.AddEvent("info", "auth.password", "", "", "修改了管理员密码")
	writeOK(w, map[string]bool{"ok": true})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
