package agent

import "testing"

func TestNeedUpdate(t *testing.T) {
	cases := []struct {
		local, remote string
		want          bool
	}{
		{"v0.3.3", "v0.3.4", true},
		{"v0.3.3", "v0.3.3", false},
		{"v0.3.3", "", false},
		{"", "v0.3.4", false},
		{"dev", "v0.3.4", false},
		{"v0.3.3", "dev", false},
		{" v0.3.3 ", "v0.3.3", false},
	}
	for _, c := range cases {
		if got := needUpdate(c.local, c.remote); got != c.want {
			t.Errorf("needUpdate(%q, %q) = %v, want %v", c.local, c.remote, got, c.want)
		}
	}
}

func TestHTTPBase(t *testing.T) {
	cases := map[string]string{
		"wss://vm.example.com:8008":     "https://vm.example.com:8008",
		"ws://192.168.56.115:8008":      "http://192.168.56.115:8008",
		"https://vm.example.com/":       "https://vm.example.com",
		"http://192.168.56.115:8008/ws": "http://192.168.56.115:8008",
		"192.168.56.115:8008":           "http://192.168.56.115:8008",
	}
	for in, want := range cases {
		got, err := httpBase(in)
		if err != nil {
			t.Errorf("httpBase(%q) 出错: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("httpBase(%q) = %q, want %q", in, got, want)
		}
	}
	if _, err := httpBase(""); err == nil {
		t.Error("空地址应报错")
	}
}

func TestAgentDownloadName(t *testing.T) {
	if got := agentDownloadName("linux", "amd64"); got != "vmworks-agent-linux-amd64" {
		t.Errorf("agentDownloadName = %q", got)
	}
}
