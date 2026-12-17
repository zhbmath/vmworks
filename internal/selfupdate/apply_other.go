//go:build !windows

package selfupdate

// CleanupOld 非 Windows 平台直接 rename 覆盖，没有 .old 残留需要清理。
func CleanupOld(string) {}
