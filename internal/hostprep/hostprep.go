// Package hostprep 检查并（可选）配置虚拟化宿主机环境：
// IOMMU / VFIO GPU 直通所需的 BIOS 选项、内核参数、内核模块与软件包。
//
// 检查永远是只读的；只有显式 Apply 才会修改系统，且每一步都打印/返回所做改动。
package hostprep

import (
	"fmt"
	"strings"
	"time"
)

// Status 是单项检查结果。
type Status string

const (
	StatusOK   Status = "ok"
	StatusWarn Status = "warn"
	StatusFail Status = "fail"
	StatusSkip Status = "skip"
)

// Item 是一条环境检查项。
type Item struct {
	ID      string `json:"id"`
	Group   string `json:"group"` // bios / kernel / modules / packages / service
	Title   string `json:"title"`
	Status  Status `json:"status"`
	Detail  string `json:"detail"`
	Hint    string `json:"hint,omitempty"`
	Fixable bool   `json:"fixable"`
}

// GPU 是一块被识别到的显示 / 计算设备。
type GPU struct {
	Address      string   `json:"address"`
	Name         string   `json:"name"`
	VIDPID       string   `json:"vid_pid"`
	Driver       string   `json:"driver"`
	IOMMUGroup   string   `json:"iommu_group,omitempty"`
	GroupMates   []string `json:"group_mates,omitempty"`
	ACS          bool     `json:"acs"`
	AER          bool     `json:"aer"`
	ResizableBAR bool     `json:"resizable_bar"`
}

// Summary 是检查结果统计。
type Summary struct {
	OK   int `json:"ok"`
	Warn int `json:"warn"`
	Fail int `json:"fail"`
	Skip int `json:"skip"`
}

// Report 是一次检查 / 配置的完整结果。
type Report struct {
	CheckedAt      int64    `json:"checked_at"`
	Supported      bool     `json:"supported"`
	Message        string   `json:"message,omitempty"`
	OS             string   `json:"os"`
	Kernel         string   `json:"kernel"`
	CPUModel       string   `json:"cpu_model"`
	CPUVendor      string   `json:"cpu_vendor"`
	Virtualization bool     `json:"virtualization"`
	IOMMUEnabled   bool     `json:"iommu_enabled"`
	KernelArgs     string   `json:"kernel_args"`
	GPUs           []GPU    `json:"gpus"`
	Items          []Item   `json:"items"`
	Summary        Summary  `json:"summary"`
	Applied        []string `json:"applied,omitempty"`
	NeedsReboot    bool     `json:"needs_reboot"`
}

// Options 控制检查与配置行为。
type Options struct {
	Apply     bool     // 是否执行修复
	Reboot    bool     // 修复完成后是否重启（仅在 Apply 时生效）
	User      string   // 需要加入 libvirt/kvm 组的用户，空则取 SUDO_USER / 当前用户
	ExtraArgs []string // 额外内核参数
}

func (r *Report) add(it Item) { r.Items = append(r.Items, it) }

func (r *Report) finish() {
	r.Summary = Summary{}
	for _, it := range r.Items {
		switch it.Status {
		case StatusOK:
			r.Summary.OK++
		case StatusWarn:
			r.Summary.Warn++
		case StatusFail:
			r.Summary.Fail++
		case StatusSkip:
			r.Summary.Skip++
		}
	}
}

// Check 采集宿主机环境，不做任何修改。
func Check(opts Options) *Report {
	r := collect(opts)
	r.finish()
	return r
}

// Apply 执行可自动化的修复，然后重新检查并返回结果。
func Apply(opts Options) *Report {
	base := collect(opts)
	applied, needsReboot := applyFixes(base, opts)
	after := collect(Options{User: opts.User})
	after.Applied = applied
	after.NeedsReboot = needsReboot
	after.finish()
	return after
}

/* ---------------- 纯函数（便于单元测试） ---------------- */

