package agent

import "os"

// 节点虚拟化平台类型。
const (
	platformPVE     = "pve"     // Proxmox VE（qm / pvesm 工具栈）
	platformLibvirt = "libvirt" // 原生 libvirt（virsh）
	platformNone    = "none"    // 未检测到可纳管的虚拟化平台
)

// detectPlatform 在 agent 启动时探测宿主机用的是哪套虚拟化工具栈：
// 先看是否 PVE（qm 命令 + /etc/pve 配置目录），再退回原生 libvirt（virsh），
// 都没有则视为无平台（只做主机监控）。
func detectPlatform() string {
	if hasBinary("qm") && pveConfigDir() {
		return platformPVE
	}
	if hasBinary("virsh") {
		return platformLibvirt
	}
	return platformNone
}

// pveConfigDir 判断 PVE 的集群配置目录是否存在（用于区分"装了 qm 但没有 PVE"的情况）。
func pveConfigDir() bool {
	if _, err := os.Stat("/etc/pve"); err == nil {
		return true
	}
	return false
}
