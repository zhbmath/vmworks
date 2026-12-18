package server

import (
	"reflect"
	"testing"

	"github.com/zhbmath/vmworks/internal/protocol"
)

// 节点显卡标记：从 PCI 设备里识别 RTX 6000D / L20，忽略非显卡设备。
func TestGpuLabels(t *testing.T) {
	devs := []protocol.PCIDevice{
		{Address: "0000:01:00.0", Class: "0300", Name: "NVIDIA Corporation GB202GL [RTX 6000D]"},
		{Address: "0000:02:00.0", Class: "0302", Name: "NVIDIA Corporation AD102GL [L20]"},
		{Address: "0000:03:00.0", Class: "0300", Name: "NVIDIA Corporation GA102 [GeForce RTX 3090]"},
		{Address: "0000:04:00.0", Class: "0200", Name: "Intel Corporation Ethernet Controller I225-V"},
		{Address: "0000:05:00.0", Class: "0300", Name: "NVIDIA Corporation AD102GL [L20]"},
	}
	got := gpuLabels(devs)
	want := []string{"RTX 6000D", "L20", "NVIDIA"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("显卡标记解析错误: got %v, want %v", got, want)
	}
	if labels := gpuLabels(nil); len(labels) != 0 {
		t.Fatalf("没有 PCI 设备时不应产生标记: %v", labels)
	}
}
