// Package assets 内嵌 Web 控制台静态资源与各平台节点代理二进制。
package assets

import (
	"bytes"
	"compress/gzip"
	"embed"
	"io"
	"io/fs"
	"sort"
	"strings"
	"sync"
)

//go:embed all:web
var webFS embed.FS

//go:embed all:agents
var agentFS embed.FS

// Web 返回前端静态资源文件系统（根目录为 web/ 内）。
func Web() fs.FS {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		panic("assets: 内嵌前端资源损坏: " + err.Error())
	}
	return sub
}

// AgentInfo 描述一个内置的节点代理二进制。
type AgentInfo struct {
	OS      string `json:"os"`
	Arch    string `json:"arch"`
	Size    int64  `json:"size"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

var (
	agentsOnce sync.Once
	agentsMap  map[string]agentEntry
	agentsList = []AgentInfo{}
)

type agentEntry struct {
	gz   []byte
	size int64
	info AgentInfo
}

func loadAgents() {
	agentsMap = make(map[string]agentEntry)
	entries, err := fs.ReadDir(agentFS, "agents")
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".gz") || !strings.HasPrefix(name, "vmworks-agent-") {
			continue
		}
		base := strings.TrimSuffix(strings.TrimPrefix(name, "vmworks-agent-"), ".gz")
		idx := strings.LastIndex(base, "-")
		if idx <= 0 {
			continue
		}
		goos, goarch := base[:idx], base[idx+1:]
		raw, err := fs.ReadFile(agentFS, "agents/"+name)
		if err != nil {
			continue
		}
		size, err := gzSize(raw)
		if err != nil {
			continue
		}
		key := goos + "/" + goarch
		agentsMap[key] = agentEntry{gz: raw, size: size, info: AgentInfo{OS: goos, Arch: goarch, Size: size, Name: "vmworks-agent-" + base}}
	}
	for _, e := range agentsMap {
		agentsList = append(agentsList, e.info)
	}
	sort.Slice(agentsList, func(i, j int) bool {
		if agentsList[i].OS == agentsList[j].OS {
			return agentsList[i].Arch < agentsList[j].Arch
		}
		return agentsList[i].OS < agentsList[j].OS
	})
}

// AgentList 返回内置代理列表。
func AgentList() []AgentInfo {
	agentsOnce.Do(loadAgents)
	return agentsList
}

// AgentBinary 返回解压后的代理二进制。
func AgentBinary(goos, goarch string) ([]byte, int64, bool) {
	agentsOnce.Do(loadAgents)
	entry, ok := agentsMap[goos+"/"+goarch]
	if !ok {
		return nil, 0, false
	}
	zr, err := gzip.NewReader(bytes.NewReader(entry.gz))
	if err != nil {
		return nil, 0, false
	}
	defer zr.Close()
	data, err := io.ReadAll(zr)
	if err != nil {
		return nil, 0, false
	}
	return data, entry.size, true
}

func gzSize(b []byte) (int64, error) {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	defer zr.Close()
	return io.Copy(io.Discard, zr)
}
