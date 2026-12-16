package hostprep

import (
	"strings"
	"testing"
)

const amdCPUInfo = `processor	: 0
vendor_id	: AuthenticAMD
model name	: AMD EPYC 7543 32-Core Processor
flags		: fpu vme de pse tsc msr pae mce cx8 apic sep svm npt
`

const intelCPUInfo = `processor	: 0
vendor_id	: GenuineIntel
model name	: Intel(R) Xeon(R) Gold 6338 CPU @ 2.00GHz
flags		: fpu vme de pse tsc msr vmx ssse3
`

func TestParseCPUInfo(t *testing.T) {
	model, vendor, svm, vmx := ParseCPUInfo(amdCPUInfo)
	if vendor != "amd" || !svm || vmx {
		t.Fatalf("AMD 解析错误: %s %v %v", vendor, svm, vmx)
	}
	if !strings.Contains(model, "EPYC") {
		t.Fatalf("型号解析错误: %q", model)
	}

	model, vendor, svm, vmx = ParseCPUInfo(intelCPUInfo)
	if vendor != "intel" || svm || !vmx {
		t.Fatalf("Intel 解析错误: %s %v %v", vendor, svm, vmx)
	}
	if !strings.Contains(model, "Xeon") {
		t.Fatalf("型号解析错误: %q", model)
	}

	// 虚拟化里 flags 可能不含 vmx/svm，仍应通过 vendor_id 判断厂商
	model, vendor, svm, vmx = ParseCPUInfo(`vendor_id	: GenuineIntel
model name	: Intel(R) Core(TM) i7-7700 CPU @ 3.60GHz
flags		: fpu vme de pse tsc
`)
	if vendor != "intel" || svm || vmx {
		t.Fatalf("嵌套虚拟化环境厂商判断错误: %s %v %v", vendor, svm, vmx)
	}
	if !strings.Contains(model, "i7-7700") {
		t.Fatalf("型号解析错误: %q", model)
	}
}

func TestParseLSPCI(t *testing.T) {
	out := `00:00.0 Host bridge [0600]: Intel Corporation Device [8086:09a2]
01:00.0 VGA compatible controller [0300]: NVIDIA Corporation GA102 [L20] [10de:26ba] (rev a1)
01:00.1 Audio device [0403]: NVIDIA Corporation Device [10de:1aef]
41:00.0 3D controller [0302]: NVIDIA Corporation GB100 [RTX 6000D] [10DE:2BB9] (rev a1)
`
	gpus := ParseLSPCI(out)
	if len(gpus) != 2 {
		t.Fatalf("应解析出 2 块显卡，实际 %d: %+v", len(gpus), gpus)
	}
	if gpus[0].Address != "01:00.0" || gpus[0].VIDPID != "10de:26ba" {
		t.Fatalf("第一块显卡解析错误: %+v", gpus[0])
	}
	if gpus[1].Address != "41:00.0" || gpus[1].VIDPID != "10de:2bb9" {
		t.Fatalf("第二块显卡解析错误（大小写/VID 处理）: %+v", gpus[1])
	}
	if !strings.Contains(gpus[0].Name, "NVIDIA") {
		t.Fatalf("名称解析错误: %q", gpus[0].Name)
	}
}

func TestParseKernelDriver(t *testing.T) {
	out := `01:00.0 VGA compatible controller: NVIDIA Corporation Device
	Subsystem: NVIDIA Corporation Device
	Kernel driver in use: vfio-pci
	Kernel modules: nouveau, nvidiafb
`
	if got := ParseKernelDriver(out); got != "vfio-pci" {
		t.Fatalf("驱动解析错误: %q", got)
	}
}

func TestMergeKernelArgs(t *testing.T) {
	merged, added := MergeKernelArgs("quiet splash amd_iommu=on", []string{"amd_iommu=on", "iommu=pt", "vfio-pci.ids=10de:26ba"})
	if len(added) != 2 {
		t.Fatalf("应新增 2 个参数，实际 %v", added)
	}
	if merged != "quiet splash amd_iommu=on iommu=pt vfio-pci.ids=10de:26ba" {
		t.Fatalf("合并结果错误: %q", merged)
	}

	// 已有同名键时不重复追加
	_, added = MergeKernelArgs("vfio-pci.ids=10de:1aef", []string{"vfio-pci.ids=10de:26ba"})
	if len(added) != 0 {
		t.Fatalf("同键参数不应重复追加: %v", added)
	}
}

func TestKernelArgsFor(t *testing.T) {
	amd := KernelArgsFor("amd", []string{"10de:26ba"})
	want := []string{"amd_iommu=on", "iommu=pt", "vfio-pci.ids=10de:26ba", "modprobe.blacklist=nouveau"}
	if strings.Join(amd, " ") != strings.Join(want, " ") {
		t.Fatalf("AMD 参数错误: %v", amd)
	}
	intel := KernelArgsFor("intel", nil)
	if intel[0] != "intel_iommu=on" {
		t.Fatalf("Intel 参数错误: %v", intel)
	}
}

func TestParseGrubDefault(t *testing.T) {
	src := `GRUB_DEFAULT=0
GRUB_TIMEOUT=5
GRUB_CMDLINE_LINUX_DEFAULT="quiet splash"
GRUB_CMDLINE_LINUX=""
`
	out, added, changed := ParseGrubDefault(src, []string{"amd_iommu=on", "iommu=pt"})
	if !changed || len(added) != 2 {
		t.Fatalf("应发生修改: changed=%v added=%v", changed, added)
	}
	if !strings.Contains(out, `GRUB_CMDLINE_LINUX_DEFAULT="quiet splash amd_iommu=on iommu=pt"`) {
		t.Fatalf("写回内容错误:\n%s", out)
	}

	// 已存在时不修改
	out2, _, changed2 := ParseGrubDefault(out, []string{"amd_iommu=on"})
	if changed2 || out2 != out {
		t.Fatal("参数已存在时不应修改 grub 文件")
	}
}

func TestParseGroupMembers(t *testing.T) {
	groupFile := `root:x:0:
kvm:x:108:user
libvirt:x:109:other
`
	got := ParseGroupMembers(groupFile, "user", []string{"libvirt", "kvm"})
	if !got["kvm"] || got["libvirt"] {
		t.Fatalf("用户组解析错误: %+v", got)
	}
}

func TestNVidiaVIDPIDs(t *testing.T) {
	gpus := []GPU{
		{VIDPID: "10de:26ba"},
		{VIDPID: "10de:26ba"},
		{VIDPID: "1002:731f"},
		{VIDPID: "10de:2bb9"},
	}
	got := NVidiaVIDPIDs(gpus)
	if len(got) != 2 || got[0] != "10de:26ba" || got[1] != "10de:2bb9" {
		t.Fatalf("NVIDIA 设备 ID 提取错误: %v", got)
	}
}

func TestFormatText(t *testing.T) {
	r := &Report{
		Supported: true, OS: "Ubuntu 22.04", Kernel: "6.8.0", CPUModel: "EPYC", CPUVendor: "amd",
		Items:   []Item{{ID: "a", Title: "测试项", Status: StatusWarn, Detail: "缺少参数", Hint: "补齐"}},
		Applied: []string{"写入 /etc/modules-load.d/vfio.conf"},
	}
	r.finish()
	out := FormatText(r)
	for _, want := range []string{"[WARN]", "测试项", "缺少参数", "补齐", "本次已执行", "警告 1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("输出缺少 %q:\n%s", want, out)
		}
	}
}
