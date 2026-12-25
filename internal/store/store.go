// Package store 实现基于 SQLite 的持久化存储。
package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/zhbmath/vmworks/internal/idgen"
	"github.com/zhbmath/vmworks/internal/protocol"
)

// ErrNotFound 表示记录不存在。
var ErrNotFound = errors.New("记录不存在")

const schema = `
CREATE TABLE IF NOT EXISTS users (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	username      TEXT NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,
	role          TEXT NOT NULL DEFAULT 'admin',
	node_ids      TEXT NOT NULL DEFAULT '',
	created_at    INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
	id         TEXT PRIMARY KEY,
	user_id    INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL,
	ip         TEXT NOT NULL DEFAULT '',
	ua         TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS nodes (
	id            TEXT PRIMARY KEY,
	name          TEXT NOT NULL,
	token_hash    TEXT NOT NULL UNIQUE,
	hostname      TEXT NOT NULL DEFAULT '',
	os            TEXT NOT NULL DEFAULT '',
	arch          TEXT NOT NULL DEFAULT '',
	kernel        TEXT NOT NULL DEFAULT '',
	agent_version TEXT NOT NULL DEFAULT '',
	address       TEXT NOT NULL DEFAULT '',
	listen_addr   TEXT NOT NULL DEFAULT '',
	mode          TEXT NOT NULL DEFAULT 'dial',
	cpu           INTEGER NOT NULL DEFAULT 0,
	mem_mb        INTEGER NOT NULL DEFAULT 0,
	disk_gb       INTEGER NOT NULL DEFAULT 0,
	disk_free_gb  INTEGER NOT NULL DEFAULT 0,
	libvirt       INTEGER NOT NULL DEFAULT 0,
	kvm           INTEGER NOT NULL DEFAULT 0,
	hypervisor    TEXT NOT NULL DEFAULT '',
	status        TEXT NOT NULL DEFAULT 'pending',
	last_seen     INTEGER NOT NULL DEFAULT 0,
	created_at    INTEGER NOT NULL,
	updated_at    INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS vms (
	id           TEXT PRIMARY KEY,
	node_id      TEXT NOT NULL,
	name         TEXT NOT NULL,
	uuid         TEXT NOT NULL DEFAULT '',
	ext_id       TEXT NOT NULL DEFAULT '',
	state        TEXT NOT NULL DEFAULT '',
	vcpus        INTEGER NOT NULL DEFAULT 0,
	memory_mb    INTEGER NOT NULL DEFAULT 0,
	ip           TEXT NOT NULL DEFAULT '',
	vnc_port     INTEGER NOT NULL DEFAULT 0,
	os           TEXT NOT NULL DEFAULT '',
	autostart    INTEGER NOT NULL DEFAULT 0,
	template     INTEGER NOT NULL DEFAULT 0,
	ssh_user     TEXT NOT NULL DEFAULT '',
	ssh_port     INTEGER NOT NULL DEFAULT 0,
	rdp_port     INTEGER NOT NULL DEFAULT 0,
	spice_port   INTEGER NOT NULL DEFAULT 0,
	rustdesk_id  TEXT NOT NULL DEFAULT '',
	ssh_host     TEXT NOT NULL DEFAULT '',
	ssh_password TEXT NOT NULL DEFAULT '',
	vnc_user     TEXT NOT NULL DEFAULT '',
	vnc_host     TEXT NOT NULL DEFAULT '',
	vnc_password TEXT NOT NULL DEFAULT '',
	spice_host   TEXT NOT NULL DEFAULT '',
	spice_user   TEXT NOT NULL DEFAULT '',
	spice_password TEXT NOT NULL DEFAULT '',
	rdp_host     TEXT NOT NULL DEFAULT '',
	rdp_user     TEXT NOT NULL DEFAULT '',
	rdp_password TEXT NOT NULL DEFAULT '',
	rustdesk_host TEXT NOT NULL DEFAULT '',
	rustdesk_port INTEGER NOT NULL DEFAULT 0,
	rustdesk_password TEXT NOT NULL DEFAULT '',
	notes        TEXT NOT NULL DEFAULT '',
	qga          INTEGER NOT NULL DEFAULT 0,
	qga_running  INTEGER NOT NULL DEFAULT 0,
	disks        TEXT NOT NULL DEFAULT '',
	hostdevs     TEXT NOT NULL DEFAULT '',
	nics         TEXT NOT NULL DEFAULT '',
	created_at   INTEGER NOT NULL DEFAULT 0,
	updated_at   INTEGER NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_vms_node_name ON vms(node_id, name);

CREATE TABLE IF NOT EXISTS node_assets (
	node_id     TEXT PRIMARY KEY,
	ts          INTEGER NOT NULL,
	bridges     TEXT NOT NULL DEFAULT '[]',
	pools       TEXT NOT NULL DEFAULT '[]',
	ifaces      TEXT NOT NULL DEFAULT '[]',
	pci_devices TEXT NOT NULL DEFAULT '[]',
	usb_devices TEXT NOT NULL DEFAULT '[]'
);

CREATE TABLE IF NOT EXISTS events (
	id      INTEGER PRIMARY KEY AUTOINCREMENT,
	ts      INTEGER NOT NULL,
	level   TEXT NOT NULL DEFAULT 'info',
	kind    TEXT NOT NULL DEFAULT '',
	node_id TEXT NOT NULL DEFAULT '',
	vm_id   TEXT NOT NULL DEFAULT '',
	message TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_events_ts ON events(ts);

CREATE TABLE IF NOT EXISTS settings (
	key        TEXT PRIMARY KEY,
	value      TEXT NOT NULL DEFAULT '',
	updated_at INTEGER NOT NULL
);
`

