//go:build !linux

package hostprep

// 非 Linux 平台不提供宿主机直通环境检查与配置。
func collect(opts Options) *Report {
	return &Report{
		CheckedAt: nowUnix(),
		Supported: false,
		Message:   "宿主机环境检查仅支持 Linux（debian/ubuntu/centos/rocky）",
		GPUs:      []GPU{},
		Items:     []Item{},
	}
}

func applyFixes(r *Report, opts Options) ([]string, bool) {
	return nil, false
}
