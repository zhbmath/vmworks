package agent

import "testing"

// lspci -Dnn 里带 class code 的设备应解析出地址、型号与 vendor:device。
func TestParseLspciDevices(t *testing.T) {
	out := `0000:00:00.0 Host bridge [0600]: Intel Corporation Device [8086:9a14] (rev 01)
0000:01:00.0 VGA compatible controller [0300]: NVIDIA Corporation GA102 [GeForce RTX 3090] [10de:2204] (rev a1)
0000:02:00.0 Non-Volatile memory controller [0108]: Samsung Electronics Co Ltd NVMe SSD Controller [144d:a80a]
garbage line without class`
	drivers := map[string]string{"0000:01:00.0": "vfio-pci"}
	devs := parseLspciDevices(out, drivers)
	if len(devs) != 3 {
		t.Fatalf("应解析出 3 台设备, got %d: %+v", len(devs), devs)
	}
	gpu := devs[1]
	if gpu.Address != "0000:01:00.0" || gpu.Class != "0300" {
		t.Fatalf("地址 / class 解析错误: %+v", gpu)
	}
	if gpu.VendorID != "10de" || gpu.DeviceID != "2204" {
		t.Fatalf("vendor:device 解析错误: %+v", gpu)
	}
	if gpu.Name != "NVIDIA Corporation GA102 [GeForce RTX 3090]" {
		t.Fatalf("型号解析错误: %q", gpu.Name)
	}
	if gpu.Driver != "vfio-pci" {
		t.Fatalf("驱动解析错误: %q", gpu.Driver)
	}
}

// lsusb 输出应解析出 bus/device 与 vendor:product。
func TestParseLsusbDevices(t *testing.T) {
	out := `Bus 001 Device 001: ID 1d6b:0002 Linux Foundation 2.0 root hub
Bus 001 Device 002: ID 046d:c52b Logitech, Inc. Unifying Receiver`
	devs := parseLsusbDevices(out)
	if len(devs) != 2 {
		t.Fatalf("应解析出 2 个 USB 设备, got %d", len(devs))
	}
	if devs[1].VendorID != "046d" || devs[1].DeviceID != "c52b" {
		t.Fatalf("USB ID 解析错误: %+v", devs[1])
	}
	if devs[1].Name != "Logitech, Inc. Unifying Receiver" {
		t.Fatalf("USB 名称解析错误: %q", devs[1].Name)
	}
	if devs[1].Bus != "001" || devs[1].Device != "002" {
		t.Fatalf("bus/device 解析错误: %+v", devs[1])
	}
}