// Store 是数据访问入口。
type Store struct {
	db   *sql.DB
	path string
}

// User 是控制台用户。
type User struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	Role         string `json:"role"`
	// NodeIDs 是授权访问的节点 ID（逗号分隔）；空表示全部节点。
	NodeIDs   string `json:"node_ids"`
	CreatedAt int64  `json:"created_at"`
}

// Node 是纳管的节点。
type Node struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	TokenHash    string `json:"-"`
	Hostname     string `json:"hostname"`
	OS           string `json:"os"`
	Arch         string `json:"arch"`
	Kernel       string `json:"kernel"`
	AgentVersion string `json:"agent_version"`
	Address      string `json:"address"`
	ListenAddr   string `json:"listen_addr"`
	Mode         string `json:"mode"`
	CPU          int    `json:"cpu"`
	MemMB        int64  `json:"mem_mb"`
	DiskGB       int64  `json:"disk_gb"`
	DiskFreeGB   int64  `json:"disk_free_gb"`
	Libvirt      bool   `json:"libvirt"`
	KVM          bool   `json:"kvm"`
	Hypervisor   string `json:"hypervisor"`
	Status       string `json:"status"`
	LastSeen     int64  `json:"last_seen"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
}

// VM 是虚拟机记录。
type VM struct {
	ID       string `json:"id"`
	NodeID   string `json:"node_id"`
	NodeName string `json:"node_name,omitempty"`
	Name     string `json:"name"`
	UUID     string `json:"uuid"`
	// ExtID 是平台侧原生 ID（PVE 为 vmid），用于下发 qm 等平台命令。
	ExtID      string `json:"ext_id,omitempty"`
	State      string `json:"state"`
	VCPUs      int    `json:"vcpus"`
	MemoryMB   int64  `json:"memory_mb"`
	IP         string `json:"ip"`
	VNCPort    int    `json:"vnc_port"`
	OS         string `json:"os"`
	Autostart  bool   `json:"autostart"`
	Template   bool   `json:"template"`
	SSHUser    string `json:"ssh_user"`
	SSHPort    int    `json:"ssh_port"`
	RDPPort    int    `json:"rdp_port"`
	SpicePort  int    `json:"spice_port"`
	RustdeskID string `json:"rustdesk_id"`
	// 以下为手工连接参数，agent 上报不会覆盖
	SSHHost      string             `json:"ssh_host"`
	SSHPass      string             `json:"ssh_password"`
	VNCUser      string             `json:"vnc_user"`
	VNCHost      string             `json:"vnc_host"`
	VNCPass      string             `json:"vnc_password"`
	SpiceUser    string             `json:"spice_user"`
	SpiceHost    string             `json:"spice_host"`
	SpicePass    string             `json:"spice_password"`
	RDPHost      string             `json:"rdp_host"`
	RDPUser      string             `json:"rdp_user"`
	RDPPass      string             `json:"rdp_password"`
	RustdeskHost string             `json:"rustdesk_host"`
	RustdeskPort int                `json:"rustdesk_port"`
	RustdeskPass string             `json:"rustdesk_password"`
	QGA          bool               `json:"qga"`
	QGARunning   bool               `json:"qga_running"`
	QGAVersion   string             `json:"qga_version"`
	// Owner 是绑定到这台虚机的终端用户（手工分配，agent 上报不会覆盖），空表示未分配。
	Owner        string             `json:"owner"`
	Disks        []string           `json:"disks"`
	HostDevs     []protocol.HostDev `json:"hostdevs"`
	NICs         []protocol.NIC     `json:"nics"`
	Notes        string             `json:"notes"`
	// CreatedAt 是首次发现该虚机的时间（秒），用于「按加入时间」排序。
	CreatedAt int64 `json:"created_at"`
	UpdatedAt int64 `json:"updated_at"`
}

// Event 是操作与状态事件。
type Event struct {
	ID      int64  `json:"id"`
	TS      int64  `json:"ts"`
	Level   string `json:"level"`
	Kind    string `json:"kind"`
	NodeID  string `json:"node_id"`
	VMID    string `json:"vm_id"`
	Message string `json:"message"`
}

// Stats 是总览统计。
type Stats struct {
	NodesTotal  int `json:"nodes_total"`
	NodesOnline int `json:"nodes_online"`
	VMsTotal    int `json:"vms_total"`
	VMsRunning  int `json:"vms_running"`
}

// Open 打开（必要时创建）数据库文件。
func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("创建数据目录失败: %w", err)
		}
	}
	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetConnMaxLifetime(0)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化表结构失败: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("升级表结构失败: %w", err)
	}
	return &Store{db: db, path: path}, nil
}

// migrate 为老版本数据库补齐新增列（SQLite 没有 IF NOT EXISTS 列语法）。
func migrate(db *sql.DB) error {
	cols := []struct{ name, typ string }{
		{"ext_id", "TEXT NOT NULL DEFAULT ''"},
		{"ssh_host", "TEXT NOT NULL DEFAULT ''"},
		{"ssh_password", "TEXT NOT NULL DEFAULT ''"},
		{"vnc_user", "TEXT NOT NULL DEFAULT ''"},
		{"vnc_host", "TEXT NOT NULL DEFAULT ''"},
		{"vnc_password", "TEXT NOT NULL DEFAULT ''"},
		{"spice_host", "TEXT NOT NULL DEFAULT ''"},
		{"spice_user", "TEXT NOT NULL DEFAULT ''"},
		{"spice_password", "TEXT NOT NULL DEFAULT ''"},
		{"rdp_host", "TEXT NOT NULL DEFAULT ''"},
		{"rdp_user", "TEXT NOT NULL DEFAULT ''"},
		{"rdp_password", "TEXT NOT NULL DEFAULT ''"},
		{"rustdesk_host", "TEXT NOT NULL DEFAULT ''"},
		{"rustdesk_port", "INTEGER NOT NULL DEFAULT 0"},
		{"rustdesk_password", "TEXT NOT NULL DEFAULT ''"},
		{"qga", "INTEGER NOT NULL DEFAULT 0"},
		{"qga_running", "INTEGER NOT NULL DEFAULT 0"},
		{"disks", "TEXT NOT NULL DEFAULT ''"},
		{"hostdevs", "TEXT NOT NULL DEFAULT ''"},
		{"nics", "TEXT NOT NULL DEFAULT ''"},
		{"template", "INTEGER NOT NULL DEFAULT 0"},
		{"created_at", "INTEGER NOT NULL DEFAULT 0"},
		// owner 是绑定的终端用户（手工分配），qga_version 是 guest 内 qemu-guest-agent 版本
		{"owner", "TEXT NOT NULL DEFAULT ''"},
		{"qga_version", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, c := range cols {
		if _, err := db.Exec(`ALTER TABLE vms ADD COLUMN ` + c.name + ` ` + c.typ); err != nil &&
			!strings.Contains(err.Error(), "duplicate column name") {
			return err
		}
	}
	// 老库没有记录加入时间，用最近更新时间兜底，便于「按加入时间」排序
	if _, err := db.Exec(`UPDATE vms SET created_at=updated_at WHERE created_at=0`); err != nil {
		return err
	}
	// node_assets 是 v0.3.1 之后新增的表，老库需要补列
	assetCols := []struct{ name, typ string }{
		{"ifaces", "TEXT NOT NULL DEFAULT '[]'"},
		{"pci_devices", "TEXT NOT NULL DEFAULT '[]'"},
		{"usb_devices", "TEXT NOT NULL DEFAULT '[]'"},
	}
	for _, c := range assetCols {
		if _, err := db.Exec(`ALTER TABLE node_assets ADD COLUMN ` + c.name + ` ` + c.typ); err != nil &&
			!strings.Contains(err.Error(), "duplicate column name") {
			return err
		}
	}
	// users 表：支持给普通用户配置可访问的节点范围
	if _, err := db.Exec(`ALTER TABLE users ADD COLUMN node_ids TEXT NOT NULL DEFAULT ''`); err != nil &&
		!strings.Contains(err.Error(), "duplicate column name") {
		return err
	}
	return nil
}

// Path 返回数据库文件路径。
func (s *Store) Path() string { return s.path }

// Close 关闭数据库。
func (s *Store) Close() error { return s.db.Close() }

func now() int64 { return time.Now().Unix() }

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// VMID 依据节点与虚拟机名生成稳定 ID。
func VMID(nodeID, name string) string {
	sum := sha256.Sum256([]byte(nodeID + "|" + name))
	return hex.EncodeToString(sum[:8])
}

/* ---------------- 用户与会话 ---------------- */

// CountUsers 返回用户数量。
func (s *Store) CountUsers() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// CreateUser 创建用户（不限制节点）。
func (s *Store) CreateUser(username, passwordHash, role string) (*User, error) {
	return s.CreateUserScoped(username, passwordHash, role, "")
}

// CreateUserScoped 创建用户并指定可访问节点（nodeIDs 逗号分隔，空表示全部）。
func (s *Store) CreateUserScoped(username, passwordHash, role, nodeIDs string) (*User, error) {
	ts := now()
	res, err := s.db.Exec(`INSERT INTO users(username,password_hash,role,node_ids,created_at) VALUES(?,?,?,?,?)`,
		username, passwordHash, role, nodeIDs, ts)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &User{ID: id, Username: username, PasswordHash: passwordHash, Role: role, NodeIDs: nodeIDs, CreatedAt: ts}, nil
}

// ListUsers 返回全部用户。
func (s *Store) ListUsers() ([]*User, error) {
	rows, err := s.db.Query(`SELECT id,username,password_hash,role,node_ids,created_at FROM users ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*User, 0, 8)
	for rows.Next() {
		u := &User{}
		if err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.NodeIDs, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UpdateUser 更新用户的角色 / 节点范围；passwordHash 非空时同时重置密码。
func (s *Store) UpdateUser(id int64, role, nodeIDs, passwordHash string) error {
	if passwordHash != "" {
		_, err := s.db.Exec(`UPDATE users SET role=?,node_ids=?,password_hash=? WHERE id=?`, role, nodeIDs, passwordHash, id)
		return err
	}
	_, err := s.db.Exec(`UPDATE users SET role=?,node_ids=? WHERE id=?`, role, nodeIDs, id)
	return err
}

// DeleteUser 删除用户并清理其会话。
func (s *Store) DeleteUser(id int64) error {
	if _, err := s.db.Exec(`DELETE FROM users WHERE id=?`, id); err != nil {
		return err
	}
	return s.DeleteUserSessions(id)
}

// CountAdmins 返回管理员数量，用于避免删掉最后一个管理员。
func (s *Store) CountAdmins() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE role='admin'`).Scan(&n)
	return n, err
}

// UserByUsername 按用户名查询。
func (s *Store) UserByUsername(username string) (*User, error) {
	u := &User{}
	err := s.db.QueryRow(`SELECT id,username,password_hash,role,node_ids,created_at FROM users WHERE username=?`, username).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.NodeIDs, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// UserByID 按 ID 查询用户。
func (s *Store) UserByID(id int64) (*User, error) {
	u := &User{}
	err := s.db.QueryRow(`SELECT id,username,password_hash,role,node_ids,created_at FROM users WHERE id=?`, id).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.NodeIDs, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// UpdatePassword 更新口令哈希。
func (s *Store) UpdatePassword(userID int64, passwordHash string) error {
	_, err := s.db.Exec(`UPDATE users SET password_hash=? WHERE id=?`, passwordHash, userID)
	return err
}

// CreateSession 创建会话并返回会话 ID。
func (s *Store) CreateSession(userID int64, ttl time.Duration, ip, ua string) (string, error) {
	sid := idgen.Hex(32)
	ts := now()
	_, err := s.db.Exec(`INSERT INTO sessions(id,user_id,created_at,expires_at,ip,ua) VALUES(?,?,?,?,?,?)`,
		sid, userID, ts, ts+int64(ttl.Seconds()), ip, ua)
	return sid, err
}

// SessionUser 依据会话 ID 返回用户。
func (s *Store) SessionUser(sid string) (*User, error) {
	if sid == "" {
		return nil, ErrNotFound
	}
	u := &User{}
	err := s.db.QueryRow(`SELECT u.id,u.username,u.password_hash,u.role,u.node_ids,u.created_at
		FROM sessions s JOIN users u ON u.id=s.user_id
		WHERE s.id=? AND s.expires_at>?`, sid, now()).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.NodeIDs, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// DeleteSession 删除会话。
func (s *Store) DeleteSession(sid string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE id=?`, sid)
	return err
}