// ParseCPUInfo 解析 /proc/cpuinfo，返回 CPU 型号、厂商（amd/intel）与虚拟化扩展。
func ParseCPUInfo(text string) (model, vendor string, svm, vmx bool) {
	vendor = "unknown"
	rawVendor := ""
	for _, line := range strings.Split(text, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch key {
		case "model name", "Model", "Hardware":
			if model == "" && val != "" {
				model = val
			}
		case "vendor_id":
			rawVendor = val
		case "flags", "Features":
			for _, f := range strings.Fields(val) {
				switch f {
				case "svm":
					svm = true
				case "vmx":
					vmx = true
				}
			}
		}
	}
	switch {
	case svm:
		vendor = "amd"
	case vmx:
		vendor = "intel"
	case strings.Contains(rawVendor, "AMD") || strings.Contains(model, "AMD"):
		vendor = "amd"
	case strings.Contains(rawVendor, "Intel") || strings.Contains(model, "Intel"):
		vendor = "intel"
	}
	return model, vendor, svm, vmx
}

// ParseLSPCI 从 `lspci -nn` 输出里解析显示 / 3D 控制器。
func ParseLSPCI(text string) []GPU {
	out := make([]GPU, 0, 4)
	for _, line := range strings.Split(text, "\n") {
		if !strings.Contains(line, "VGA compatible controller") &&
			!strings.Contains(line, "3D controller") &&
			!strings.Contains(line, "Display controller") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		g := GPU{Address: fields[0]}
		if i := strings.Index(line, "]: "); i >= 0 {
			g.Name = strings.TrimSpace(line[i+3:])
		}
		g.VIDPID = lastVIDPID(line)
		out = append(out, g)
	}
	return out
}

func lastVIDPID(line string) string {
	for i := len(line) - 1; i >= 0; i-- {
		if line[i] != '[' {
			continue
		}
		if j := strings.IndexByte(line[i:], ']'); j > 0 {
			cand := line[i+1 : i+j]
			if len(cand) == 9 && cand[4] == ':' && isHex(cand[:4]) && isHex(cand[5:]) {
				return strings.ToLower(cand)
			}
		}
	}
	return ""
}

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// ParseKernelDriver 从 `lspci -k` 输出里解析当前驱动。
func ParseKernelDriver(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if i := strings.Index(line, "Kernel driver in use:"); i >= 0 {
			return strings.TrimSpace(line[i+len("Kernel driver in use:"):])
		}
	}
	return ""
}

// MergeKernelArgs 把缺少的内核参数追加到现有命令行，返回合并结果与实际新增项。
// 已存在同名键（如 vfio-pci.ids=...）时不会重复追加。
func MergeKernelArgs(current string, add []string) (string, []string) {
	have := make(map[string]bool, 16)
	keys := make(map[string]bool, 16)
	for _, f := range strings.Fields(current) {
		have[f] = true
		if i := strings.Index(f, "="); i > 0 {
			keys[f[:i]] = true
		}
	}
	added := make([]string, 0, len(add))
	for _, a := range add {
		a = strings.TrimSpace(a)
		if a == "" || have[a] {
			continue
		}
		if i := strings.Index(a, "="); i > 0 && keys[a[:i]] {
			continue
		}
		added = append(added, a)
	}
	merged := strings.Join(strings.Fields(current+" "+strings.Join(added, " ")), " ")
	return merged, added
}

// KernelArgsFor 依据 CPU 厂商与需要直通的 GPU VID:PID 生成内核参数。
func KernelArgsFor(vendor string, vids []string) []string {
	args := make([]string, 0, 4)
	switch vendor {
	case "intel":
		args = append(args, "intel_iommu=on")
	case "amd":
		args = append(args, "amd_iommu=on")
	}
	args = append(args, "iommu=pt")
	if len(vids) > 0 {
		args = append(args, "vfio-pci.ids="+strings.Join(vids, ","))
	}
	args = append(args, "modprobe.blacklist=nouveau")
	return args
}

