package agent

import (
	"context"
	"os/exec"
	"regexp"
	"strings"

	"github.com/zhbmath/vmworks/internal/protocol"
)

var (
	// lspci -Dnn 的一行：0000:01:00.0 VGA compatible controller [0300]: NVIDIA ... [10de:2204] (rev a1)
	reLspciLine = regexp.MustCompile(`^([0-9a-fA-F]{4}:[0-9a-fA-F]{2}:[0-9a-fA-F]{2}\.[0-7])\s+([^\[]+?)\s*\[([0-9a-fA-F]{4})\]:\s*(.*?)\s*\[([0-9a-fA-F]{4}):([0-9a-fA-F]{4})\](.*)$`)
	// lsusb 的一行：Bus 001 Device 002: ID 046d:c52b Logitech, Inc. Unifying Receiver
	reLsusbLine = regexp.MustCompile(`^Bus\s+(\d+)\s+Device\s+(\d+):\s+ID\s+([0-9a-fA-F]{4}):([0-9a-fA-F]{4})\s*(.*)$`)
	// lspci -Dk 的驱动行：Kernel driver in use: vfio-pci
	reLspciDriver = regexp.MustCompile(`^\s+Kernel driver in use:\s*(\S+)`)
)

// collectPCIDevices 采集宿主机 PCI 设备清单（含 class / 型号 / 当前驱动），供前端挑选直通。
func collectPCIDevices(ctx context.Context) []protocol.PCIDevice {
	out, err := runQuiet(ctx, "lspci", "-Dnn")
	if err != nil {
		return nil
	}
	return parseLspciDevices(out, pciDrivers(ctx))
}

// parseLspciDevices 解析 `lspci -Dnn` 的输出。
func parseLspciDevices(out string, drivers map[string]string) []protocol.PCIDevice {
	devs := make([]protocol.PCIDevice, 0, 32)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := reLspciLine.FindStringSubmatch(line)
		if len(m) < 7 {
			continue
		}
		addr := strings.ToLower(m[1])
		devs = append(devs, protocol.PCIDevice{
			Address:   addr,
			Class:     strings.ToLower(m[3]),
			ClassName: strings.TrimSpace(m[2]),
			VendorID:  strings.ToLower(m[5]),
			DeviceID:  strings.ToLower(m[6]),
			Name:      strings.TrimSpace(m[4]),
			Driver:    drivers[addr],
		})
	}
	return devs
}

// pciDrivers 解析 `lspci -Dk`，返回 PCI 地址到当前绑定驱动的映射。
func pciDrivers(ctx context.Context) map[string]string {
	out, err := runQuiet(ctx, "lspci", "-Dk")
	if err != nil {
		return map[string]string{}
	}
	drivers := make(map[string]string)
	addr := ""
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		// 设备首行顶格，缩进行都属于上一台设备
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			if f := strings.Fields(line); len(f) > 0 {
				addr = strings.ToLower(f[0])
			}
			continue
		}
		if m := reLspciDriver.FindStringSubmatch(line); len(m) == 2 && addr != "" {
			drivers[addr] = strings.TrimSpace(m[1])
		}
	}
	return drivers
}

// collectUSBDevices 采集宿主机 USB 设备清单，供前端挑选直通。
func collectUSBDevices(ctx context.Context) []protocol.USBDevice {
	out, err := runQuiet(ctx, "lsusb")
	if err != nil {
		return nil
	}
	return parseLsusbDevices(out)
}

// parseLsusbDevices 解析 `lsusb` 的输出。
func parseLsusbDevices(out string) []protocol.USBDevice {
	devs := make([]protocol.USBDevice, 0, 16)
	for _, line := range strings.Split(out, "\n") {
		m := reLsusbLine.FindStringSubmatch(strings.TrimSpace(line))
		if len(m) < 6 {
			continue
		}
		devs = append(devs, protocol.USBDevice{
			Bus:      m[1],
			Device:   m[2],
			VendorID: strings.ToLower(m[3]),
			DeviceID: strings.ToLower(m[4]),
			Name:     strings.TrimSpace(m[5]),
		})
	}
	return devs
}

// runQuiet 执行一条探测命令，命令缺失或失败时返回空结果而不影响清单采集。
func runQuiet(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}
