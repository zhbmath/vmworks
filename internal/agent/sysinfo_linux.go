//go:build linux

package agent

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func kernelVersion() string {
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		return strings.TrimSpace(string(b))
	}
	return ""
}

func memTotals() (totalMB, usedMB int64) {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	var totalKB, availKB int64
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		v, _ := strconv.ParseInt(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			totalKB = v
		case "MemAvailable:":
			availKB = v
		}
	}
	totalMB = totalKB / 1024
	if availKB > 0 {
		usedMB = (totalKB - availKB) / 1024
	}
	return totalMB, usedMB
}

func memTotalMB() int64 { t, _ := memTotals(); return t }
func memUsedMB() int64  { _, u := memTotals(); return u }

func diskUsage(path string) (totalGB, freeGB int64) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0
	}
	bs := int64(st.Bsize)
	return int64(st.Blocks) * bs / (1 << 30), int64(st.Bavail) * bs / (1 << 30)
}

func loadInfo() (uptimeSec int64, load1 float64) {
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(b))
		if len(fields) > 0 {
			f, _ := strconv.ParseFloat(fields[0], 64)
			uptimeSec = int64(f)
		}
	}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		fields := strings.Fields(string(b))
		if len(fields) > 0 {
			load1, _ = strconv.ParseFloat(fields[0], 64)
		}
	}
	return uptimeSec, load1
}

func asExitError(err error, target **exec.ExitError) bool {
	return errors.As(err, target)
}
