// Package selfupdate 让服务端定期检查 GitHub Releases，发现新版本后自动替换自身并重启。
package selfupdate

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultAPI     = "https://api.github.com"
	defaultRepo    = "zhbmath/vmworks"
	minBinarySize  = 2 << 20 // 小于 2MB 视为异常
	checkUserAgent = "vmworks-selfupdate"

	// ModeDaily / ModeWeekly / ModeManual 是控制台可选的检查周期。
	ModeDaily  = "daily"
	ModeWeekly = "weekly"
	ModeManual = "manual"

	// startupDelay 是服务启动后的首个检查延迟，避免与启动、首次清单上报抢资源。
	startupDelay = 45 * time.Second
)

// Options 是自动升级参数。
type Options struct {
	Repo      string // GitHub 仓库，例如 zhbmath/vmworks
	Current   string // 当前版本，例如 v0.4.2
	Mode      string // 检查周期：daily / weekly / manual，默认 daily
	APIBase   string // 默认 https://api.github.com（测试可替换）
	Logger    *log.Logger
	OnUpgrade func(from, to string) // 替换成功、重启前回调
}

// Status 是自动升级的当前状态，供控制台展示。
type Status struct {
	Current     string `json:"current"`
	Latest      string `json:"latest"`
	Mode        string `json:"mode"`
	IntervalSec int64  `json:"interval_sec"` // 0 表示只在手动检查时执行
	LastCheckAt int64  `json:"last_check_at"`
	LastOK      bool   `json:"last_ok"`
	LastError   string `json:"last_error"`
	Available   bool   `json:"available"`
	Updating    bool   `json:"updating"`
	UpgradedTo  string `json:"upgraded_to"`
}

// NormalizeMode 归一化检查周期，非法值回落为每天。
func NormalizeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case ModeWeekly:
		return ModeWeekly
	case ModeManual:
		return ModeManual
	default:
		return ModeDaily
	}
}

// ModeInterval 返回某个检查周期对应的间隔；manual 返回 0（不自动检查）。
func ModeInterval(mode string) time.Duration {
	switch NormalizeMode(mode) {
	case ModeWeekly:
		return 7 * 24 * time.Hour
	case ModeManual:
		return 0
	default:
		return 24 * time.Hour
	}
}

// Manager 负责按周期检查 GitHub Releases 并自动升级，同时对外暴露状态与手动检查能力。
type Manager struct {
	opt Options

	mu         sync.Mutex
	mode       string
	lastCheck  int64
	lastOK     bool
	lastErr    string
	latest     string
	available  bool
	updating   bool
	upgradedTo string

	kick        chan bool     // 手动触发：true 允许下载升级，false 只查询版本
	modeChanged chan struct{} // 周期变更信号
}

// NewManager 创建自动升级管理器。
func NewManager(opt Options) *Manager {
	if opt.Repo == "" {
		opt.Repo = defaultRepo
	}
	if opt.APIBase == "" {
		opt.APIBase = defaultAPI
	}
	if opt.Logger == nil {
		opt.Logger = log.New(os.Stderr, "[updater] ", log.LstdFlags)
	}
	return &Manager{
		opt:         opt,
		mode:        NormalizeMode(opt.Mode),
		kick:        make(chan bool, 1),
		modeChanged: make(chan struct{}, 1),
	}
}

// Mode 返回当前检查周期。
func (m *Manager) Mode() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mode
}

// SetMode 设置检查周期。
func (m *Manager) SetMode(mode string) {
	mode = NormalizeMode(mode)
	m.mu.Lock()
	changed := mode != m.mode
	m.mode = mode
	m.mu.Unlock()
	if !changed {
		return
	}
	select {
	case m.modeChanged <- struct{}{}:
	default:
	}
	// 从「手动」切到自动周期时立即补一次检查，避免等满一个周期
	if mode != ModeManual {
		m.Notify()
	}
}

// Notify 触发一次检查并允许自动升级（非阻塞）。
func (m *Manager) Notify() { m.CheckNow(true) }

// CheckNow 触发一次检查；upgrade=false 时只查询最新版本，不下载替换（非阻塞）。
func (m *Manager) CheckNow(upgrade bool) {
	select {
	case m.kick <- upgrade:
	default:
		// 已有待处理的触发：若新的请求要求升级，则升级标记不能被丢弃
		if upgrade {
			select {
			case <-m.kick:
			default:
			}
			select {
			case m.kick <- true:
			default:
			}
		}
	}
}

// Status 返回当前状态快照。
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return Status{
		Current:     m.opt.Current,
		Latest:      m.latest,
		Mode:        m.mode,
		IntervalSec: int64(ModeInterval(m.mode).Seconds()),
		LastCheckAt: m.lastCheck,
		LastOK:      m.lastOK,
		LastError:   m.lastErr,
		Available:   m.available,
		Updating:    m.updating,
		UpgradedTo:  m.upgradedTo,
	}
}

