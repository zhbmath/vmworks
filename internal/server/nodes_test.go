package server

import (
	"reflect"
	"testing"

	"github.com/zhbmath/vmworks/internal/protocol"
)

// 节点显卡标记：只按 vid:pid 识别 L20（10de:26ba）与 RTX 6000D（10de:2bb9），忽略 ASPEED 等其它显卡。
func TestGpuLabels(t *testing.T) {
	devs := []protocol.PCIDevice{
		{Address: "0000:01:00.0", Class: "0300", VendorID: "10de", DeviceID: "26ba", Name: "NVIDIA Corporation AD102GL [L20]"},
		{Address: "0000:02:00.0", Class: "0302", VendorID: "10de", DeviceID: "2bb9", Name: "NVIDIA Corporation GB202GL [RTX 6000D]"},
		{Address: "0000:03:00.0", Class: "0300", VendorID: "1a03", DeviceID: "2000", Name: "ASPEED Technology, Inc. ASPEED Graphics Family"},
		{Address: "0000:04:00.0", Class: "0300", VendorID: "10de", DeviceID: "2204", Name: "NVIDIA Corporation GA102 [GeForce RTX 3090]"},
		{Address: "0000:05:00.0", Class: "0300", VendorID: "10de", DeviceID: "26ba", Name: "NVIDIA Corporation AD102GL [L20]"},
		{Address: "0000:06:00.0", Class: "0200", VendorID: "8086", DeviceID: "15f3", Name: "Intel Ethernet Controller I225-V"},
	}
	got := gpuLabels(devs)
	want := []string{"L20", "RTX 6000D"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("显卡标记解析错误: got %v, want %v", got, want)
	}
	if labels := gpuLabels(nil); len(labels) != 0 {
		t.Fatalf("没有 PCI 设备时不应产生标记: %v", labels)
	}
}
