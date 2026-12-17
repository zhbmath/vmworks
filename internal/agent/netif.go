package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zhbmath/vmworks/internal/protocol"
)

// collectIfaces 采集宿主机上的全部网络接口：
// 结构信息来自 /sys/class/net（类型、MAC、MTU、所属网桥、brif 成员），
// 状态与 IP 地址来自 `ip -br a`；没有 ip 命令时退回纯 sysfs 信息。
func collectIfaces(ctx context.Context, owner map[string]string) []protocol.Iface {
	addrs := ipBriefAddrs(ctx)
	entries, err := os.ReadDir("/sys/class/net")
	if err != nil || len(entries) == 0 {
		return ifacesFromIP(ctx, owner)
	}
	out := make([]protocol.Iface, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		base := "/sys/class/net/" + name
		it := protocol.Iface{Name: name, Kind: ifaceKind(name, base), State: "UNKNOWN"}
		it.MAC = readSys(base + "/address")
		if n, cerr := strconv.Atoi(readSys(base + "/mtu")); cerr == nil {
			it.MTU = n
		}
		if st := readSys(base + "/operstate"); st != "" {
			it.State = strings.ToUpper(st)
		}
		if target, lerr := os.Readlink(base + "/master"); lerr == nil {
			it.Master = filepath.Base(target)
		}
		if info, ok := addrs[name]; ok {
			if info.state != "" {
				it.State = info.state
			}
			it.Addrs = info.addrs
		}
		// vnet / tap 设备没有载体检测，operstate 与 `ip -br a` 都显示 UNKNOWN，
		// 但内核 IFF_UP 位已置位（实际就是 UP），这里按 flags 纠正。
		if st := strings.ToUpper(strings.TrimSpace(it.State)); st == "" || st == "UNKNOWN" {
			if ifaceFlagUp(base) {
				it.State = "UP"
			} else {
				it.State = "DOWN"
			}
		}
		if vm := owner[name]; vm != "" {
			it.VM = vm
			it.Kind = "vnet"
		}
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return ifaceOrder(out[i].Kind) < ifaceOrder(out[j].Kind)
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// ifaceOrder 决定接口在页面上的排序（网桥优先、回环最后）。
func ifaceOrder(kind string) int {
	switch kind {
	case "bridge":
		return 0
	case "physical":
		return 1
	case "vlan":
		return 2
	case "vnet":
		return 3
	case "veth":
		return 4
	case "tun":
		return 5
	case "loopback":
		return 9
	default:
		return 6
	}
}

// ifaceKind 依据 sysfs 结构与命名判断接口类型。
func ifaceKind(name, base string) string {
	if name == "lo" {
		return "loopback"
	}
	if _, err := os.Stat(base + "/bridge"); err == nil {
		return "bridge"
	}
	switch {
	case strings.HasPrefix(name, "vnet"):
		return "vnet"
	case strings.HasPrefix(name, "veth"), strings.HasPrefix(name, "docker"),
		strings.HasPrefix(name, "cali"), strings.HasPrefix(name, "br-"):
		return "veth"
	case strings.HasPrefix(name, "tun"), strings.HasPrefix(name, "tap"),
		strings.HasPrefix(name, "wg"):
		return "tun"
	}
	if _, err := os.Stat(base + "/device"); err == nil {
		return "physical"
	}
	if strings.Contains(name, ".") {
		return "vlan"
	}
	return "other"
}

func readSys(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// ifaceFlagUp 读取 /sys/class/net/<name>/flags 的十六进制位掩码，判断 IFF_UP(0x1) 是否置位。
func ifaceFlagUp(base string) bool {
	raw := strings.ToLower(strings.TrimSpace(readSys(base + "/flags")))
	raw = strings.TrimPrefix(raw, "0x")
	if raw == "" {
		return false
	}
	v, err := strconv.ParseInt(raw, 16, 64)
	if err != nil {
		return false
	}
	return v&0x1 != 0
}

type addrInfo struct {
	state string
	addrs []string
}

// ipBriefAddrs 解析 `ip -br a` 得到接口状态与地址。
func ipBriefAddrs(ctx context.Context) map[string]addrInfo {
	out := make(map[string]addrInfo, 16)
	if !hasBinary("ip") {
		return out
	}
	octx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(octx, "ip", "-br", "a").Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := fields[0]
		if i := strings.IndexByte(name, '@'); i > 0 { // veth0@if12
			name = name[:i]
		}
		info := addrInfo{state: fields[1]}
		for _, f := range fields[2:] {
			if strings.Contains(f, "/") || strings.Contains(f, ":") {
				info.addrs = append(info.addrs, f)
			}
		}
		out[name] = info
	}
	return out
}

// ipLinkUpFlags 解析 `ip -o link show`，返回接口是否置了 IFF_UP（区分 UP 与 LOWER_UP）。
func ipLinkUpFlags(ctx context.Context) map[string]bool {
	out := make(map[string]bool, 16)
	if !hasBinary("ip") {
		return out
	}
	octx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(octx, "ip", "-o", "link", "show").Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		open := strings.IndexByte(line, '<')
		end := strings.IndexByte(line, '>')
		fields := strings.Fields(line)
		if len(fields) < 2 || open < 0 || end < open {
			continue
		}
		name := strings.TrimSuffix(fields[1], ":")
		if i := strings.IndexByte(name, '@'); i > 0 {
			name = name[:i]
		}
		for _, flag := range strings.Split(line[open+1:end], ",") {
			if flag == "UP" {
				out[name] = true
				break
			}
		}
	}
	return out
}

// ifacesFromIP 在 sysfs 不可用时（容器 / 受限权限）只用 ip 命令兜底。
func ifacesFromIP(ctx context.Context, owner map[string]string) []protocol.Iface {
	infos := ipBriefAddrs(ctx)
	up := ipLinkUpFlags(ctx)
	out := make([]protocol.Iface, 0, len(infos))
	for name, info := range infos {
		it := protocol.Iface{Name: name, State: info.state, Addrs: info.addrs}
		if st := strings.ToUpper(strings.TrimSpace(it.State)); st == "" || st == "UNKNOWN" {
			if up[name] {
				it.State = "UP"
			} else {
				it.State = "DOWN"
			}
		}
		if name == "lo" {
			it.Kind = "loopback"
		} else if strings.HasPrefix(name, "vnet") {
			it.Kind = "vnet"
		} else {
			it.Kind = "other"
		}
		if vm := owner[name]; vm != "" {
			it.VM = vm
			it.Kind = "vnet"
		}
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return ifaceOrder(out[i].Kind) < ifaceOrder(out[j].Kind)
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// vmNetOwner 通过 virsh domiflist 建立 vnetX → 虚拟机名 的映射。
func vmNetOwner(ctx context.Context, vms []protocol.VM) map[string]string {
	owner := make(map[string]string, len(vms)*2)
	for _, vm := range vms {
		out, err := runVirsh(ctx, "domiflist", vm.Name)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(out, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			dev := fields[0]
			if strings.HasPrefix(dev, "vnet") || strings.HasPrefix(dev, "macvtap") {
				owner[dev] = vm.Name
			}
		}
	}
	return owner
}

// brctlPorts 在 sysfs 不可用时用 brctl show 解析网桥成员。
func brctlPorts(ctx context.Context) map[string][]string {
	out := make(map[string][]string, 4)
	if !hasBinary("brctl") {
		return out
	}
	octx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(octx, "brctl", "show").Output()
	if err != nil {
		return out
	}
	current := ""
	for i, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if i == 0 || len(fields) == 0 {
			continue
		}
		if len(fields) >= 4 && strings.Contains(line, "bridge") {
			current = fields[0]
			continue
		}
		if current != "" {
			// 续行只包含成员接口名
			for _, f := range fields {
				out[current] = append(out[current], f)
			}
		}
	}
	return out
}
