package agent

import (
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
	if _, err := storagePoolSteps(protocol.StorageCreateReq{Name: "p", Type: "iscsi", Target: "x"}); err == nil {
		t.Fatal("不支持的类型应报错")
	}
}
