package store

import (
	"path/filepath"
	"testing"
)

// 普通用户的角色与可访问节点范围需要能落库并更新。
func TestUserScopeCRUD(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "users.db"))
	if err != nil {
		t.Fatalf("打开库失败: %v", err)
	}
	defer st.Close()

	u, err := st.CreateUserScoped("ops", "hash1", "operator", "n1,n2")
	if err != nil {
		t.Fatalf("创建用户失败: %v", err)
	}
	got, err := st.UserByUsername("ops")
	if err != nil {
		t.Fatalf("查询用户失败: %v", err)
	}
	if got.Role != "operator" || got.NodeIDs != "n1,n2" {
		t.Fatalf("角色 / 节点范围未落库: %+v", got)
	}

	if err := st.UpdateUser(u.ID, "viewer", "n1", ""); err != nil {
		t.Fatalf("更新用户失败: %v", err)
	}
	got, _ = st.UserByID(u.ID)
	if got.Role != "viewer" || got.NodeIDs != "n1" {
		t.Fatalf("更新未生效: %+v", got)
	}
	if got.PasswordHash != "hash1" {
		t.Fatalf("未传新密码时不应改动密码: %q", got.PasswordHash)
	}

	if err := st.UpdateUser(u.ID, "viewer", "n1", "hash2"); err != nil {
		t.Fatalf("重置密码失败: %v", err)
	}
	got, _ = st.UserByID(u.ID)
	if got.PasswordHash != "hash2" {
		t.Fatalf("密码未更新: %q", got.PasswordHash)
	}

	users, err := st.ListUsers()
	if err != nil || len(users) != 1 {
		t.Fatalf("用户列表异常: %v %d", err, len(users))
	}

	if err := st.DeleteUser(u.ID); err != nil {
		t.Fatalf("删除用户失败: %v", err)
	}
	if _, err := st.UserByID(u.ID); err == nil {
		t.Fatal("删除后仍能查到用户")
	}
}