// ParseGrubDefault 把缺少的内核参数补进 /etc/default/grub 的 GRUB_CMDLINE_LINUX_DEFAULT。
// 返回新文件内容、新增参数与是否有改动。
func ParseGrubDefault(text string, add []string) (string, []string, bool) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "GRUB_CMDLINE_LINUX_DEFAULT=") {
			continue
		}
		val := strings.TrimPrefix(t, "GRUB_CMDLINE_LINUX_DEFAULT=")
		val = strings.Trim(val, "\"'")
		merged, added := MergeKernelArgs(val, add)
		if len(added) == 0 {
			return text, nil, false
		}
		lines[i] = `GRUB_CMDLINE_LINUX_DEFAULT="` + merged + `"`
		return strings.Join(lines, "\n"), added, true
	}
	merged, added := MergeKernelArgs("", add)
	if len(added) == 0 {
		return text, nil, false
	}
	lines = append(lines, `GRUB_CMDLINE_LINUX_DEFAULT="`+merged+`"`)
	return strings.Join(lines, "\n"), added, true
}

// ParseGroupMembers 判断用户是否属于指定组（输入 /etc/group 内容或 `id -nG` 输出）。
func ParseGroupMembers(groupFile, user string, groups []string) map[string]bool {
	res := make(map[string]bool, len(groups))
	user = strings.TrimSpace(user)
	for _, g := range groups {
		res[g] = false
	}
	for _, line := range strings.Split(groupFile, "\n") {
		parts := strings.Split(strings.TrimSpace(line), ":")
		if len(parts) < 4 {
			continue
		}
		name := parts[0]
		if _, ok := res[name]; !ok {
			continue
		}
		for _, m := range strings.Split(parts[3], ",") {
			if strings.TrimSpace(m) == user {
				res[name] = true
			}
		}
	}
	return res
}

// NVidiaVIDPIDs 返回需要直通的 NVIDIA 设备 ID（去重）。
func NVidiaVIDPIDs(gpus []GPU) []string {
	seen := make(map[string]bool, len(gpus))
	out := make([]string, 0, len(gpus))
	for _, g := range gpus {
		if !strings.HasPrefix(g.VIDPID, "10de:") || seen[g.VIDPID] {
			continue
		}
		seen[g.VIDPID] = true
		out = append(out, g.VIDPID)
	}
	return out
}

func nowUnix() int64 { return time.Now().Unix() }

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// FormatText 把报告渲染为易读文本（CLI 输出用）。
func FormatText(r *Report) string {
	var b strings.Builder
	if !r.Supported {
		b.WriteString("宿主机环境检查不可用: " + r.Message + "\n")
		return b.String()
	}
	fmt.Fprintf(&b, "宿主机: %s    内核: %s\n", r.OS, r.Kernel)
	fmt.Fprintf(&b, "CPU: %s (%s)    虚拟化扩展: %v    IOMMU: %v\n", r.CPUModel, r.CPUVendor, r.Virtualization, r.IOMMUEnabled)
	fmt.Fprintf(&b, "内核参数: %s\n", orDash(r.KernelArgs))
	for _, g := range r.GPUs {
		fmt.Fprintf(&b, "GPU %-10s %-40s [%s] 驱动=%s IOMMU分组=%s\n",
			g.Address, g.Name, g.VIDPID, orDash(g.Driver), orDash(g.IOMMUGroup))
	}
	b.WriteString("\n")
	marks := map[Status]string{StatusOK: "[ OK ]", StatusWarn: "[WARN]", StatusFail: "[FAIL]", StatusSkip: "[SKIP]"}
	for _, it := range r.Items {
		fmt.Fprintf(&b, "%s %-26s %s\n", marks[it.Status], it.Title, it.Detail)
		if it.Hint != "" && it.Status != StatusOK {
			fmt.Fprintf(&b, "       -> %s\n", it.Hint)
		}
	}
	fmt.Fprintf(&b, "\n合计: 通过 %d · 警告 %d · 失败 %d · 跳过 %d\n",
		r.Summary.OK, r.Summary.Warn, r.Summary.Fail, r.Summary.Skip)
	if len(r.Applied) > 0 {
		b.WriteString("\n本次已执行:\n")
		for _, a := range r.Applied {
			b.WriteString("  - " + a + "\n")
		}
	}
	if r.NeedsReboot {
		b.WriteString("\n需要重启宿主机后才能生效（vmworks host-prepare --reboot 可自动重启）\n")
	}
	return b.String()
}
