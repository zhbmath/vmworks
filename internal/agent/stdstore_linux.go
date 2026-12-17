//go:build linux

package agent

import (
	"context"
	"os"
	"path/filepath"
	"syscall"

	"github.com/zhbmath/vmworks/internal/protocol"
)

// stdDataRoot 是标准存储目录的真实位置。
const stdDataRoot = "/data"

// stdDirSpec 描述一个标准存储目录：/vms -> /data/vms 等。
type stdDirSpec struct {
	name string
	role string
}

var stdDirSpecs = []stdDirSpec{
	{"vms", "qcow2"},
	{"iso", "iso"},
	{"img", "img"},
}

// stdPools 确保 /vms /iso /img 三个标准目录存在（软链到 /data/*），并采集容量。
// 目录结构由 agent 自动维护，因此节点加入后即可直接用这三个路径存放镜像与磁盘。
func stdPools(_ context.Context) []protocol.Pool {
	out := make([]protocol.Pool, 0, len(stdDirSpecs))
	for _, s := range stdDirSpecs {
		out = append(out, ensureStdDir(s))
	}
	return out
}

func ensureStdDir(spec stdDirSpec) protocol.Pool {
	p := protocol.Pool{
		Name:    spec.name,
		Type:    "std",
		Target:  "/" + spec.name,
		Source:  filepath.Join(stdDataRoot, spec.name),
		Managed: false,
	}
	notes := []string{}

	// 1) 真实目录 /data/<name>
	if err := os.MkdirAll(p.Source, 0o755); err != nil {
		p.State = "error"
		p.Note = "创建 " + p.Source + " 失败（agent 需要 root 权限）: " + err.Error()
		return p
	}
	// 2) 根目录软链 /<name> -> /data/<name>
	if fi, err := os.Lstat(p.Target); err != nil {
		if lerr := os.Symlink(p.Source, p.Target); lerr != nil {
			notes = append(notes, "软链创建失败（需要 root）: "+lerr.Error())
		}
	} else if fi.Mode()&os.ModeSymlink == 0 {
		notes = append(notes, "已存在同名真实目录，未改动")
		p.Source = p.Target
	} else if real, rerr := os.Readlink(p.Target); rerr == nil && real != p.Source {
		notes = append(notes, "软链已指向 "+real)
	}

	// 3) 容量（statfs）
	var st syscall.Statfs_t
	if err := syscall.Statfs(p.Source, &st); err != nil {
		p.State = "error"
		p.Note = "读取容量失败: " + err.Error()
		return p
	}
	const gb = 1024 * 1024 * 1024
	total := int64(st.Blocks) * int64(st.Bsize)
	free := int64(st.Bavail) * int64(st.Bsize)
	p.CapacityGB = (total + gb - 1) / gb
	p.AvailGB = free / gb
	p.AllocGB = p.CapacityGB - p.AvailGB
	p.State = "active"
	p.Volumes = listDirVolumes(p.Source, 200)
	if len(notes) > 0 {
		p.Note = joinNotes(notes)
	}
	return p
}

// listDirVolumes 列出目录下的文件（qcow2 / iso / img 等），带实际大小。
func listDirVolumes(dir string, limit int) []protocol.Volume {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]protocol.Volume, 0, len(entries))
	const gb = 1024 * 1024 * 1024
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, ierr := e.Info()
		if ierr != nil {
			continue
		}
		v := protocol.Volume{
			Name:      e.Name(),
			Path:      filepath.Join(dir, e.Name()),
			SizeBytes: info.Size(),
		}
		if ext := filepath.Ext(e.Name()); len(ext) > 1 {
			v.Format = ext[1:]
		}
		v.AllocGB = (info.Size() + gb - 1) / gb
		v.CapacityGB = v.AllocGB
		out = append(out, v)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func joinNotes(notes []string) string {
	out := ""
	for i, n := range notes {
		if i > 0 {
			out += "；"
		}
		out += n
	}
	return out
}
