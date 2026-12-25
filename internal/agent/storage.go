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
	case "nfs", "netfs":
		host := strings.TrimSpace(req.SourceHost)
		path := strings.TrimSpace(req.SourcePath)
		if host == "" || path == "" || target == "" {
			return nil, fmt.Errorf("NFS 存储池需要填写服务器、导出路径与本地挂载路径")
		}
		return [][]string{
			{"pool-define-as", name, "netfs", "--source-host", host, "--source-path", path, "--target", target},
			{"pool-build", name},
			{"pool-start", name},
			{"pool-autostart", name},
		}, nil
	case "iscsi":
		host := strings.TrimSpace(req.SourceHost)
		iqn := strings.TrimSpace(req.SourceDevice)
		if host == "" || iqn == "" || target == "" {
			return nil, fmt.Errorf("iSCSI 存储池需要填写门户地址、目标 IQN 与设备路径")
		}
		return [][]string{
			{"pool-define-as", name, "iscsi", "--source-host", host, "--source-dev", iqn, "--target", target},
			{"pool-start", name},
			{"pool-autostart", name},
		}, nil
	case "fc":
		wwnn := strings.TrimSpace(req.AdapterWWNN)
		wwpn := strings.TrimSpace(req.AdapterWWPN)
		if wwnn == "" || wwpn == "" || target == "" {
			return nil, fmt.Errorf("FC 存储池需要填写 HBA 的 WWNN、WWPN 与设备路径")
		}
		return [][]string{
			{"pool-define-as", name, "scsi", "--adapter-wwnn", wwnn, "--adapter-wwpn", wwpn, "--target", target},
			{"pool-start", name},
			{"pool-autostart", name},
		}, nil
	default:
		return nil, fmt.Errorf("不支持的存储类型 %q", typ)
	}
}

// runStorageCreate 新建节点存储池：libvirt 走 virsh，PVE 走 pvesm。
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

// pveStorageArgs 生成 PVE 原生存储配置命令；FC 复用已有 FC LUN 上的卷组。
func pveStorageArgs(req protocol.StorageCreateReq) ([]string, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, fmt.Errorf("存储名称不能为空")
	}
	typ := strings.ToLower(strings.TrimSpace(req.Type))
	if typ == "" {
		typ = "dir"
	}
	switch typ {
	case "dir":
		target := strings.TrimSpace(req.Target)
		if target == "" {
			return nil, fmt.Errorf("PVE 目录型存储需要填写目录路径")
		}
		return []string{"add", "dir", name, "--path", target, "--content", "images,iso,vztmpl"}, nil
	case "nfs", "netfs":
		host := strings.TrimSpace(req.SourceHost)
		path := strings.TrimSpace(req.SourcePath)
		if host == "" || path == "" {
			return nil, fmt.Errorf("PVE NFS 存储需要填写服务器与导出路径")
		}
		return []string{"add", "nfs", name, "--server", host, "--export", path, "--content", "images,iso,vztmpl"}, nil
	case "iscsi":
		portal := strings.TrimSpace(req.SourceHost)
		iqn := strings.TrimSpace(req.SourceDevice)
		if portal == "" || iqn == "" {
			return nil, fmt.Errorf("PVE iSCSI 存储需要填写门户地址与目标 IQN")
		}
		return []string{"add", "iscsi", name, "--portal", portal, "--target", iqn}, nil
	case "fc":
		vg := strings.TrimSpace(req.SourceName)
		if vg == "" {
			return nil, fmt.Errorf("PVE FC 存储需要填写已建在 FC LUN 上的卷组名称")
		}
		return []string{"add", "lvm", name, "--vgname", vg, "--content", "images,rootdir", "--shared", "1"}, nil
	default:
		return nil, fmt.Errorf("PVE 节点不支持的存储类型 %q", typ)
	}
}

// pveCreateStorage 在 PVE 节点上新建目录或共享存储。
func pveCreateStorage(ctx context.Context, req protocol.StorageCreateReq) protocol.StorageCreateResp {
	args, err := pveStorageArgs(req)
	if err != nil {
		return protocol.StorageCreateResp{ExitCode: 1, Output: err.Error()}
	}
	out, err := runPVE(ctx, "pvesm", args...)
	if err != nil {
		return protocol.StorageCreateResp{ExitCode: 1, Output: strings.TrimSpace(out + " " + err.Error())}
	}
	return protocol.StorageCreateResp{Output: strings.TrimSpace(out)}
}
