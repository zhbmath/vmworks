//go:build linux

package hostprep

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"time"
)

const (
	modulesFile   = "/etc/modules-load.d/vfio.conf"
	blacklistFile = "/etc/modprobe.d/blacklist-nouveau.conf"
	grubFile      = "/etc/default/grub"
	iommuSysfs    = "/sys/kernel/iommu_groups"
)

var (
	debTools = []string{"curl", "wget", "vim", "ssh", "links", "tmux", "tree", "pv", "htop", "dstat", "net-tools"}
	debVirt  = []string{"qemu-system-x86", "libvirt-daemon-system", "libvirt-clients", "bridge-utils", "virtinst"}
	rpmTools = []string{"curl", "wget", "vim-enhanced", "openssh-clients", "links", "tmux", "tree", "pv", "htop", "dstat", "net-tools"}
	rpmVirt  = []string{"qemu-kvm", "libvirt", "libvirt-client", "bridge-utils", "virt-install"}
)

func run(name string, args ...string) (string, error) {
	return runTimeout(30*time.Second, name, args...)
}

func runTimeout(d time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(out), err
}

func hasCmd(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func osName() string {
	for _, line := range strings.Split(readTrim("/etc/os-release"), "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), `"`)
		}
	}
	return "linux"
}

func iommuEnabled() bool {
	entries, err := os.ReadDir(iommuSysfs)
	return err == nil && len(entries) > 0
}

func iommuGroupCount() int {
	entries, err := os.ReadDir(iommuSysfs)
	if err != nil {
		return 0
	}
	return len(entries)
}

// iommuInfo 返回设备所属的 IOMMU 分组号与同组的其它设备。
func iommuInfo(addr string) (string, []string) {
	groups, err := os.ReadDir(iommuSysfs)
	if err != nil {
		return "", nil
	}
	for _, g := range groups {
		if !g.IsDir() {
			continue
		}
		devs, err := os.ReadDir(filepath.Join(iommuSysfs, g.Name(), "devices"))
		if err != nil {
			continue
		}
		var mates []string
		found := false
		for _, d := range devs {
			name := strings.TrimPrefix(d.Name(), "0000:")
			if name == addr {
				found = true
				continue
			}
			mates = append(mates, name)
		}
		if found {
			return g.Name(), mates
		}
	}
	return "", nil
}

// pciCaps 从 lspci -vvv 里读取 ACS / AER / Resizable BAR 能力位。
func pciCaps(addr string) (acs, aer, rebar bool) {
	out, err := run("lspci", "-vvv", "-s", addr)
	if err != nil {
		return false, false, false
	}
	low := strings.ToLower(out)
	aer = strings.Contains(low, "advanced error reporting")
	rebar = strings.Contains(low, "resizable bar")
	if i := strings.Index(out, "ACSCtl:"); i >= 0 {
		tail := out[i:]
		if j := strings.IndexByte(tail, '\n'); j > 0 {
			tail = tail[:j]
		}
		acs = strings.Contains(tail, "SrcValid+")
	}
	return acs, aer, rebar
}

func detectPkgManager() string {
	if hasCmd("dpkg-query") {
		return "apt"
	}
	if hasCmd("rpm") {
		return "rpm"
	}
	return ""
}

func pkgInstalled(mgr, name string) bool {
	switch mgr {
	case "apt":
		out, err := run("dpkg-query", "-W", "-f=${Status}", name)
		return err == nil && strings.Contains(out, "install ok installed")
	case "rpm":
		_, err := run("rpm", "-q", name)
		return err == nil
	}
	return false
}

func toolPackages(mgr string) []string {
	if mgr == "rpm" {
		return rpmTools
	}
	return debTools
}

func virtPackages(mgr string) []string {
	if mgr == "rpm" {
		return rpmVirt
	}
	return debVirt
}

func currentUser(opts Options) string {
	if opts.User != "" {
		return opts.User
	}
	if u := os.Getenv("SUDO_USER"); u != "" {
		return u
	}
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return ""
}

func groupExists(groupFile, name string) bool {
	for _, line := range strings.Split(groupFile, "\n") {
		if strings.HasPrefix(line, name+":") {
			return true
		}
	}
	return false
}

/* ---------------- 检查 ---------------- */

func collect(opts Options) *Report {
	r := &Report{CheckedAt: nowUnix(), Supported: true, GPUs: []GPU{}}
	r.OS = osName()
	r.Kernel = readTrim("/proc/sys/kernel/osrelease")

	model, vendor, svm, vmx := ParseCPUInfo(readTrim("/proc/cpuinfo"))
	r.CPUModel = model
	r.CPUVendor = vendor
	r.Virtualization = svm || vmx
	r.KernelArgs = readTrim("/proc/cmdline")
	r.IOMMUEnabled = iommuEnabled()

	// 显卡与直通相关信息
	if hasCmd("lspci") {
		if out, err := run("lspci", "-nn"); err == nil {
			gpus := ParseLSPCI(out)
			for i := range gpus {
				if k, err := run("lspci", "-k", "-s", gpus[i].Address); err == nil {
					gpus[i].Driver = ParseKernelDriver(k)
				}
				gpus[i].IOMMUGroup, gpus[i].GroupMates = iommuInfo(gpus[i].Address)
				gpus[i].ACS, gpus[i].AER, gpus[i].ResizableBAR = pciCaps(gpus[i].Address)
			}
			r.GPUs = gpus
		}
	}

	vids := NVidiaVIDPIDs(r.GPUs)
	args := KernelArgsFor(vendor, vids)

	/* BIOS 层 */
	if r.Virtualization {
		ext := "SVM"
		if vmx {
			ext = "VT-x"
		}
		r.add(Item{ID: "cpu.virt", Group: "bios", Title: "CPU 虚拟化扩展", Status: StatusOK,
			Detail: ext + " 已开启", Hint: "AMD: Advanced → CPU Configuration → SVM Mode = Enabled"})
	} else {
		r.add(Item{ID: "cpu.virt", Group: "bios", Title: "CPU 虚拟化扩展", Status: StatusFail,
			Detail: "未检测到 svm / vmx 标志",
			Hint:   "AMD: Advanced → CPU Configuration → SVM Mode = Enabled；Intel: 开启 VT-x",
		})
	}

	if r.IOMMUEnabled {
		r.add(Item{ID: "bios.iommu", Group: "bios", Title: "IOMMU 已启用", Status: StatusOK,
			Detail: fmt.Sprintf("已生成 %d 个 IOMMU 分组", iommuGroupCount())})
	} else {
		r.add(Item{ID: "bios.iommu", Group: "bios", Title: "IOMMU 已启用", Status: StatusWarn,
			Detail:  "内核未检测到 IOMMU 分组",
			Hint:    "BIOS: AMD CBS → NBIO Common Options → IOMMU/Security → IOMMU = Enabled（不要用 Auto）；Intel: VT-d = Enabled。修完内核参数需重启",
			Fixable: true})
	}

	if len(r.GPUs) > 0 {
		rebar, acs, aer := 0, 0, 0
		for _, g := range r.GPUs {
			if g.ResizableBAR {
				rebar++
			}
			if g.ACS {
				acs++
			}
			if g.AER {
				aer++
			}
		}
		total := len(r.GPUs)
		r.add(gpuItem("bios.rebar", "Resizable BAR", rebar, total,
			"BIOS: Advanced → PCI Subsystem Settings → Re-Size BAR Support = Enable"))
		r.add(gpuItem("bios.acs", "ACS Enable", acs, total,
			"BIOS: AMD CBS → NBIO Common Options → PCIE → ACS Enable = Enable（必要时加内核参数 pcie_acs_override=downstream）"))
		r.add(gpuItem("bios.aer", "AER Capability", aer, total,
			"BIOS: AMD CBS → NBIO Common Options → PCIE → Enable AER Cap = Enable"))
	}

	/* 内核参数 */
	hasIOMMUArg := strings.Contains(r.KernelArgs, "amd_iommu=on") ||
		strings.Contains(r.KernelArgs, "intel_iommu=on") ||
		strings.Contains(r.KernelArgs, "iommu=on")
	if hasIOMMUArg && strings.Contains(r.KernelArgs, "iommu=pt") {
		r.add(Item{ID: "kernel.iommu", Group: "kernel", Title: "内核 IOMMU 参数", Status: StatusOK,
			Detail: "已包含 IOMMU 与 passthrough 参数"})
	} else {
		r.add(Item{ID: "kernel.iommu", Group: "kernel", Title: "内核 IOMMU 参数", Status: StatusWarn,
			Detail:  "当前内核参数缺少 " + strings.Join(firstN(args, 2), " "),
			Hint:    "会写入 /etc/default/grub 的 GRUB_CMDLINE_LINUX_DEFAULT",
			Fixable: true})
	}

	if len(vids) > 0 {
		bound := false
		for _, v := range vids {
			if strings.Contains(r.KernelArgs, "vfio-pci.ids="+v) || strings.Contains(r.KernelArgs, v) {
				bound = true
			}
		}
		if bound {
			r.add(Item{ID: "kernel.vfio", Group: "kernel", Title: "VFIO 设备参数", Status: StatusOK,
				Detail: "vfio-pci.ids 已包含 " + strings.Join(vids, ",")})
		} else {
			r.add(Item{ID: "kernel.vfio", Group: "kernel", Title: "VFIO 设备参数", Status: StatusWarn,
				Detail:  "缺少 vfio-pci.ids=" + strings.Join(vids, ","),
				Hint:    "将自动按 lspci 识别出的 NVIDIA 设备 ID 写入内核参数",
				Fixable: true})
		}
	}

	nouvFile := false
	if b, err := os.ReadFile(blacklistFile); err == nil && strings.Contains(string(b), "nouveau") {
		nouvFile = true
	}
	if strings.Contains(r.KernelArgs, "modprobe.blacklist=nouveau") || nouvFile {
		r.add(Item{ID: "kernel.nouveau", Group: "kernel", Title: "nouveau 黑名单", Status: StatusOK,
			Detail: "已通过内核参数和/或 " + blacklistFile + " 屏蔽"})
	} else {
		r.add(Item{ID: "kernel.nouveau", Group: "kernel", Title: "nouveau 黑名单", Status: StatusWarn,
			Detail:  "未屏蔽 nouveau（会抢占直通显卡）",
			Hint:    "将写入 " + blacklistFile + " 与内核参数 modprobe.blacklist=nouveau",
			Fixable: true})
	}

	/* 模块 */
	mods := readTrim(modulesFile)
	want := []string{"vfio", "vfio_pci", "vfio_iommu_type1", "vfio_virqfd"}
	missingMods := make([]string, 0, 4)
	for _, m := range want {
		if !strings.Contains(mods, m) {
			missingMods = append(missingMods, m)
		}
	}
	if len(missingMods) == 0 {
		r.add(Item{ID: "modules.vfio", Group: "modules", Title: "vfio 模块开机加载", Status: StatusOK,
			Detail: modulesFile + " 已配置"})
	} else {
		r.add(Item{ID: "modules.vfio", Group: "modules", Title: "vfio 模块开机加载", Status: StatusWarn,
			Detail:  "缺少: " + strings.Join(missingMods, " "),
			Hint:    "将写入 " + modulesFile + " 并重建 initramfs",
			Fixable: true})
	}

	if out, err := run("lsmod"); err == nil && strings.Contains(out, "vfio_pci") {
		r.add(Item{ID: "modules.loaded", Group: "modules", Title: "vfio_pci 已加载", Status: StatusOK,
			Detail: "lsmod 中可见 vfio_pci"})
	} else {
		r.add(Item{ID: "modules.loaded", Group: "modules", Title: "vfio_pci 已加载", Status: StatusWarn,
			Detail:  "当前未加载（修改模块配置后需重启才生效）",
			Hint:    "会尝试 modprobe vfio_pci",
			Fixable: true})
	}

	/* 软件包 */
	mgr := detectPkgManager()
	if mgr == "" {
		r.add(Item{ID: "pkgs", Group: "packages", Title: "依赖软件包", Status: StatusSkip,
			Detail: "未识别的包管理器（仅支持 deb / rpm 系）"})
	} else {
		missVirt := filterMissing(mgr, virtPackages(mgr))
		missTools := filterMissing(mgr, toolPackages(mgr))
		if len(missVirt) == 0 {
			r.add(Item{ID: "pkgs.virt", Group: "packages", Title: "虚拟化组件", Status: StatusOK,
				Detail: "qemu / libvirt / virtinst 已安装"})
		} else {
			r.add(Item{ID: "pkgs.virt", Group: "packages", Title: "虚拟化组件", Status: StatusFail,
				Detail:  "缺少: " + strings.Join(missVirt, " "),
				Hint:    "安装命令由系统包管理器执行（apt-get / dnf）",
				Fixable: true})
		}
		if len(missTools) == 0 {
			r.add(Item{ID: "pkgs.tools", Group: "packages", Title: "常用工具", Status: StatusOK,
				Detail: "curl / wget / htop / tmux 等已安装"})
		} else {
			r.add(Item{ID: "pkgs.tools", Group: "packages", Title: "常用工具", Status: StatusWarn,
				Detail:  "缺少: " + strings.Join(missTools, " "),
				Hint:    "可选，缺失不影响虚拟化功能",
				Fixable: true})
		}
	}

	/* 服务与权限 */
	active := false
	if out, err := run("systemctl", "is-active", "libvirtd"); err == nil && strings.TrimSpace(out) == "active" {
		active = true
	}
	if !active {
		if out, err := run("systemctl", "is-active", "virtqemud"); err == nil && strings.TrimSpace(out) == "active" {
			active = true
		}
	}
	virshOK := false
	if hasCmd("virsh") {
		if _, err := run("virsh", "-c", "qemu:///system", "list"); err == nil {
			virshOK = true
		} else {
			virshOK = active
		}
	}
	switch {
	case active && virshOK:
		r.add(Item{ID: "service.libvirtd", Group: "service", Title: "libvirtd 服务", Status: StatusOK,
			Detail: "服务运行中，virsh -c qemu:///system 可用"})
	case active:
		r.add(Item{ID: "service.libvirtd", Group: "service", Title: "libvirtd 服务", Status: StatusWarn,
			Detail: "服务运行中，但 virsh 不可用（检查权限/包安装）", Fixable: true})
	default:
		r.add(Item{ID: "service.libvirtd", Group: "service", Title: "libvirtd 服务", Status: StatusFail,
			Detail: "未运行", Hint: "将执行 systemctl enable --now libvirtd", Fixable: true})
	}

	u := currentUser(opts)
	groupFile := readTrim("/etc/group")
	mem := ParseGroupMembers(groupFile, u, []string{"libvirt", "kvm"})
	if u == "" {
		r.add(Item{ID: "user.groups", Group: "service", Title: "用户权限", Status: StatusSkip,
			Detail: "无法确定当前用户"})
	} else if mem["libvirt"] && mem["kvm"] {
		r.add(Item{ID: "user.groups", Group: "service", Title: "用户权限", Status: StatusOK,
			Detail: u + " 已在 libvirt,kvm 组（重新登录 SSH 后生效）"})
	} else {
		miss := make([]string, 0, 2)
		for _, g := range []string{"libvirt", "kvm"} {
			if !mem[g] {
				miss = append(miss, g)
			}
		}
		r.add(Item{ID: "user.groups", Group: "service", Title: "用户权限", Status: StatusWarn,
			Detail:  u + " 不在组: " + strings.Join(miss, ","),
			Hint:    "将执行 usermod -aG libvirt,kvm " + u + "（需重新登录 SSH）",
			Fixable: true})
	}

	if st, err := os.Stat("/dev/kvm"); err == nil && st.Mode()&os.ModeDevice != 0 {
		r.add(Item{ID: "dev.kvm", Group: "service", Title: "/dev/kvm 可用", Status: StatusOK,
			Detail: "KVM 设备存在"})
	} else {
		r.add(Item{ID: "dev.kvm", Group: "service", Title: "/dev/kvm 可用", Status: StatusFail,
			Detail: "未找到 /dev/kvm（检查 BIOS 虚拟化与 kvm 模块）"})
	}

	/* 直通目标 */
	if len(r.GPUs) == 0 {
		r.add(Item{ID: "gpu.found", Group: "gpu", Title: "显卡识别", Status: StatusSkip,
			Detail: "未发现显示 / 3D 控制器（或缺少 lspci）"})
	}
	for _, g := range r.GPUs {
		it := Item{ID: "gpu." + g.Address, Group: "gpu", Title: "GPU " + g.Address + " " + shortName(g.Name)}
		switch g.Driver {
		case "vfio-pci":
			it.Status = StatusOK
			it.Detail = "已绑定 vfio-pci，可直接直通"
		case "":
			it.Status = StatusWarn
			it.Detail = "未加载驱动"
		default:
			it.Status = StatusWarn
			it.Detail = "当前驱动: " + g.Driver + "（用于直通前需绑定 vfio-pci）"
			it.Hint = "确认该卡不用于宿主机显示后，再绑定 vfio-pci"
		}
		if g.IOMMUGroup == "" {
			it.Status = StatusFail
			it.Detail += "；未找到 IOMMU 分组"
		} else {
			it.Detail += "；IOMMU 分组 " + g.IOMMUGroup
			if others := foreignMates(g); len(others) > 0 {
				it.Status = StatusWarn
				it.Detail += "，同组还有: " + strings.Join(others, ",")
				it.Hint = "同组设备会一起被直通；必要时启用 ACS 或加 pcie_acs_override=downstream"
			}
		}
		r.add(it)
	}

	return r
}

func gpuItem(id, title string, have, total int, hint string) Item {
	it := Item{ID: id, Group: "bios", Title: title}
	if have == total {
		it.Status = StatusOK
		it.Detail = fmt.Sprintf("%d/%d 设备已检测到该能力", have, total)
	} else {
		it.Status = StatusWarn
		it.Detail = fmt.Sprintf("仅 %d/%d 设备检测到该能力", have, total)
		it.Hint = hint
	}
	return it
}

func shortName(name string) string {
	name = strings.TrimSpace(name)
	if len(name) > 48 {
		return name[:48] + "…"
	}
	return name
}

// foreignMates 返回同 IOMMU 分组里、与显卡不在同一 slot 的设备。
func foreignMates(g GPU) []string {
	slot := g.Address
	if i := strings.LastIndex(slot, "."); i > 0 {
		slot = slot[:i]
	}
	out := make([]string, 0, 2)
	for _, m := range g.GroupMates {
		ms := m
		if i := strings.LastIndex(ms, "."); i > 0 {
			ms = ms[:i]
		}
		if ms != slot {
			out = append(out, m)
		}
	}
	return out
}

func filterMissing(mgr string, pkgs []string) []string {
	miss := make([]string, 0, len(pkgs))
	for _, p := range pkgs {
		if !pkgInstalled(mgr, p) {
			miss = append(miss, p)
		}
	}
	return miss
}

func firstN(s []string, n int) []string {
	if len(s) < n {
		return s
	}
	return s[:n]
}

/* ---------------- 配置 ---------------- */

func applyFixes(r *Report, opts Options) ([]string, bool) {
	applied := make([]string, 0, 8)
	needsReboot := false

	// 1. 软件包
	if mgr := detectPkgManager(); mgr != "" {
		missing := append(filterMissing(mgr, virtPackages(mgr)), filterMissing(mgr, toolPackages(mgr))...)
		if len(missing) > 0 {
			if mgr == "apt" {
				_, _ = runTimeout(10*time.Minute, "apt-get", "update")
			}
			okPkgs, failed := make([]string, 0, len(missing)), make([]string, 0, 2)
			for _, p := range missing {
				var err error
				if mgr == "apt" {
					_, err = runTimeout(10*time.Minute, "apt-get", "install", "-y",
						"-o", "Dpkg::Options::=--force-confold", p)
				} else {
					_, err = runTimeout(10*time.Minute, dnfCommand(), "install", "-y", p)
				}
				if err != nil {
					failed = append(failed, p)
				} else {
					okPkgs = append(okPkgs, p)
				}
			}
			if len(okPkgs) > 0 {
				applied = append(applied, "安装软件包: "+strings.Join(okPkgs, " "))
			}
			if len(failed) > 0 {
				applied = append(applied, "安装失败（需手动处理）: "+strings.Join(failed, " "))
			}
		}
	}

	// 2. vfio 模块开机加载
	wantMods := "vfio\nvfio_pci\nvfio_iommu_type1\nvfio_virqfd\n"
	if cur := readTrim(modulesFile); !strings.Contains(cur, "vfio_pci") {
		if err := os.MkdirAll(filepath.Dir(modulesFile), 0o755); err == nil {
			if err := os.WriteFile(modulesFile, []byte(wantMods), 0o644); err == nil {
				applied = append(applied, "写入 "+modulesFile)
				needsReboot = true
			}
		}
	}
	if _, err := run("modprobe", "vfio_pci"); err == nil {
		applied = append(applied, "已加载 vfio_pci 模块")
	}

	// 3. nouveau 黑名单
	if _, err := os.Stat(blacklistFile); err != nil {
		if err := os.WriteFile(blacklistFile, []byte("blacklist nouveau\noptions nouveau modeset=0\n"), 0o644); err == nil {
			applied = append(applied, "写入 "+blacklistFile)
			needsReboot = true
		}
	}

	// 4. 内核参数
	if data, err := os.ReadFile(grubFile); err == nil {
		args := KernelArgsFor(r.CPUVendor, NVidiaVIDPIDs(r.GPUs))
		args = append(args, opts.ExtraArgs...)
		newText, added, changed := ParseGrubDefault(string(data), args)
		if changed {
			_ = os.WriteFile(grubFile+".vmworks.bak", data, 0o644)
			if err := os.WriteFile(grubFile, []byte(newText), 0o644); err == nil {
				applied = append(applied, "更新内核参数: "+strings.Join(added, " ")+"（已备份 "+grubFile+".vmworks.bak）")
				needsReboot = true
				if out := regenerateGrub(); out != "" {
					applied = append(applied, out)
				}
			}
		}
	}

	// 5. 重建 initramfs
	if needsReboot {
		switch {
		case hasCmd("update-initramfs"):
			if _, err := runTimeout(5*time.Minute, "update-initramfs", "-u"); err == nil {
				applied = append(applied, "已重建 initramfs")
			}
		case hasCmd("dracut"):
			if _, err := runTimeout(5*time.Minute, "dracut", "-f"); err == nil {
				applied = append(applied, "已重建 initramfs (dracut)")
			}
		}
	}

	// 6. 用户组
	u := currentUser(opts)
	if u != "" {
		groupFile := readTrim("/etc/group")
		mem := ParseGroupMembers(groupFile, u, []string{"libvirt", "kvm"})
		add := make([]string, 0, 2)
		for _, g := range []string{"libvirt", "kvm"} {
			if !mem[g] && groupExists(groupFile, g) {
				add = append(add, g)
			}
		}
		if len(add) > 0 {
			if _, err := run("usermod", "-aG", strings.Join(add, ","), u); err == nil {
				applied = append(applied, "把用户 "+u+" 加入组: "+strings.Join(add, ",")+"（重新登录 SSH 生效）")
			}
		}
	}

	// 7. libvirtd
	if hasCmd("systemctl") {
		if _, err := run("systemctl", "enable", "--now", "libvirtd"); err == nil {
			applied = append(applied, "已启用并启动 libvirtd")
		} else if _, err := run("systemctl", "enable", "--now", "virtqemud.socket"); err == nil {
			applied = append(applied, "已启用并启动 virtqemud.socket")
		}
	}

	// 8. 重启
	if opts.Reboot && needsReboot {
		applied = append(applied, "系统将在 5 秒后重启")
		go func() {
			time.Sleep(5 * time.Second)
			_, _ = run("systemctl", "reboot")
		}()
	}

	return applied, needsReboot
}

func dnfCommand() string {
	if hasCmd("dnf") {
		return "dnf"
	}
	return "yum"
}

// regenerateGrub 依据发行版重建 grub 配置。
func regenerateGrub() string {
	if hasCmd("update-grub") {
		if out, err := runTimeout(2*time.Minute, "update-grub"); err == nil {
			return "已执行 update-grub: " + lastLine(out)
		}
	}
	if hasCmd("grub2-mkconfig") {
		efi := false
		if _, err := os.Stat("/sys/firmware/efi"); err == nil {
			efi = true
		}
		targets := []string{"/boot/grub2/grub.cfg"}
		if efi {
			entries, _ := os.ReadDir("/boot/efi/EFI")
			for _, e := range entries {
				if e.IsDir() {
					targets = append([]string{"/boot/efi/EFI/" + e.Name() + "/grub.cfg"}, targets...)
					break
				}
			}
		}
		for _, t := range targets {
			if out, err := runTimeout(2*time.Minute, "grub2-mkconfig", "-o", t); err == nil {
				return "已执行 grub2-mkconfig -o " + t
			} else if out != "" {
				continue
			}
		}
	}
	if hasCmd("grub-mkconfig") {
		if _, err := runTimeout(2*time.Minute, "grub-mkconfig", "-o", "/boot/grub/grub.cfg"); err == nil {
			return "已执行 grub-mkconfig"
		}
	}
	return "警告: 未能自动重建 grub 配置，请手动执行 update-grub"
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) == 0 {
		return ""
	}
	return strings.TrimSpace(lines[len(lines)-1])
}
