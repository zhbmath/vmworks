package store

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/zhbmath/vmworks/internal/protocol"
)

// 老版本的 node_assets 表没有 ifaces 列，打开旧库时必须自动补列，
// 否则保存清单会报 "table node_assets has no column named ifaces"。
func TestMigrateNodeAssetsIfaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	raw, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatalf("打开旧库失败: %v", err)
	}
	if _, err := raw.Exec(`CREATE TABLE node_assets (
		node_id  TEXT PRIMARY KEY,
		ts       INTEGER NOT NULL,
		bridges  TEXT NOT NULL DEFAULT '[]',
		pools    TEXT NOT NULL DEFAULT '[]'
	)`); err != nil {
		t.Fatalf("创建旧表失败: %v", err)
	}
	_ = raw.Close()

	st, err := Open(path)
	if err != nil {
		t.Fatalf("迁移旧库失败: %v", err)
	}
	defer st.Close()

	ifaces := []protocol.Iface{{Name: "br0", Kind: "bridge", State: "UP"}}
	if err := st.SetNodeAssets("n1", nil, nil, ifaces); err != nil {
		t.Fatalf("保存清单失败: %v", err)
	}
	a, err := st.NodeAssets("n1")
	if err != nil {
		t.Fatalf("读取清单失败: %v", err)
	}
	if len(a.Ifaces) != 1 || a.Ifaces[0].Name != "br0" {
		t.Fatalf("接口清单未落库: %+v", a.Ifaces)
	}
}

// 查询失败时也必须返回非 nil 结果，避免调用方解引用 panic。
func TestNodeAssetsNilSafe(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "empty.db"))
	if err != nil {
		t.Fatalf("打开库失败: %v", err)
	}
	defer st.Close()
	a, err := st.NodeAssets("not-exist")
	if err != nil {
		t.Fatalf("读取不存在节点应返回空结果: %v", err)
	}
	if a == nil || a.Bridges == nil || a.Pools == nil || a.Ifaces == nil {
		t.Fatalf("返回值应为已初始化的空结构: %+v", a)
	}
}
