package selfupdate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAssetName(t *testing.T) {
	cases := map[string]string{
		"windows/amd64": "vmworks-windows-amd64.exe",
		"linux/amd64":   "vmworks-linux-amd64",
		"linux/arm64":   "vmworks-linux-arm64",
		"darwin/arm64":  "vmworks-darwin-arm64",
	}
	for in, want := range cases {
		var goos, goarch string
		for i := 0; i < len(in); i++ {
			if in[i] == '/' {
				goos, goarch = in[:i], in[i+1:]
				break
			}
		}
		if got := AssetName(goos, goarch); got != want {
			t.Errorf("AssetName(%s) = %q, want %q", in, got, want)
		}
	}
}

func TestNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v0.4.3", "v0.4.2", true},
		{"v0.5.0", "v0.4.9", true},
		{"v1.0.0", "v0.9.9", true},
		{"v0.4.2", "v0.4.2", false},
		{"v0.4.1", "v0.4.2", false},
		{"v0.4.3", "dev", false},
		{"dev", "v0.4.2", false},
		{"", "v0.4.2", false},
		{"v0.4.3-rc1", "v0.4.2", true},
	}
	for _, c := range cases {
		if got := Newer(c.latest, c.current); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestIsRelease(t *testing.T) {
	for _, v := range []string{"v0.4.2", "v1.0.0", "0.4.2"} {
		if v == "0.4.2" {
			continue // 必须以 v 开头
		}
		if !IsRelease(v) {
			t.Errorf("IsRelease(%q) 应为 true", v)
		}
	}
	for _, v := range []string{"dev", "", "0.4.2", "v"} {
		if IsRelease(v) {
			t.Errorf("IsRelease(%q) 应为 false", v)
		}
	}
}

func TestLatestPicksAsset(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/zhbmath/vmworks/releases/latest" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.5.0",
			"assets": []map[string]string{
				{"name": "vmworks-linux-amd64", "browser_download_url": "https://example.com/linux"},
				{"name": "vmworks-windows-amd64.exe", "browser_download_url": "https://example.com/win.exe"},
			},
		})
	}))
	defer srv.Close()

	tag, link, err := Latest(context.Background(), srv.URL, "zhbmath/vmworks", "windows", "amd64")
	if err != nil {
		t.Fatalf("Latest 出错: %v", err)
	}
	if tag != "v0.5.0" || link != "https://example.com/win.exe" {
		t.Fatalf("返回不符合预期: tag=%q link=%q", tag, link)
	}
	if _, _, err := Latest(context.Background(), srv.URL, "zhbmath/vmworks", "plan9", "mips"); err == nil {
		t.Error("缺少对应资产时应返回错误")
	}
}

func TestNormalizeMode(t *testing.T) {
	cases := map[string]string{
		"daily":   ModeDaily,
		"weekly":  ModeWeekly,
		"manual":  ModeManual,
		"MANUAL":  ModeManual,
		" weekly": ModeWeekly,
		"":        ModeDaily,
		"6h":      ModeDaily,
	}
	for in, want := range cases {
		if got := NormalizeMode(in); got != want {
			t.Errorf("NormalizeMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestModeInterval(t *testing.T) {
	cases := map[string]time.Duration{
		ModeDaily:  24 * time.Hour,
		ModeWeekly: 7 * 24 * time.Hour,
		ModeManual: 0,
		"unknown":  24 * time.Hour,
	}
	for in, want := range cases {
		if got := ModeInterval(in); got != want {
			t.Errorf("ModeInterval(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestManagerStatusAndMode(t *testing.T) {
	m := NewManager(Options{Current: "v0.7.18", Mode: "bogus"})
	if st := m.Status(); st.Mode != ModeDaily || st.Current != "v0.7.18" || st.IntervalSec != int64((24*time.Hour).Seconds()) {
		t.Fatalf("默认状态不符合预期: %+v", st)
	}
	m.SetMode("manual")
	if st := m.Status(); st.Mode != ModeManual || st.IntervalSec != 0 {
		t.Fatalf("手动模式 IntervalSec 应为 0: %+v", st)
	}
	m.SetMode("weekly")
	if st := m.Status(); st.Mode != ModeWeekly || st.IntervalSec != int64((7*24*time.Hour).Seconds()) {
		t.Fatalf("每周模式间隔不符: %+v", st)
	}
}