// Run 按设置周期检查并自动升级，直到 ctx 取消。
func (m *Manager) Run(ctx context.Context) {
	if !IsRelease(m.opt.Current) {
		m.opt.Logger.Printf("当前版本 %q 不是正式发布版本，跳过自动升级", m.opt.Current)
		return
	}
	// 启动后稍等片刻，避免与服务启动、首次清单上报抢资源；手动检查可跳过这段等待
	immediate := false
	upgrade := true
	select {
	case <-ctx.Done():
		return
	case upgrade = <-m.kick:
		immediate = true
	case <-time.After(startupDelay):
	}
	if immediate || m.Mode() != ModeManual {
		m.check(ctx, upgrade)
	}
	for {
		wait := ModeInterval(m.Mode())
		var timer *time.Timer
		var timerC <-chan time.Time
		if wait > 0 {
			timer = time.NewTimer(wait)
			timerC = timer.C
		}
		stop := func() {
			if timer != nil {
				timer.Stop()
			}
		}
	wait:
		for {
			select {
			case <-ctx.Done():
				stop()
				return
			case up := <-m.kick:
				stop()
				m.check(ctx, up)
				break wait
			case <-m.modeChanged:
				stop()
				break wait
			case <-timerC:
				stop()
				m.check(ctx, true)
				break wait
			}
		}
	}
}

// check 检查一次；upgrade 为 true 时发现新版本会下载并替换自身。
func (m *Manager) check(ctx context.Context, upgrade bool) {
	m.mu.Lock()
	if m.updating {
		m.mu.Unlock()
		return
	}
	m.updating = true
	m.lastCheck = time.Now().Unix()
	m.mu.Unlock()

	fail := func(err error) {
		m.mu.Lock()
		m.updating = false
		m.lastOK = false
		m.lastErr = err.Error()
		m.mu.Unlock()
		m.opt.Logger.Printf("检查更新失败: %v", err)
	}

	tag, link, err := Latest(ctx, m.opt.APIBase, m.opt.Repo, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		fail(err)
		return
	}
	available := Newer(tag, m.opt.Current)
	m.mu.Lock()
	m.latest = tag
	m.available = available
	m.lastOK = true
	m.lastErr = ""
	m.mu.Unlock()
	if !available || !upgrade {
		m.mu.Lock()
		m.updating = false
		m.mu.Unlock()
		return
	}

	m.opt.Logger.Printf("发现新版本 %s（当前 %s），开始自动升级", tag, m.opt.Current)
	dctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	data, err := download(dctx, link)
	if err != nil {
		fail(err)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		fail(err)
		return
	}
	if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = resolved
	}
	if err := Apply(data, tag, exe); err != nil {
		fail(fmt.Errorf("替换可执行文件失败: %w", err))
		return
	}
	m.mu.Lock()
	m.upgradedTo = tag
	m.updating = false
	m.mu.Unlock()
	if m.opt.OnUpgrade != nil {
		m.opt.OnUpgrade(m.opt.Current, tag)
	}
	m.opt.Logger.Printf("已升级到 %s，准备重启", tag)
	Restart(exe, m.opt.Logger)
}

type release struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// Latest 查询最新发布版本，并返回当前平台对应的下载地址。
func Latest(ctx context.Context, apiBase, repo, goos, goarch string) (string, string, error) {
	if apiBase == "" {
		apiBase = defaultAPI
	}
	link := strings.TrimRight(apiBase, "/") + "/repos/" + repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", checkUserAgent)
	req.Header.Set("Accept", "application/vnd.github+json")
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return "", "", fmt.Errorf("查询 %s 失败: HTTP %d %s", link, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var rel release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return "", "", err
	}
	want := AssetName(goos, goarch)
	for _, a := range rel.Assets {
		if a.Name == want {
			return rel.TagName, a.URL, nil
		}
	}
	return rel.TagName, "", fmt.Errorf("发布 %s 中没有 %s", rel.TagName, want)
}

// AssetName 返回发布资产中服务端二进制的文件名。
func AssetName(goos, goarch string) string {
	name := "vmworks-" + goos + "-" + goarch
	if goos == "windows" {
		name += ".exe"
	}
	return name
}

// download 下载发布资产。
func download(ctx context.Context, link string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", checkUserAgent)
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载 %s 失败: HTTP %d", link, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if len(data) < minBinarySize {
		return nil, fmt.Errorf("下载内容异常（%d 字节）", len(data))
	}
	return data, nil
}

// IsRelease 判断版本号是否为正式发布版本（v 开头的 x.y.z）。
func IsRelease(v string) bool {
	v = strings.TrimSpace(v)
	if !strings.HasPrefix(v, "v") {
		return false
	}
	_, ok := parseVer(v)
	return ok
}

// Newer 判断 latest 是否比 current 新；无法解析时返回 false。
func Newer(latest, current string) bool {
	l, ok1 := parseVer(latest)
	c, ok2 := parseVer(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

// parseVer 解析 v1.2.3 / 1.2.3-beta 形式的版本号。
func parseVer(s string) ([3]int, bool) {
	out := [3]int{}
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "v")
	if s == "" {
		return out, false
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 {
		return out, false
	}
	for i := 0; i < 3 && i < len(parts); i++ {
		p := parts[i]
		if j := strings.IndexAny(p, "-+"); j >= 0 {
			p = p[:j]
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