// DeleteUserSessions 删除某用户的全部会话。
func (s *Store) DeleteUserSessions(userID int64) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE user_id=?`, userID)
	return err
}

// PurgeExpiredSessions 清理过期会话。
func (s *Store) PurgeExpiredSessions() error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE expires_at<?`, now())
	return err
}

/* ---------------- 节点 ---------------- */

// CreateNode 创建节点并返回一次性明文接入令牌。
func (s *Store) CreateNode(name, mode, listenAddr string) (*Node, string, error) {
	if mode == "" {
		mode = "dial"
	}
	id := idgen.ShortID(12)
	token := idgen.Hex(24)
	ts := now()
	_, err := s.db.Exec(`INSERT INTO nodes(id,name,token_hash,listen_addr,mode,status,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?)`, id, name, hashToken(token), listenAddr, mode, "pending", ts, ts)
	if err != nil {
		return nil, "", err
	}
	n, err := s.GetNode(id)
	return n, token, err
}

const nodeColumns = `id,name,token_hash,hostname,os,arch,kernel,agent_version,address,listen_addr,mode,
	cpu,mem_mb,disk_gb,disk_free_gb,libvirt,kvm,hypervisor,status,last_seen,created_at,updated_at`

func scanNode(sc interface{ Scan(...any) error }) (*Node, error) {
	n := &Node{}
	var libvirt, kvm int
	err := sc.Scan(&n.ID, &n.Name, &n.TokenHash, &n.Hostname, &n.OS, &n.Arch, &n.Kernel,
		&n.AgentVersion, &n.Address, &n.ListenAddr, &n.Mode, &n.CPU, &n.MemMB, &n.DiskGB,
		&n.DiskFreeGB, &libvirt, &kvm, &n.Hypervisor, &n.Status, &n.LastSeen, &n.CreatedAt, &n.UpdatedAt)
	if err != nil {
		return nil, err
	}
	n.Libvirt = libvirt != 0
	n.KVM = kvm != 0
	return n, nil
}

