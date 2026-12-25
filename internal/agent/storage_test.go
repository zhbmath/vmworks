package agent

import (
	"strings"
	"testing"

	"github.com/zhbmath/vmworks/internal/protocol"
)

// dir 类型应生成 define/build/start/autostart 四步，target 作为 --target。
func TestStoragePoolStepsDir(t *testing.T) {
	steps, err := storagePoolSteps(protocol.StorageCreateReq{Name: "pool1", Type: "dir", Target: "/var/lib/libvirt/images/pool1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 4 {
		t.Fatalf("应生成 4 步，实际 %d: %v", len(steps), steps)
	}
	want := []string{"pool-define-as", "pool1", "dir", "--target", "/var/lib/libvirt/images/pool1"}
	for i, v := range want {
		if steps[0][i] != v {
			t.Fatalf("define 参数错误: %v", steps[0])
		}
	}
	if steps[3][0] != "pool-autostart" {
		t.Fatalf("最后一步应为 pool-autostart: %v", steps)
	}
}

// logical 类型应把 target 当作 --source-name（卷组名）。
func TestStoragePoolStepsLogical(t *testing.T) {
	steps, err := storagePoolSteps(protocol.StorageCreateReq{Name: "vgpool", Type: "logical", Target: "vg0"})
	if err != nil {
		t.Fatal(err)
	}
	if len(steps[0]) != 5 || steps[0][2] != "logical" || steps[0][3] != "--source-name" || steps[0][4] != "vg0" {
		t.Fatalf("logical define 参数错误: %v", steps[0])
	}
}

// 缺少名称 / 路径或类型不支持时应直接报错，而不是下发命令。
func TestStoragePoolStepsInvalid(t *testing.T) {
	if _, err := storagePoolSteps(protocol.StorageCreateReq{Name: "", Target: "/x"}); err == nil {
		t.Fatal("空名称应报错")
	}
	if _, err := storagePoolSteps(protocol.StorageCreateReq{Name: "p", Type: "dir", Target: ""}); err == nil {
		t.Fatal("dir 缺少目标路径应报错")
	}
	if _, err := storagePoolSteps(protocol.StorageCreateReq{Name: "p", Type: "rbd", Target: "x"}); err == nil {
		t.Fatal("不支持的类型应报错")
	}
	if _, err := storagePoolSteps(protocol.StorageCreateReq{Name: "p", Type: "nfs", Target: "/mnt/p"}); err == nil {
		t.Fatal("NFS 缺少服务器与导出路径应报错")
	}
	if _, err := storagePoolSteps(protocol.StorageCreateReq{Name: "p", Type: "fc", Target: "/dev/disk/by-path"}); err == nil {
		t.Fatal("FC 缺少 WWNN/WWPN 应报错")
	}
}

// 三种共享存储应生成正确的 libvirt 池类型与来源参数。
func TestStoragePoolStepsShared(t *testing.T) {
	tests := []struct {
		name      string
		req       protocol.StorageCreateReq
		wantSteps int
		wantFirst string
	}{
		{
			name:      "nfs",
			req:       protocol.StorageCreateReq{Name: "nfs01", Type: "nfs", SourceHost: "10.0.0.8", SourcePath: "/export/vms", Target: "/mnt/nfs01"},
			wantSteps: 4,
			wantFirst: "pool-define-as nfs01 netfs --source-host 10.0.0.8 --source-path /export/vms --target /mnt/nfs01",
		},
		{
			name:      "iscsi",
			req:       protocol.StorageCreateReq{Name: "san01", Type: "iscsi", SourceHost: "10.0.0.9", SourceDevice: "iqn.2026-01.example:vg0", Target: "/dev/disk/by-path"},
			wantSteps: 3,
			wantFirst: "pool-define-as san01 iscsi --source-host 10.0.0.9 --source-dev iqn.2026-01.example:vg0 --target /dev/disk/by-path",
		},
		{
			name:      "fc",
			req:       protocol.StorageCreateReq{Name: "fc01", Type: "fc", AdapterWWNN: "20000024ff123456", AdapterWWPN: "21000024ff123456", Target: "/dev/disk/by-path"},
			wantSteps: 3,
			wantFirst: "pool-define-as fc01 scsi --adapter-wwnn 20000024ff123456 --adapter-wwpn 21000024ff123456 --target /dev/disk/by-path",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			steps, err := storagePoolSteps(tt.req)
			if err != nil {
				t.Fatal(err)
			}
			if len(steps) != tt.wantSteps {
				t.Fatalf("命令步数错误: %v", steps)
			}
			if got := strings.Join(steps[0], " "); got != tt.wantFirst {
				t.Fatalf("define 命令错误:\n got %s\nwant %s", got, tt.wantFirst)
			}
		})
	}
}

// PVE 共享存储应使用 pvesm 原生命令，FC 映射到已有 FC 卷组上的 LVM。
func TestPVEStorageArgsShared(t *testing.T) {
	tests := []struct {
		name string
		req  protocol.StorageCreateReq
		want string
	}{
		{
			name: "nfs",
			req:  protocol.StorageCreateReq{Name: "nfs01", Type: "nfs", SourceHost: "10.0.0.8", SourcePath: "/export/vms"},
			want: "add nfs nfs01 --server 10.0.0.8 --export /export/vms --content images,iso,vztmpl",
		},
		{
			name: "iscsi",
			req:  protocol.StorageCreateReq{Name: "san01", Type: "iscsi", SourceHost: "10.0.0.9:3260", SourceDevice: "iqn.2026-01.example:vg0"},
			want: "add iscsi san01 --portal 10.0.0.9:3260 --target iqn.2026-01.example:vg0",
		},
		{
			name: "fc",
			req:  protocol.StorageCreateReq{Name: "fc01", Type: "fc", SourceName: "vg_fc"},
			want: "add lvm fc01 --vgname vg_fc --content images,rootdir --shared 1",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args, err := pveStorageArgs(tt.req)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(args, " "); got != tt.want {
				t.Fatalf("pvesm 参数错误:\n got %s\nwant %s", got, tt.want)
			}
		})
	}
}
