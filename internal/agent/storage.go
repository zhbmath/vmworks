package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/zhbmath/vmworks/internal/protocol"
)

// storagePoolSteps 生成在 libvirt 上新建存储池要执行的 virsh 命令序列。
func storagePoolSteps(req protocol.StorageCreateReq) ([][]string, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("存储池名称不能为空")
	}
	typ := strings.ToLower(strings.TrimSpace(req.Type))
	if typ == "" {
		typ = "dir"
	}
	target := strings.TrimSpace(req.Target)
	switch typ {
	case "dir":
		if target == "" {
			return nil, fmt.Errorf("目录型存储池需要填写目标路径")
		}
		return [][]string{
			{"pool-define-as", name, "dir", "--target", target},
			{"pool-build", name},
			{"pool-start", name},
			{"pool-autostart", name},
		}, nil
	case "logical":
		if target == "" {
			return nil, fmt.Errorf("LVM 存储池需要填写卷组名称")
		}
		return [][]string{
			{"pool-define-as", name, "logical", "--source-name", target},
			{"pool-build", name},
			{"pool-start", name},
			{"pool-autostart", name},
		}, nil
	default:
		return nil, fmt.Errorf("暂只支持 dir（目录）与 logical（LVM 卷组）两种存储池")
	}
}

// runStorageCreate 新建节点存储池：libvirt 走 virsh 定义 / 构建 / 启动，PVE 走 pvesm add dir。
func (s *session) runStorageCreate(ctx context.Context, id string, req protocol.StorageCreateReq) {
	var resp protocol.StorageCreateResp
	if s.a.platform() == platformPVE {
		resp = pveCreateStorage(ctx, req)
	} else {
		resp = createStoragePool(ctx, req)
	}
	s.send(protocol.TypeStorageCreateResp, id, resp)
	s.sendInventory(ctx, "")
}

// createStoragePool 在 libvirt 节点上按步骤创建存储池。
func createStoragePool(ctx context.Context, req protocol.StorageCreateReq) protocol.StorageCreateResp {
	steps, err := storagePoolSteps(req)
	if err != nil {
		return protocol.StorageCreateResp{ExitCode: 1, Output: err.Error()}
	}
	logs := make([]string, 0, len(steps))
	for _, st := range steps {
		out, err := runVirsh(ctx, st...)
		if err != nil {
			logs = append(logs, fmt.Sprintf("%s 失败: %v %s", st[0], err, strings.TrimSpace(out)))
			return protocol.StorageCreateResp{ExitCode: 1, Output: strings.Join(logs, "\n")}
		}
		logs = append(logs, st[0]+" ok")
	}
	return protocol.StorageCreateResp{Output: strings.Join(logs, "\n")}
}

// pveCreateStorage 在 PVE 节点上新建目录型存储。
func pveCreateStorage(ctx context.Context, req protocol.StorageCreateReq) protocol.StorageCreateResp {
	name := strings.TrimSpace(req.Name)
	target := strings.TrimSpace(req.Target)
	if name == "" || target == "" {
		return protocol.StorageCreateResp{ExitCode: 1, Output: "PVE 节点需要填写存储名称与目录路径"}
	}
	if typ := strings.ToLower(strings.TrimSpace(req.Type)); typ != "" && typ != "dir" {
		return protocol.StorageCreateResp{ExitCode: 1, Output: "PVE 节点目前只支持创建目录型存储（dir）"}
	}
	out, err := runPVE(ctx, "pvesm", "add", "dir", name, "--path", target, "--content", "images,iso,vztmpl")
	if err != nil {
		return protocol.StorageCreateResp{ExitCode: 1, Output: strings.TrimSpace(out + " " + err.Error())}
	}
	return protocol.StorageCreateResp{Output: strings.TrimSpace(out)}
}