// GetNode 按 ID 查询节点。
func (s *Store) GetNode(id string) (*Node, error) {
	n, err := scanNode(s.db.QueryRow(`SELECT `+nodeColumns+` FROM nodes WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return n, err
}

// NodeByToken 按接入令牌查询节点。
func (s *Store) NodeByToken(token string) (*Node, error) {
	if token == "" {
		return nil, ErrNotFound
	}
	n, err := scanNode(s.db.QueryRow(`SELECT `+nodeColumns+` FROM nodes WHERE token_hash=?`, hashToken(token)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return n, err
}

// ListNode 返回全部节点。
func (s *Store) ListNode() ([]*Node, error) {
	rows, err := s.db.Query(`SELECT ` + nodeColumns + ` FROM nodes ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*Node, 0, 16)
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// UpdateNodeHost 更新节点的硬件与 agent 信息。hypervisor 为空时保留原值。
func (s *Store) UpdateNodeHost(id string, h protocol.HostInfo, hypervisor string) error {
	_, err := s.db.Exec(`UPDATE nodes SET hostname=?,os=?,arch=?,kernel=?,agent_version=?,
		cpu=?,mem_mb=?,disk_gb=?,disk_free_gb=?,libvirt=?,kvm=?,
		hypervisor=CASE WHEN ?<>'' THEN ? ELSE hypervisor END, updated_at=?
		WHERE id=?`,
		h.Hostname, h.OS, h.Arch, h.Kernel, h.AgentVersion,
		h.CPUCores, h.MemTotalMB, h.DiskTotalGB, h.DiskFreeGB,
		boolInt(h.Libvirt), boolInt(h.KVM), hypervisor, hypervisor, now(), id)
	return err
}

// UpdateNodeStatus 更新节点在线状态。
func (s *Store) UpdateNodeStatus(id, status string, lastSeen int64) error {
	_, err := s.db.Exec(`UPDATE nodes SET status=?,last_seen=?,updated_at=? WHERE id=?`, status, lastSeen, now(), id)
	return err
}

// TouchNode 更新心跳时间。
func (s *Store) TouchNode(id string, lastSeen int64, diskFreeGB int64) error {
	_, err := s.db.Exec(`UPDATE nodes SET last_seen=?,disk_free_gb=CASE WHEN ?>0 THEN ? ELSE disk_free_gb END,updated_at=? WHERE id=?`,
		lastSeen, diskFreeGB, diskFreeGB, now(), id)
	return err
}

// UpdateNodeSettings 更新可编辑的节点配置。
func (s *Store) UpdateNodeSettings(id, name, listenAddr, mode string) error {
	if mode == "" {
		mode = "dial"
	}
	_, err := s.db.Exec(`UPDATE nodes SET name=?,listen_addr=?,mode=?,updated_at=? WHERE id=?`,
		name, listenAddr, mode, now(), id)
	return err
}

// UpdateNodeAddress 记录 agent 的来源地址。
func (s *Store) UpdateNodeAddress(id, address string) error {
	_, err := s.db.Exec(`UPDATE nodes SET address=?,updated_at=? WHERE id=?`, address, now(), id)
	return err
}

// DeleteNode 删除节点及其虚拟机。
func (s *Store) DeleteNode(id string) error {
	if _, err := s.db.Exec(`DELETE FROM vms WHERE node_id=?`, id); err != nil {
		return err
	}
	if _, err := s.db.Exec(`DELETE FROM node_assets WHERE node_id=?`, id); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM nodes WHERE id=?`, id)
	return err
}

// MarkOffline 把超过阈值的在线节点标记为离线，返回受影响数量。
func (s *Store) MarkOffline(before int64) (int64, error) {
	res, err := s.db.Exec(`UPDATE nodes SET status='offline',updated_at=? WHERE status='online' AND last_seen<?`, now(), before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

/* ---------------- 虚拟机 ---------------- */

const vmColumns = `id,node_id,name,uuid,ext_id,state,vcpus,memory_mb,ip,vnc_port,os,autostart,template,
	ssh_user,ssh_port,rdp_port,spice_port,rustdesk_id,
	ssh_host,ssh_password,vnc_user,vnc_host,vnc_password,spice_user,spice_host,spice_password,
	rdp_host,rdp_user,rdp_password,rustdesk_host,rustdesk_port,rustdesk_password,
	qga,qga_running,qga_version,owner,disks,hostdevs,nics,notes,created_at,updated_at`

func scanVM(sc interface{ Scan(...any) error }) (*VM, error) {
	v := &VM{}
	var autostart, template, qga, qgaRunning int
	var disks, hostdevs, nics string
	err := sc.Scan(&v.ID, &v.NodeID, &v.Name, &v.UUID, &v.ExtID, &v.State, &v.VCPUs, &v.MemoryMB, &v.IP,
		&v.VNCPort, &v.OS, &autostart, &template, &v.SSHUser, &v.SSHPort, &v.RDPPort, &v.SpicePort,
		&v.RustdeskID, &v.SSHHost, &v.SSHPass, &v.VNCUser, &v.VNCHost, &v.VNCPass,
		&v.SpiceUser, &v.SpiceHost, &v.SpicePass,
		&v.RDPHost, &v.RDPUser, &v.RDPPass, &v.RustdeskHost, &v.RustdeskPort, &v.RustdeskPass,
		&qga, &qgaRunning, &v.QGAVersion, &v.Owner, &disks, &hostdevs, &nics, &v.Notes, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		return nil, err
	}
	v.Autostart = autostart != 0
	v.Template = template != 0
	v.QGA = qga != 0
	v.QGARunning = qgaRunning != 0
	v.Disks = decodeStrings(disks)
	v.HostDevs = decodeHostDevs(hostdevs)
	v.NICs = decodeNICs(nics)
	return v, nil
}

// UpsertVMs 同步节点上报的虚拟机清单，并删除已消失的记录。
func (s *Store) UpsertVMs(nodeID string, vms []protocol.VM) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	ts := now()
	keep := make(map[string]bool, len(vms))
	for _, v := range vms {
		id := VMID(nodeID, v.Name)
		keep[id] = true
		_, err := tx.Exec(`INSERT INTO vms(id,node_id,name,uuid,ext_id,state,vcpus,memory_mb,ip,vnc_port,os,autostart,template,qga,qga_running,qga_version,disks,hostdevs,nics,created_at,updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET
				uuid=excluded.uuid, ext_id=excluded.ext_id, state=excluded.state, vcpus=excluded.vcpus,
				memory_mb=excluded.memory_mb,
				ip=CASE WHEN excluded.ip<>'' THEN excluded.ip ELSE vms.ip END,
				-- VNC 端口：agent 只在用户未手工指定时填充
				vnc_port=CASE WHEN vms.vnc_port=0 THEN excluded.vnc_port ELSE vms.vnc_port END,
				-- OS：仅在用户未填写时用 agent 探测到（qga osinfo）的值，避免覆盖手工配置
				os=CASE WHEN vms.os='' THEN excluded.os ELSE vms.os END,
				autostart=excluded.autostart, template=excluded.template,
				qga=excluded.qga, qga_running=excluded.qga_running,
				-- qga 版本：虚机停机时采集不到，保留上一次的值
				qga_version=CASE WHEN excluded.qga_version<>'' THEN excluded.qga_version ELSE vms.qga_version END,
				disks=excluded.disks, hostdevs=excluded.hostdevs, nics=excluded.nics,
				updated_at=excluded.updated_at`,
			id, nodeID, v.Name, v.UUID, v.ExtID, v.State, v.VCPUs, v.MemoryMB, v.IP, v.VNCPort, v.OS,
			boolInt(v.Autostart), boolInt(v.Template), boolInt(v.QGA), boolInt(v.QGARunning), v.QGAVersion,
			encodeStrings(v.Disks), encodeHostDevs(v.HostDevs), encodeNICs(v.NICs), ts, ts)
		if err != nil {
			return err
		}
	}

	rows, err := tx.Query(`SELECT id FROM vms WHERE node_id=?`, nodeID)
	if err != nil {
		return err
	}
	var stale []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		if !keep[id] {
			stale = append(stale, id)
		}
	}
	rows.Close()
	for _, id := range stale {
		if _, err := tx.Exec(`DELETE FROM vms WHERE id=?`, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListVMs 列出虚拟机；nodeID 为空表示全部。
func (s *Store) ListVMs(nodeID string) ([]*VM, error) {
	q := `SELECT ` + vmColumns + ` FROM vms`
	var args []any
	if nodeID != "" {
		q += ` WHERE node_id=?`
		args = append(args, nodeID)
	}
	q += ` ORDER BY node_id ASC, name ASC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*VM, 0, 32)
	for rows.Next() {
		v, err := scanVM(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// GetVM 按 ID 查询虚拟机。
func (s *Store) GetVM(id string) (*VM, error) {
	v, err := scanVM(s.db.QueryRow(`SELECT `+vmColumns+` FROM vms WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return v, err
}

// VMConnPatch 描述可编辑的连接参数。
type VMConnPatch struct {
	IP         *string `json:"ip"`
	OS         *string `json:"os"`
	SSHUser    *string `json:"ssh_user"`
	SSHPort    *int    `json:"ssh_port"`
	RDPPort    *int    `json:"rdp_port"`
	SpicePort  *int    `json:"spice_port"`
	RustdeskID *string `json:"rustdesk_id"`
	Notes      *string `json:"notes"`
	// Owner 是绑定的终端用户（为将来的终端/客户端管理预留），传空字符串表示解除绑定。
	Owner *string `json:"owner"`

	SSHHost      *string `json:"ssh_host"`
	SSHPass      *string `json:"ssh_password"`
	VNCUser      *string `json:"vnc_user"`
	VNCHost      *string `json:"vnc_host"`
	VNCPort      *int    `json:"vnc_port"`
	VNCPass      *string `json:"vnc_password"`
	SpiceUser    *string `json:"spice_user"`
	SpiceHost    *string `json:"spice_host"`
	SpicePass    *string `json:"spice_password"`
	RDPHost      *string `json:"rdp_host"`
	RDPUser      *string `json:"rdp_user"`
	RDPPass      *string `json:"rdp_password"`
	RustdeskHost *string `json:"rustdesk_host"`
	RustdeskPort *int    `json:"rustdesk_port"`
	RustdeskPass *string `json:"rustdesk_password"`
}

// UpdateVMConn 更新虚拟机连接参数。
// SetVMQGARunning 记录 guest 内 qemu-guest-agent 是否真的在运行（guest-ping 通）。
func (s *Store) SetVMQGARunning(id string, running bool) error {
	_, err := s.db.Exec(`UPDATE vms SET qga_running=? WHERE id=?`, boolInt(running), id)
	return err
}

func (s *Store) UpdateVMConn(id string, p VMConnPatch) (*VM, error) {
	cur, err := s.GetVM(id)
	if err != nil {
		return nil, err
	}
	if p.IP != nil {
		cur.IP = strings.TrimSpace(*p.IP)
	}
	if p.OS != nil {
		cur.OS = *p.OS
	}
	if p.SSHUser != nil {
		cur.SSHUser = *p.SSHUser
	}
	if p.SSHPort != nil {
		cur.SSHPort = *p.SSHPort
	}
	if p.RDPPort != nil {
		cur.RDPPort = *p.RDPPort
	}
	if p.SpicePort != nil {
		cur.SpicePort = *p.SpicePort
	}
	if p.RustdeskID != nil {
		cur.RustdeskID = *p.RustdeskID
	}
	if p.Notes != nil {
		cur.Notes = *p.Notes
	}
	if p.Owner != nil {
		cur.Owner = strings.TrimSpace(*p.Owner)
	}
	if p.SSHHost != nil {
		cur.SSHHost = strings.TrimSpace(*p.SSHHost)
	}
	if p.SSHPass != nil {
		cur.SSHPass = *p.SSHPass
	}
	if p.VNCUser != nil {
		cur.VNCUser = strings.TrimSpace(*p.VNCUser)
	}
	if p.VNCHost != nil {
		cur.VNCHost = strings.TrimSpace(*p.VNCHost)
	}
	if p.VNCPort != nil {
		cur.VNCPort = *p.VNCPort
	}
	if p.VNCPass != nil {
		cur.VNCPass = *p.VNCPass
	}
	if p.SpiceUser != nil {
		cur.SpiceUser = strings.TrimSpace(*p.SpiceUser)
	}
	if p.SpiceHost != nil {
		cur.SpiceHost = strings.TrimSpace(*p.SpiceHost)
	}
	if p.SpicePass != nil {
		cur.SpicePass = *p.SpicePass
	}
	if p.RDPHost != nil {
		cur.RDPHost = strings.TrimSpace(*p.RDPHost)
	}
	if p.RDPUser != nil {
		cur.RDPUser = *p.RDPUser
	}
	if p.RDPPass != nil {
		cur.RDPPass = *p.RDPPass
	}
	if p.RustdeskHost != nil {
		cur.RustdeskHost = strings.TrimSpace(*p.RustdeskHost)
	}
	if p.RustdeskPort != nil {
		cur.RustdeskPort = *p.RustdeskPort
	}
	if p.RustdeskPass != nil {
		cur.RustdeskPass = *p.RustdeskPass
	}
	_, err = s.db.Exec(`UPDATE vms SET ip=?,os=?,ssh_user=?,ssh_port=?,rdp_port=?,spice_port=?,
		rustdesk_id=?,notes=?,owner=?,
		ssh_host=?,ssh_password=?,vnc_user=?,vnc_host=?,vnc_port=?,vnc_password=?,
		spice_user=?,spice_host=?,spice_password=?,rdp_host=?,rdp_user=?,rdp_password=?,
		rustdesk_host=?,rustdesk_port=?,rustdesk_password=?,updated_at=? WHERE id=?`,
		cur.IP, cur.OS, cur.SSHUser, cur.SSHPort, cur.RDPPort, cur.SpicePort,
		cur.RustdeskID, cur.Notes, cur.Owner,
		cur.SSHHost, cur.SSHPass, cur.VNCUser, cur.VNCHost, cur.VNCPort, cur.VNCPass,
		cur.SpiceUser, cur.SpiceHost, cur.SpicePass, cur.RDPHost, cur.RDPUser, cur.RDPPass,
		cur.RustdeskHost, cur.RustdeskPort, cur.RustdeskPass, now(), id)
	if err != nil {
		return nil, err
	}
	return s.GetVM(id)
}

/* ---------------- 节点资产（网桥 / 存储） ---------------- */

// NodeAssets 是节点上报的网桥、存储与可直通设备清单。
type NodeAssets struct {
	NodeID     string               `json:"node_id"`
	TS         int64                `json:"ts"`
	Bridges    []protocol.Bridge    `json:"bridges"`
	Pools      []protocol.Pool      `json:"pools"`
	Ifaces     []protocol.Iface     `json:"ifaces"`
	PCIDevices []protocol.PCIDevice `json:"pci_devices"`
	USBDevices []protocol.USBDevice `json:"usb_devices"`
}

// SetNodeAssets 保存节点上报的网桥、存储与可直通设备清单。
func (s *Store) SetNodeAssets(nodeID string, bridges []protocol.Bridge, pools []protocol.Pool, ifaces []protocol.Iface, pciDevs []protocol.PCIDevice, usbDevs []protocol.USBDevice) error {
	if bridges == nil {
		bridges = []protocol.Bridge{}
	}
	if pools == nil {
		pools = []protocol.Pool{}
	}
	if ifaces == nil {
		ifaces = []protocol.Iface{}
	}
	if pciDevs == nil {
		pciDevs = []protocol.PCIDevice{}
	}
	if usbDevs == nil {
		usbDevs = []protocol.USBDevice{}
	}
	bj, err := json.Marshal(bridges)
	if err != nil {
		return err
	}
	pj, err := json.Marshal(pools)
	if err != nil {
		return err
	}
	ij, err := json.Marshal(ifaces)
	if err != nil {
		return err
	}
	pcj, err := json.Marshal(pciDevs)
	if err != nil {
		return err
	}
	usj, err := json.Marshal(usbDevs)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO node_assets(node_id,ts,bridges,pools,ifaces,pci_devices,usb_devices) VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(node_id) DO UPDATE SET ts=excluded.ts,bridges=excluded.bridges,
			pools=excluded.pools,ifaces=excluded.ifaces,
			pci_devices=excluded.pci_devices,usb_devices=excluded.usb_devices`,
		nodeID, now(), string(bj), string(pj), string(ij), string(pcj), string(usj))
	return err
}

// NodeAssets 返回节点最近上报的网桥、存储与可直通设备清单。
func (s *Store) NodeAssets(nodeID string) (*NodeAssets, error) {
	a := &NodeAssets{
		NodeID: nodeID, Bridges: []protocol.Bridge{}, Pools: []protocol.Pool{}, Ifaces: []protocol.Iface{},
		PCIDevices: []protocol.PCIDevice{}, USBDevices: []protocol.USBDevice{},
	}
	var bridges, pools, ifaces, pciDevs, usbDevs string
	err := s.db.QueryRow(`SELECT ts,bridges,pools,ifaces,pci_devices,usb_devices FROM node_assets WHERE node_id=?`, nodeID).
		Scan(&a.TS, &bridges, &pools, &ifaces, &pciDevs, &usbDevs)
	if errors.Is(err, sql.ErrNoRows) {
		return a, nil
	}
	if err != nil {
		return a, err
	}
	_ = json.Unmarshal([]byte(bridges), &a.Bridges)
	_ = json.Unmarshal([]byte(pools), &a.Pools)
	_ = json.Unmarshal([]byte(ifaces), &a.Ifaces)
	_ = json.Unmarshal([]byte(pciDevs), &a.PCIDevices)
	_ = json.Unmarshal([]byte(usbDevs), &a.USBDevices)
	if a.Bridges == nil {
		a.Bridges = []protocol.Bridge{}
	}
	if a.Pools == nil {
		a.Pools = []protocol.Pool{}
	}
	if a.Ifaces == nil {
		a.Ifaces = []protocol.Iface{}
	}
	if a.PCIDevices == nil {
		a.PCIDevices = []protocol.PCIDevice{}
	}
	if a.USBDevices == nil {
		a.USBDevices = []protocol.USBDevice{}
	}
	return a, nil
}

// DeleteVMRecord 删除虚拟机记录。
func (s *Store) DeleteVMRecord(id string) error {
	_, err := s.db.Exec(`DELETE FROM vms WHERE id=?`, id)
	return err
}

/* ---------------- 键值设置 ---------------- */

// GetSetting 读取一项键值设置；不存在时返回空字符串。
func (s *Store) GetSetting(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return v, nil
}

// SetSetting 写入一项键值设置（存在则更新）。
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key,value,updated_at) VALUES(?,?,?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, value, now())
	return err
}

/* ---------------- 事件与统计 ---------------- */

// AddEvent 记录一条事件。
func (s *Store) AddEvent(level, kind, nodeID, vmID, message string) {
	_, _ = s.db.Exec(`INSERT INTO events(ts,level,kind,node_id,vm_id,message) VALUES(?,?,?,?,?,?)`,
		now(), level, kind, nodeID, vmID, message)
}

// ListEvents 返回最新事件。
func (s *Store) ListEvents(limit int) ([]*Event, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT id,ts,level,kind,node_id,vm_id,message FROM events ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*Event, 0, limit)
	for rows.Next() {
		e := &Event{}
		if err := rows.Scan(&e.ID, &e.TS, &e.Level, &e.Kind, &e.NodeID, &e.VMID, &e.Message); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Stats 返回总览统计。
func (s *Store) Stats() (*Stats, error) {
	st := &Stats{}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM nodes`).Scan(&st.NodesTotal); err != nil {
		return nil, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM nodes WHERE status='online'`).Scan(&st.NodesOnline); err != nil {
		return nil, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM vms`).Scan(&st.VMsTotal); err != nil {
		return nil, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM vms WHERE state='running'`).Scan(&st.VMsRunning); err != nil {
		return nil, err
	}
	return st, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// encodeStrings 把字符串切片编码成 JSON 文本存库。
func encodeStrings(v []string) string {
	if len(v) == 0 {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// decodeStrings 解析库里存的 JSON 字符串数组。
func decodeStrings(s string) []string {
	if strings.TrimSpace(s) == "" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

// encodeHostDevs 把直通设备序列化为 JSON。
func encodeHostDevs(v []protocol.HostDev) string {
	if len(v) == 0 {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// decodeHostDevs 解析库里存的直通设备 JSON。
func decodeHostDevs(s string) []protocol.HostDev {
	if strings.TrimSpace(s) == "" {
		return []protocol.HostDev{}
	}
	var out []protocol.HostDev
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return []protocol.HostDev{}
	}
	if out == nil {
		return []protocol.HostDev{}
	}
	return out
}

// encodeNICs 把网卡明细序列化为 JSON。
func encodeNICs(v []protocol.NIC) string {
	if len(v) == 0 {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// decodeNICs 解析库里存的网卡明细 JSON，老版本没有该字段时返回空列表。
func decodeNICs(s string) []protocol.NIC {
	if strings.TrimSpace(s) == "" {
		return []protocol.NIC{}
	}
	var out []protocol.NIC
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return []protocol.NIC{}
	}
	if out == nil {
		return []protocol.NIC{}
	}
	return out
}
