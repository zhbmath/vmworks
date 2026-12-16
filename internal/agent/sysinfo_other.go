//go:build !linux

package agent

import (
	"errors"
	"os/exec"
)

func kernelVersion() string { return "" }

func memTotalMB() int64 { return 0 }
func memUsedMB() int64  { return 0 }

func diskUsage(string) (totalGB, freeGB int64) { return 0, 0 }

func loadInfo() (uptimeSec int64, load1 float64) { return 0, 0 }

func asExitError(err error, target **exec.ExitError) bool {
	return errors.As(err, target)
}
