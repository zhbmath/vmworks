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
	"time"
)

const (
	defaultAPI     = "https://api.github.com"
	defaultRepo    = "zhbmath/vmworks"
	minBinarySize  = 2 << 20 // 小于 2MB 视为异常
	checkUserAgent = "vmworks-selfupdate"
)

// Options 是自动升级参数。
type Options struct {
	Repo      string        // GitHub 仓库，例如 zhbmath/vmworks
	Current   string        // 当前版本，例如 v0.4.2
	Interval  time.Duration // 检查间隔，默认 6 小时
	APIBase   string        // 默认 https://api.github.com（测试可替换）
	Logger    *log.Logger
	OnUpgrade func(from, to string) // 替换成功、重启前回调
}

type release struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// Run 周期检查并自动升级，直到 ctx 取消。
func Run(ctx context.Context, opt Options) {
	if opt.Repo == "" {
		opt.Repo = defaultRepo
	}
	if opt.Interval <= 0 {
		opt.Interval = 6 * time.Hour
	}
	if opt.APIBase == "" {
		opt.APIBase = defaultAPI
	}
	if opt.Logger == nil {
		opt.Logger = log.New(os.Stderr, "[updater] ", log.LstdFlags)
	}
	if !IsRelease(opt.Current) {
		opt.Logger.Printf("当前版本 %q 不是正式发布版本，跳过自动升级", opt.Current)
		return
	}

	// 启动后稍等片刻，避免与服务启动、首次清单上报抢资源
	select {
	case <-ctx.Done():
		return
	case <-time.After(45 * time.Second):
	}

	check := func() {
		if err := checkOnce(ctx, opt); err != nil {
			opt.Logger.Printf("检查更新失败: %v", err)
		}
	}
	check()
	ticker := time.NewTicker(opt.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			check()
		}
	}
}

// checkOnce 检查一次，必要时下载并替换自身。
func checkOnce(ctx context.Context, opt Options) error {
	tag, link, err := Latest(ctx, opt.APIBase, opt.Repo, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	if !Newer(tag, opt.Current) {
		return nil
	}
	opt.Logger.Printf("发现新版本 %s（当前 %s），开始自动升级", tag, opt.Current)
	dctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	data, err := download(dctx, link)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = resolved
	}
	if err := Apply(data, tag, exe); err != nil {
		return fmt.Errorf("替换可执行文件失败: %w", err)
	}
	if opt.OnUpgrade != nil {
		opt.OnUpgrade(opt.Current, tag)
	}
	opt.Logger.Printf("已升级到 %s，准备重启", tag)
	Restart(exe, opt.Logger)
	return nil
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
