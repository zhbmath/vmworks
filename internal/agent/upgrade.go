package agent

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

const (
	upgradeCooldown  = 30 * time.Minute // 自动升级首次失败后的冷却，之后按倍数退避
	upgradeBackoffTo = 4 * time.Hour    // 退避上限：再久也会重试一次，不会永久放弃
	minAgentSize     = 1 << 20          // 下载内容小于 1MB 视为异常
)

// needUpdate 判断 agent 本地版本是否需要升级到服务端版本。
// 任一侧为空或为开发版本（dev）时不做自动升级，避免开发环境反复重启。
func needUpdate(local, remote string) bool {
	local = strings.TrimSpace(local)
	remote = strings.TrimSpace(remote)
	if local == "" || remote == "" || local == "dev" || remote == "dev" {
		return false
	}
	return local != remote
}

// httpBase 把 --server 的 ws(s):// 地址转换为 http(s) 基地址，用于下载 agent。
func httpBase(serverURL string) (string, error) {
	raw := strings.TrimSpace(serverURL)
	if raw == "" {
		return "", fmt.Errorf("未配置服务端地址")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https", "wss":
		u.Scheme = "https"
	case "http", "ws":
		u.Scheme = "http"
	default:
		u.Scheme = "https"
	}
	u.Path = ""
	u.RawQuery = ""
	u.Fragment = ""
	if u.Host == "" {
		return "", fmt.Errorf("服务端地址 %q 无法解析", serverURL)
	}
	return u.Scheme + "://" + u.Host, nil
}

// agentDownloadName 返回服务端上对应平台的 agent 文件名。
func agentDownloadName(goos, goarch string) string {
	return "vmworks-agent-" + goos + "-" + goarch
}

// downloadAgent 从服务端 /dl/ 下载指定平台的 agent 二进制。
func downloadAgent(ctx context.Context, base, goos, goarch string, insecure bool) ([]byte, error) {
	link := base + "/dl/" + agentDownloadName(goos, goarch)
	client := &http.Client{
		Timeout: 5 * time.Minute,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: insecure}, //nolint:gosec // 由 --insecure 显式开启
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return nil, fmt.Errorf("下载 %s 失败: HTTP %d %s", link, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if len(data) < minAgentSize {
		return nil, fmt.Errorf("下载内容异常（%d 字节），可能服务端未内置该平台 agent", len(data))
	}
	return data, nil
}

// checkServerVersion 记录服务端版本，发现不一致时触发自动升级。
func (a *Agent) checkServerVersion(remote string) {
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return
	}
	a.mu.Lock()
	a.serverVersion = remote
	a.mu.Unlock()
	if !a.cfg.AutoUpdate || !needUpdate(a.cfg.Version, remote) {
		return
	}
	go a.selfUpgrade(remote)
}

// maybeUpgrade 周期性复查（服务端版本可能在连接期间被升级）。
func (a *Agent) maybeUpgrade() {
	a.mu.Lock()
	remote := a.serverVersion
	a.mu.Unlock()
	if remote == "" || !a.cfg.AutoUpdate || !needUpdate(a.cfg.Version, remote) {
		return
	}
	go a.selfUpgrade(remote)
}

// updatePeriod 返回自动检查版本的时间间隔。
func (a *Agent) updatePeriod() time.Duration {
	if a.cfg.UpdateInterval > 0 {
		return a.cfg.UpdateInterval
	}
	return time.Hour
}

// selfUpgrade 下载与服务端同版本的 agent 并替换自身，然后重启。
func (a *Agent) selfUpgrade(want string) {
	a.upMu.Lock()
	defer a.upMu.Unlock()
	// 目标版本变化（服务端又发布了新版本）时重置退避，立刻重试一次
	if want != a.lastWant {
		a.lastWant = want
		a.upTries = 0
		a.lastUpgrade = time.Time{}
	}
	// 失败后按 30m → 1h → 2h → 4h 退避重试；不再设「最多尝试 N 次」的硬上限，
	// 否则一旦早期几次失败（服务端重启中、下载超时等）就会永久停在旧版本。
	if !a.lastUpgrade.IsZero() {
		wait := upgradeCooldown
		for i := 0; i < a.upTries && wait < upgradeBackoffTo; i++ {
			wait *= 2
		}
		if wait > upgradeBackoffTo {
			wait = upgradeBackoffTo
		}
		if time.Since(a.lastUpgrade) < wait {
			return
		}
	}
	a.lastUpgrade = time.Now()
	a.upTries++

	base, err := httpBase(a.cfg.ServerURL)
	if err != nil {
		a.log.Printf("自动升级跳过: %v", err)
		return
	}
	a.log.Printf("检测到服务端版本 %s，当前 agent %s，开始自动升级", want, a.cfg.Version)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	data, err := downloadAgent(ctx, base, runtime.GOOS, runtime.GOARCH, a.cfg.Insecure)
	if err != nil {
		a.log.Printf("自动升级失败（下载）: %v", err)
		return
	}
	if err := a.applyUpgrade(data, want); err != nil {
		a.log.Printf("自动升级失败: %v", err)
		return
	}
	a.restartSelf()
}
