package store

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/zhbmath/vmworks/internal/protocol"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestUserAndSession(t *testing.T) {
	st := openTest(t)
	if n, err := st.CountUsers(); err != nil || n != 0 {
		t.Fatalf("初始用户数应为 0: %d %v", n, err)
	}
	u, err := st.CreateUser("admin", "hash", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UserByUsername("admin"); err != nil {
		t.Fatalf("应能按用户名查到用户: %v", err)
	}
	if _, err := st.UserByUsername("nobody"); err != ErrNotFound {
		t.Fatalf("不存在的用户应返回 ErrNotFound: %v", err)
	}
	sid, err := st.CreateSession(u.ID, time.Hour, "127.0.0.1", "test")
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.SessionUser(sid)
	if err != nil || got.ID != u.ID {
		t.Fatalf("会话解析失败: %v", err)
	}
	if err := st.DeleteSession(sid); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SessionUser(sid); err != ErrNotFound {
		t.Fatal("删除后会话应失效")
	}
}

func TestNodeTokenLookup(t *testing.T) {
	st := openTest(t)
	node, token, err := st.CreateNode("node-1", "dial", "")
	if err != nil {
		t.Fatal(err)
	}
	if token == "" {
		t.Fatal("令牌不应为空")
	}
	found, err := st.NodeByToken(token)
	if err != nil || found.ID != node.ID {
		t.Fatalf("按令牌查询节点失败: %v", err)
	}
	if _, err := st.NodeByToken("wrong-token"); err != ErrNotFound {
		t.Fatal("错误令牌应返回 ErrNotFound")
	}
	if node.Status != "pending" {
		t.Fatalf("新节点状态应为 pending: %s", node.Status)
	}
	if err := st.UpdateNodeStatus(node.ID, "online", 123); err != nil {
		t.Fatal(err)
	}
	n2, _ := st.GetNode(node.ID)
	if n2.Status != "online" || n2.LastSeen != 123 {
		t.Fatalf("状态更新失败: %+v", n2)
	}
}

func TestUpdateNodeHostKeepsHypervisor(t *testing.T) {
	st := openTest(t)
	node, _, _ := st.CreateNode("node-2", "dial", "")
	host := protocol.HostInfo{Hostname: "h1", OS: "linux", CPUCores: 8, MemTotalMB: 16384, Libvirt: true}
	if err := st.UpdateNodeHost(node.ID, host, "libvirt"); err != nil {
		t.Fatal(err)
	}
	// hello 阶段不携带 hypervisor，不应把已有值清空。
	if err := st.UpdateNodeHost(node.ID, host, ""); err != nil {
		t.Fatal(err)
	}
	got, _ := st.GetNode(node.ID)
	if got.Hypervisor != "libvirt" || got.CPU != 8 || !got.Libvirt {
		t.Fatalf("节点信息更新异常: %+v", got)
	}
}

func TestUpsertVMs(t *testing.T) {
	st := openTest(t)
	node, _, _ := st.CreateNode("node-3", "dial", "")
	vms := []protocol.VM{
		{Name: "vm-a", State: "running", VCPUs: 4, MemoryMB: 4096, IP: "10.0.0.5"},
		{Name: "vm-b", State: "shut off", VCPUs: 2, MemoryMB: 2048},
	}
	if err := st.UpsertVMs(node.ID, vms); err != nil {
		t.Fatal(err)
	}
	list, err := st.ListVMs(node.ID)
	if err != nil || len(list) != 2 {
		t.Fatalf("虚机数量应为 2: %d %v", len(list), err)
	}

	// 更新状态并标记用户自定义字段，随后再次同步不应覆盖连接参数。
	idA := VMID(node.ID, "vm-a")
	if _, err := st.UpdateVMConn(idA, VMConnPatch{SSHUser: strPtr("root"), SSHPort: intPtr(2222)}); err != nil {
		t.Fatal(err)
	}
	vms[0].State = "shut off"
	vms[0].IP = "10.0.0.6"
	if err := st.UpsertVMs(node.ID, vms[:1]); err != nil {
		t.Fatal(err)
	}
	list, _ = st.ListVMs(node.ID)
	if len(list) != 1 {
		t.Fatalf("消失的虚机应被删除，当前 %d", len(list))
	}
	if list[0].State != "shut off" || list[0].IP != "10.0.0.6" {
		t.Fatalf("同步字段未更新: %+v", list[0])
	}
	if list[0].SSHUser != "root" || list[0].SSHPort != 2222 {
		t.Fatalf("用户自定义连接参数被覆盖: %+v", list[0])
	}

	stats, err := st.Stats()
	if err != nil || stats.VMsTotal != 1 || stats.NodesTotal != 1 {
		t.Fatalf("统计异常: %+v %v", stats, err)
	}
}

func TestMarkOffline(t *testing.T) {
	st := openTest(t)
	node, _, _ := st.CreateNode("node-4", "dial", "")
	_ = st.UpdateNodeStatus(node.ID, "online", 100)
	n, err := st.MarkOffline(200)
	if err != nil || n != 1 {
		t.Fatalf("应标记 1 个节点离线: %d %v", n, err)
	}
	got, _ := st.GetNode(node.ID)
	if got.Status != "offline" {
		t.Fatalf("节点状态应为 offline: %s", got.Status)
	}
}

func TestEventsAndDeleteNode(t *testing.T) {
	st := openTest(t)
	node, _, _ := st.CreateNode("node-5", "dial", "")
	_ = st.UpsertVMs(node.ID, []protocol.VM{{Name: "vm-x"}})
	st.AddEvent("info", "test", node.ID, "", "hello")
	events, err := st.ListEvents(10)
	if err != nil || len(events) != 1 {
		t.Fatalf("事件数量异常: %d %v", len(events), err)
	}
	if err := st.DeleteNode(node.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetNode(node.ID); err != ErrNotFound {
		t.Fatal("节点应被删除")
	}
	if list, _ := st.ListVMs(node.ID); len(list) != 0 {
		t.Fatal("节点删除后其虚机记录也应删除")
	}
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

func TestSettings(t *testing.T) {
	st := openTest(t)
	if v, err := st.GetSetting("update_mode"); err != nil || v != "" {
		t.Fatalf("未写入时应返回空值: %q %v", v, err)
	}
	if err := st.SetSetting("update_mode", "weekly"); err != nil {
		t.Fatal(err)
	}
	if v, err := st.GetSetting("update_mode"); err != nil || v != "weekly" {
		t.Fatalf("应读回 weekly: %q %v", v, err)
	}
	if err := st.SetSetting("update_mode", "manual"); err != nil {
		t.Fatal(err)
	}
	if v, _ := st.GetSetting("update_mode"); v != "manual" {
		t.Fatalf("覆盖写入后应为 manual: %q", v)
	}
}
