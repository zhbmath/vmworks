package server

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/zhbmath/vmworks/internal/auth"
	"github.com/zhbmath/vmworks/internal/store"
)

// 角色：admin=全部权限，operator=可操作虚机与节点，viewer=只读。
const (
	roleAdmin    = "admin"
	roleOperator = "operator"
	roleViewer   = "viewer"
)

func validRole(role string) bool {
	switch role {
	case roleAdmin, roleOperator, roleViewer:
		return true
	}
	return false
}

func normalizeNodeIDs(ids []string) string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return strings.Join(out, ",")
}

// userNodeAllowed 判断用户是否被授权访问某个节点（node_ids 为空表示全部节点）。
func userNodeAllowed(u *store.User, nodeID string) bool {
	if u == nil || u.Role == roleAdmin || strings.TrimSpace(u.NodeIDs) == "" {
		return true
	}
	for _, id := range strings.Split(u.NodeIDs, ",") {
		if strings.TrimSpace(id) == nodeID {
			return true
		}
	}
	return false
}

// canWrite 判断用户是否具备写权限（viewer 只读）。
func canWrite(u *store.User) bool {
	return u != nil && u.Role != roleViewer
}

// requireAdmin 仅允许管理员访问。
func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if u := s.currentUser(r); u == nil || u.Role != roleAdmin {
			writeErr(w, http.StatusForbidden, "需要管理员权限")
			return
		}
		next(w, r)
	})
}

// requireWrite 拒绝只读账号的写操作。
func (s *Server) requireWrite(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if !canWrite(s.currentUser(r)) {
			writeErr(w, http.StatusForbidden, "当前账号为只读权限")
			return
		}
		next(w, r)
	})
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.st.ListUsers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取用户失败: %v", err)
		return
	}
	writeOK(w, map[string]any{"users": users, "me": s.currentUser(r).ID})
}

type createUserReq struct {
	Username string   `json:"username"`
	Password string   `json:"password"`
	Role     string   `json:"role"`
	NodeIDs  []string `json:"node_ids"`
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req createUserReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" {
		writeErr(w, http.StatusBadRequest, "用户名不能为空")
		return
	}
	if len(req.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "密码至少 8 位")
		return
	}
	if !validRole(req.Role) {
		writeErr(w, http.StatusBadRequest, "角色只能是 admin / operator / viewer")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成口令哈希失败: %v", err)
		return
	}
	u, err := s.st.CreateUserScoped(req.Username, hash, req.Role, normalizeNodeIDs(req.NodeIDs))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "创建用户失败（用户名可能已存在）: %v", err)
		return
	}
	s.st.AddEvent("info", "user.create", "", "", s.currentUser(r).Username+" 新建用户: "+u.Username)
	writeOK(w, map[string]any{"user": u})
}

type updateUserReq struct {
	Role     *string  `json:"role"`
	NodeIDs  []string `json:"node_ids"`
	Password string   `json:"password"`
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "用户 ID 不合法")
		return
	}
	target, err := s.st.UserByID(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	var req updateUserReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	role := target.Role
	if req.Role != nil {
		role = strings.TrimSpace(*req.Role)
		if !validRole(role) {
			writeErr(w, http.StatusBadRequest, "角色只能是 admin / operator / viewer")
			return
		}
	}
	// 不允许把最后一个管理员降级
	if target.Role == roleAdmin && role != roleAdmin {
		if n, err := s.st.CountAdmins(); err == nil && n <= 1 {
			writeErr(w, http.StatusBadRequest, "至少要保留一个管理员")
			return
		}
	}
	hash := ""
	if req.Password != "" {
		if len(req.Password) < 8 {
			writeErr(w, http.StatusBadRequest, "密码至少 8 位")
			return
		}
		hash, err = auth.HashPassword(req.Password)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "生成口令哈希失败: %v", err)
			return
		}
	}
	nodeIDs := normalizeNodeIDs(req.NodeIDs)
	if err := s.st.UpdateUser(id, role, nodeIDs, hash); err != nil {
		writeErr(w, http.StatusInternalServerError, "更新用户失败: %v", err)
		return
	}
	if hash != "" {
		_ = s.st.DeleteUserSessions(id)
	}
	s.st.AddEvent("info", "user.update", "", "", s.currentUser(r).Username+" 更新用户: "+target.Username)
	writeOK(w, map[string]bool{"ok": true})
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "用户 ID 不合法")
		return
	}
	me := s.currentUser(r)
	if me != nil && me.ID == id {
		writeErr(w, http.StatusBadRequest, "不能删除当前登录账号")
		return
	}
	target, err := s.st.UserByID(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	if target.Role == roleAdmin {
		if n, err := s.st.CountAdmins(); err == nil && n <= 1 {
			writeErr(w, http.StatusBadRequest, "至少要保留一个管理员")
			return
		}
	}
	if err := s.st.DeleteUser(id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除用户失败: %v", err)
		return
	}
	if me != nil {
		s.st.AddEvent("info", "user.delete", "", "", me.Username+" 删除用户: "+target.Username)
	}
	writeOK(w, map[string]bool{"ok": true})
}
