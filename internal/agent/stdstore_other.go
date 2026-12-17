//go:build !linux

package agent

import (
	"context"

	"github.com/zhbmath/vmworks/internal/protocol"
)

// stdPools 非 Linux 平台不维护 /vms /iso /img 标准目录。
func stdPools(_ context.Context) []protocol.Pool { return nil }
