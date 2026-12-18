<p align="center"><img src="docs/logo.png" alt="vmworks" width="132" /></p>

# vmworks

简单实用、高性能的虚拟机（VM）管理平台。基于 Go 的 **server-agent** 架构：

- **服务端**只有一个静态单文件：内置中英文 Web 控制台、各平台节点代理程序、集群状态（单个 SQLite 文件），不用另外装数据库；
- **节点代理**只有一个静态单文件：默认**主动外连**服务端（WebSocket），节点**无需开放任何入站端口**；实在连不出去的节点，也可以反过来由服务端连入；
- 一台服务端可以纳管上千台宿主机，`curl | sh` 一条命令装好节点即可纳管。

> [English README](README.md) | 中文 | [更新记录](CHANGELOG.md)

---

## 特性

| 能力 | 说明 |
| --- | --- |
| 单文件部署 | `CGO_ENABLED=0` 静态编译，服务端 / 代理各一个二进制 |
| 简写启动 | `./vmworks --addr 192.168.0.1:8008` 前台直接跑，适合临时测试（Ctrl-C 退出） |
| 本地安装 | `./vmworks --install --addr 192.168.0.1:8008` 创建管理员账号，并把程序注册为系统服务（Windows 服务 / Linux systemd unit）且设为开机自启 |
| 一键部署 | `bash <(curl -fsSL https://raw.githubusercontent.com/zhbmath/vmworks/main/scripts/install.sh)`（脚本见 `scripts/install.sh`） |
| 节点纳管 | 控制台「添加节点」生成接入令牌 → 节点上执行一条安装命令 → agent 主动连回，无需开端口 |
| 自动升级 | agent 连上服务端即比对版本（之后每小时复查），发现与服务端不一致时自动从 `/dl/` 下载同版本二进制、自检通过后替换自身并重启（`--auto-update=false` 可关闭） |
| 服务端自升级 | 服务端启动 45 秒后查询 GitHub Releases `/releases/latest`，之后按控制台设置的周期（每天 / 每周 / 手动，另有「立即检查」）；发现更高版本时下载本平台二进制、`--version` 自检后替换并重启，`--auto-update=false` 关闭 |
| 虚拟机清单 | 自动采集 libvirt / KVM 虚拟机（名称、状态、vCPU、内存、IP、VNC 端口、磁盘路径） |
| 开关机 | 开机 / 关机 / 重启 / 强制停止 / 暂停 / 恢复，均通过 agent 在宿主机执行 |
| 虚机生命周期 | 创建虚拟机（virt-install，qcow2 + virtio + 指定网桥/ISO）、删除定义、销毁、彻底删除（连同 qcow2 磁盘文件） |
| 存储模块 | 数据中心「存储」：libvirt 存储池（dir / logical / netfs / fs）+ 宿主机本地目录、LVM 卷组、NFS 挂载探测 |
| 标准目录 | 节点接入后 agent 自动准备 `/vms` → `/data/vms`、`/iso` → `/data/iso`、`/img` → `/data/img` 三个标准目录，存储页展示各自容量 / 已用 / 剩余与系统盘用量；创建虚机默认把 qcow2 落到 `/vms` |
| 网络模块 | 数据中心「网络」：libvirt 网络（virbr0 / NAT）与内核网桥（br0 等）探测，并列出挂在每个网桥上的虚拟机；每个网桥标注**用途**（管理网络 BMC / 存储网络 / 计算网络 / 业务网络），按网桥名称自动识别 |
| 分层存储 / 网络 | 左侧树在数据中心（全部节点汇总）与节点（该节点的存储池 / 网桥 / 接口）两级挂「存储」「网络」；虚机不占用树层级，其磁盘（映射回存储池 / 实际大小）与网卡（含宿主机侧 vnet 接口）在主操作区的「存储」「网络」标签中查看 |
| Guest Agent | 探测虚机是否已配置 qemu-guest-agent 通道、guest 内是否在运行，并按 Linux / Windows 给出安装与配置流程；通过 `guest-get-osinfo` 自动获取 guest 的操作系统名称与版本（如 Ubuntu 22.04.3 LTS / Windows 11 Pro），虚机概要直接显示，也可点「探测系统信息」手动刷新 |
| 一键开 RDP | 桌面版 Linux 虚机可通过 guest-agent 在 guest 内执行 `grdctl`，为用户生成 TLS 证书并开启 GNOME Remote Desktop（空密码、3389），无需 xrdp，直接 mstsc 连接，成功后自动写入虚机 RDP 连接参数 |
| 远程终端 | 宿主机 Shell 与虚拟机 SSH 终端，都在浏览器内直接打开，流量经 agent 隧道穿透 |
| 多协议连接 | 为每台虚机生成 **SSH / RDP / VNC / SPICE / RustDesk** 的连接地址与客户端命令，可下载 `.rdp` 文件；VNC 可一键下载 `.vnc` 文件直接调起本地 UltraVNC Viewer。虚机「连接」页把**连接方式**（协议卡片，说明压成单行）与**连接设置**（地址/端口/账号/密码 + 虚机 IP/OS）合并在一页，保存即写入连接参数 |
| 中英文界面 | 控制台一键切换中文 / English |
| PVE 风格布局 | 左侧服务器树（数据中心 → 节点 → 虚拟机）+ 中间标签页工作区 + 底部任务 / 集群日志面板 |
| 环境自检 | `--install` / 安装脚本自动检查 IOMMU、VFIO、qemu/libvirt、内核参数；`host-prepare` 一键补齐 |
| 只读 MCP | 默认关闭，`--mcp` 开启后可用 Bearer Token 把集群接进 Claude Code 等 MCP 客户端 |
| 审计事件 | 登录、节点上下线、命令执行、虚机操作全部记录在案 |

## 架构

```mermaid
flowchart LR
  subgraph Browser[浏览器]
    UI[Web 控制台<br/>中英文 / xterm 风格终端]
  end

  subgraph S[服务端 vmworks]
    WEB[HTTP + WebSocket API]
    HUB[连接中心 Hub]
    DB[(SQLite<br/>单文件)]
    EMB[内置 agent 二进制<br/>+ 前端资源]
  end

  subgraph N1[节点 A · KVM/libvirt]
    A1[vmworks-agent]
    V1[虚拟机 ...]
  end

  subgraph N2[节点 B]
    A2[vmworks-agent]
    V2[虚拟机 ...]
  end

  UI <-->|HTTPS/WS| WEB
  WEB --> HUB
  WEB --> DB
  EMB -.下载/安装.-> A1
  A1 -->|主动外连 WSS| HUB
  A2 -->|主动外连 WSS| HUB
  A1 -->|virsh / PTY / TCP| V1
  A2 -->|virsh / PTY / TCP| V2
```

- 控制面全部走一条 WebSocket：`hello` / `heartbeat` / `inventory` 是控制消息，终端与 TCP 隧道走二进制帧（`[1B 流ID长度][流ID][数据]`），单连接多路复用。
- 终端与 SSH 都由**节点代理**发起真实连接，所以服务端不需要能直连虚拟机网络。

## 快速开始

### 1. 两种启动方式

```bash
# 临时测试：前台直接运行，Ctrl-C 退出
./vmworks --addr 192.168.0.1:8008

# 正式安装：创建管理员账号 + 注册系统服务 + 开机自启，随后立即返回
./vmworks --install --addr 192.168.0.1:8008
```

`--install` 在 Windows 上通过服务管理器注册 `vmworks` 服务（`sc query vmworks` 查看；服务以
`--service` 由 SCM 托管，日志写入 `<数据目录>\vmworks.log`），
在 Linux 上写入 `/etc/systemd/system/vmworks.service` 并执行 `systemctl enable --now vmworks`。

终端输出示例：

```
============================================================
 vmworks 已安装并启动 / installed and running
------------------------------------------------------------
  登录地址 Console : http://192.168.0.1:8008
  用户名 User     : admin
  密码   Password : 9DjsL3Ujnsum49vX
  数据目录 Data   : /var/lib/vmworks
------------------------------------------------------------
 请登录后立即修改密码 / please change the password after login
============================================================
 宿主机环境     : 通过 3 · 警告 5 · 失败 2（vmworks host-check 查看详情，vmworks host-prepare 自动配置）
------------------------------------------------------------
  [x] 虚拟化组件: 缺少: qemu-system-x86 libvirt-daemon-system libvirt-clients virtinst
  [x] libvirtd 服务: 未运行
  [x] /dev/kvm 可用: 未找到 /dev/kvm（检查 BIOS 虚拟化与 kvm 模块）
  [!] 内核 IOMMU 参数: 当前内核参数缺少 amd_iommu=on iommu=pt
------------------------------------------------------------
```

> 安装结束时顺带做的这份**只读**环境体检不会改动系统；想让它自动补齐，见下文[宿主机环境检查与一键配置](#宿主机环境检查与一键配置)。

### 2. 一键部署（systemd 托管）

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/zhbmath/vmworks/main/scripts/install.sh)
# 或指定监听地址 / 数据目录 / 开启 MCP
bash <(curl -fsSL https://raw.githubusercontent.com/zhbmath/vmworks/main/scripts/install.sh) --addr 0.0.0.0:8008 --data-dir /var/lib/vmworks --mcp
```

脚本会：下载对应架构的 `vmworks` → 安装到 `/usr/local/bin/vmworks` → 执行 `vmworks init` 初始化并打印密码 →
写入 `/etc/systemd/system/vmworks.service` → `systemctl enable --now vmworks`。

**不想用脚本？直接下载二进制更简单：**

```bash
curl -fL -o vmworks https://github.com/zhbmath/vmworks/releases/latest/download/vmworks-linux-amd64
chmod +x vmworks
sudo ./vmworks --install --addr 0.0.0.0:8008
```

ARM 机器把 `amd64` 换成 `arm64`；Windows 用
`https://github.com/zhbmath/vmworks/releases/latest/download/vmworks-windows-amd64.exe`
（下载后执行 `.\vmworks.exe --install --addr 0.0.0.0:8008`）。

> 脚本路径为 GitHub 仓库里的 `scripts/install.sh`（`main` 分支 raw 地址）；
> 二进制下载源固定为 GitHub Releases（`VMWORKS_DL` 可覆盖，例如指向自建镜像）。

### 3. 添加节点

控制台 → **节点** → **添加节点** → 填名字 → 复制生成的命令，在宿主机上以 root 执行：

```bash
curl -fsSL http://192.168.0.1:8008/install.sh | sudo sh -s -- \
  --server http://192.168.0.1:8008 --token <接入令牌>
```

命令会下载本服务端内置的 agent（`/dl/vmworks-agent-linux-amd64`）、安装为 systemd 服务 `vmworks-agent`，
agent 随后主动连回服务端，节点几秒内变为**在线**。

节点只需满足：能访问服务端端口（默认 8008）；想采集虚拟机则安装 `libvirt-clients`（提供 `virsh`）。

### 4. 自动升级

服务端与 agent 都会自己跟随发布版本，不需要额外写定时任务：

| 组件 | 触发时机 | 版本来源 | 重启方式 |
| --- | --- | --- | --- |
| 服务端 | 启动 45 秒后一次，之后按控制台设置的周期（每天 / 每周 / 手动） | GitHub Releases `latest`（`--update-repo`） | Windows：服务方式用延时脚本 `sc start`，前台运行由脚本重新拉起；Linux：systemd `Restart=always` / 自行 fork |
| 节点 agent | 每次连上服务端收到 `welcome`，之后每小时 | 所连接的服务端 `/dl/` | systemd 托管则直接退出重启，否则自行 fork |

服务端的检查周期在「设置 → 版本更新」里选：**每天 / 每周 / 手动**，并可按「立即检查」当场比对一次；
面板同时显示当前版本、最新版本与上次检查结果（成功/失败原因），不必再翻日志。
「设置」页里的**版本号本身也是按钮**，点开随时向 GitHub Releases 查询最新 tag（无需等周期）。

```bash
./vmworks --install --addr 0.0.0.0:8008     # 默认开启自动升级，周期默认每天
./vmworks --auto-update=false               # 关闭
./vmworks --update-mode=weekly --update-repo=zhbmath/vmworks   # 首次启动的初始周期
vmworks-agent --server http://srv:8008 --token <t> --auto-update=false
```

替换前一律先执行新二进制的 `--version` 自检，必须包含目标版本号才会替换，下载到错版本或半截文件
不会破坏现有安装；`dev` 构建不参与自动升级。完整历史见 [CHANGELOG.md](CHANGELOG.md)。

## 宿主机环境检查与一键配置

`./vmworks --install ...`（以及 `scripts/install.sh`、节点安装脚本）在装完服务后会自动跑一次**只读**体检，
把 BIOS / 内核 / 软件包三个层面的问题列出来；要真正落实，有下面几种方式：

| 方式 | 命令 | 说明 |
| --- | --- | --- |
| 服务端本机检查 | `vmworks host-check [--json]` | 只读，逐项输出 `[ OK ] / [WARN] / [FAIL] / [SKIP]` |
| 服务端本机配置 | `vmworks host-prepare [--reboot] [--host-user U] [--kargs a,b]` | 装包、写内核参数与模块、加组、启动 libvirtd |
| 节点本机检查 | `vmworks-agent prepare` | agent 内置同一套逻辑，不依赖服务端 |
| 节点本机配置 | `vmworks-agent prepare --apply [--reboot]` | 同上，执行修复 |
| 节点安装脚本 | `curl .../install.sh \| sudo sh -s -- --server ... --token ... --prepare` | 装完 agent 立刻执行 `prepare --apply` |
| 服务端安装脚本 | `scripts/install.sh --host-prepare` | 装完服务端立刻执行 `host-prepare` |
| 控制台 | 节点 → 详情 → 「环境检查」/「一键配置」 | 经 WebSocket 下发，可逐台节点处理 |

检查项与自动化能力：

| 分组 | 检查项 | 自动修复 |
| --- | --- | --- |
| BIOS | CPU 虚拟化（SVM / VT-x）、IOMMU 分组、Re-Size BAR、ACS、AER | 否，只检查并给出 BIOS 菜单路径 |
| 内核 | `amd_iommu=on` / `intel_iommu=on` + `iommu=pt`、`vfio-pci.ids=`、nouveau 黑名单 | 是，写入 `/etc/default/grub` 并重建 grub / initramfs |
| 模块 | `/etc/modules-load.d/vfio.conf`（vfio、vfio_pci、vfio_iommu_type1、vfio_virqfd）、vfio_pci 是否已加载 | 是 |
| 软件包 | qemu-system-x86、libvirt-daemon-system、libvirt-clients、bridge-utils、virtinst（rpm 系为 qemu-kvm、libvirt、virt-install…），以及 curl / wget / vim / htop / tmux 等 | 是，apt-get 或 dnf |
| 服务 | libvirtd / virtqemud、`virsh -c qemu:///system list`、用户在 `libvirt,kvm` 组、`/dev/kvm` | 是，`usermod -aG` + `systemctl enable --now` |
| 直通 | 每块 GPU 的 VID:PID、当前驱动、IOMMU 分组与同组设备 | 否，给出绑定建议 |

要点：

- 显卡 ID 由 `lspci -nn` 现场识别（例如 L20 `10de:26ba`、RTX 6000D `10de:2bb9`），再按 CPU 厂商选 `amd_iommu` 或 `intel_iommu`；
- 改内核参数前先备份 `/etc/default/grub.vmworks.bak`，随后 `update-grub` / `grub2-mkconfig`，并 `update-initramfs -u`（rpm 系 `dracut -f`）；
- 内核参数、模块、initramfs 的改动都需要**重启**才生效，报告里会标记 `needs_reboot`，只有显式加 `--reboot` 才会自动重启；
- BIOS 项（Re-Size BAR、IOMMU 不要用 Auto、ACS、AER）无法由软件修改，报告只给菜单路径：`Advanced → PCI Subsystem Settings → Re-Size BAR Support`、`Advanced → CPU Configuration → SVM Mode`、`AMD CBS → NBIO Common Options → IOMMU/Security → IOMMU`、`AMD CBS → NBIO Common Options → PCIE → ACS Enable / Enable AER Cap`；
- 非 Linux 平台（Windows / macOS）直接返回「宿主机环境检查仅支持 Linux」。

## 支持的协议

每台虚拟机在「连接」里会给出下列协议的连接方式：

| 协议 | 端口默认值 | 控制台提供 |
| --- | --- | --- |
| SSH | 22 | `ssh://` 地址、客户端命令、**网页终端**（经 agent 隧道 + `x/crypto/ssh`） |
| RDP | 3389 | `rdp://` 地址、`mstsc` 命令、下载 `.rdp` 文件 |
| VNC | 取自 libvirt 显示配置（通常 5900） | `vnc://` 地址、`vncviewer` 命令 |
| SPICE | 5930 | `spice://` 地址、`remote-viewer` 命令 |
| RustDesk | — | RustDesk ID（在连接设置中填写） |

另外提供 WebSocket ↔ TCP 隧道：

```
ws(s)://<server>/api/vms/<vm-id>/tunnel?proto=vnc&host=<ip>&port=5900
```

可用于把 VNC / RDP / SPICE 的原始字节流透传到浏览器侧客户端（例如自建的 noVNC 前端）。

## 支持的平台

- **服务端**：Linux（amd64 / arm64）、macOS、Windows；发行版验证 debian / ubuntu / centos / rocky。
- **节点代理**：Linux（amd64 / arm64，KVM/libvirt 场景）；Windows / macOS 可运行但仅主机级能力（无 libvirt）。
- 服务端内置 `linux/amd64` 与 `linux/arm64` 两个代理，其它平台可从 Releases 单独下载。

### 多平台纳管：Proxmox VE

agent 启动时会先探测宿主机用的是哪套虚拟化工具栈，并把结果作为节点类型上报：

| 节点类型 | 探测条件 | 采集方式 |
| --- | --- | --- |
| `pve` | 存在 `qm` 命令且 `/etc/pve` 目录可用 | `qm list` / `qm config` / `qm agent` / `qm showcmd`，存储用 `pvesm status` + `/etc/pve/storage.cfg` |
| `libvirt` | 存在 `virsh` | 现有的 `virsh` + `dumpxml` 体系 |
| `none` | 两者都没有 | 只做主机级监控（CPU / 内存 / 磁盘 / 网络） |

PVE 节点接入后：

- Web 控制台（左侧树、节点列表、节点概要、虚机概要）用 `PVE` 徽章标记节点类型，虚机名后显示 `#vmid`。
- 虚机清单、状态、vCPU / 内存、磁盘（`storage:volume,size=32G`）、网桥、`onboot`、qemu-guest-agent 状态与
  guest IP / 操作系统（`qm agent`）全部自动采集。
- 启动 / 关机 / 重启 / 强制关机 / 删除等操作自动走 `qm`；创建虚机请在 PVE 中完成，vmworks 会自动纳管。
- **模板虚机自动识别**：采集时按 `qm config <vmid>` 里的 `template: 1` 判定
  （等价于 `qm list | grep -v VMID | awk '{print $1}' | xargs -I {} sh -c 'qm config {} | grep -q "^template: 1"'`），
  在树 / 列表 / 详情里显示「模板」徽标，并禁用开关机、强制停止、删除等操作，服务端同样拒绝，避免误操作。
- 直通显卡取自 `qm config` 的 `hostpciN`（支持 `0000:01:00` / `01:00.0` / `mapping=xxx` / `10de:2684`），
  结合 `lspci` / sysfs 补全型号与 vendor:device。
- 虚机「硬件」页的 vCPU、内存、磁盘路径可直接编辑（虚机需彻底关机），保存后重新开机生效：
  libvirt 走 `virsh define` 改 XML，PVE 走 `qm set --cores/--memory/--scsiN`。
- 存储池来自 `pvesm status`，并补上 `path` / `vgname` / `thinpool` 等来源信息。

## 常用命令

```bash
vmworks --addr 192.168.0.1:8008                 # 简易测试：前台运行（Ctrl-C 退出）
vmworks --install --addr 192.168.0.1:8008       # 正式安装：注册系统服务 + 开机自启
vmworks init --addr 0.0.0.0:8008               # 只初始化并打印密码（不启动服务）
vmworks serve --addr 0.0.0.0:8008              # 启动服务
vmworks host-check                            # 只读检查本机虚拟化 / GPU 直通环境
vmworks host-prepare                          # 一键配置（装包、内核参数、vfio 模块、libvirtd、用户组）
vmworks host-prepare --reboot --host-user ubuntu   # 配置完成后重启
vmworks --mcp                                  # 启用只读 MCP 端点 /mcp
vmworks --reset-password --user admin          # 重置管理员密码
vmworks --auto-update=false                    # 关闭服务端自动升级
vmworks --update-mode=weekly --update-repo=zhbmath/vmworks   # 初始检查周期 / 仓库
vmworks --version
```

| 参数 | 说明 |
| --- | --- |
| `--addr` | 监听地址，默认 `0.0.0.0:8008` |
| `--data-dir` | 数据目录（`config.json` + `vmworks.db`），root 下默认 `/var/lib/vmworks` |
| `--public-url` | 反向代理后的对外地址，用于生成节点安装命令 |
| `--agent-dir` | 开发调试：从磁盘目录提供 agent 二进制 |
| `--mcp` | 开启只读 MCP（Bearer Token 随机生成并在启动信息中打印） |
| `--auto-update` | 服务端自动升级开关，默认 `true` |
| `--update-mode` | 初始检查周期 `daily` / `weekly` / `manual`（默认每天；之后可在控制台「设置 → 版本更新」修改） |
| `--update-repo` | 自动升级使用的 GitHub 仓库，默认 `zhbmath/vmworks` |

节点代理：

```bash
vmworks-agent --server https://vm.example.com:8008 --token <token> --name gpu-node-01
vmworks-agent --listen-addr 0.0.0.0:9000 --token <token>   # 节点无法外连时的兜底：服务端主动连入
vmworks-agent --auto-update=false                          # 关闭 agent 自动跟随升级
vmworks-agent --update-interval=1h                         # 版本复查间隔
vmworks-agent prepare                                      # 只读检查本机虚拟化 / 直通环境
vmworks-agent prepare --apply --reboot                     # 一键配置并重启
```

## API 概览

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/healthz` | 健康检查 |
| POST | `/api/login` · `/api/logout` | 登录 / 登出（HttpOnly 会话 Cookie） |
| GET | `/api/overview` | 总览统计 + 最近事件 |
| GET/POST | `/api/nodes` | 节点列表 / 创建节点（返回一次性接入令牌与安装命令） |
| GET/PATCH/DELETE | `/api/nodes/{id}` | 节点详情 / 修改 / 删除 |
| POST | `/api/nodes/{id}/exec` | 在节点执行命令 |
| POST | `/api/nodes/{id}/inventory` | 触发清单刷新 |
| POST | `/api/nodes/{id}/prepare` | 宿主机环境检查 / 一键配置（body: `{"apply":false,"reboot":false}`） |
| GET | `/api/nodes/{id}/terminal` | WebSocket：宿主机 Shell |
| GET | `/api/vms` · `/api/vms/{id}` | 虚拟机列表 / 详情 |
| POST | `/api/nodes/{id}/vms` | 在节点上创建虚拟机（名称、vCPU、内存、磁盘、存储池、网桥、ISO） |
| POST | `/api/vms/{id}/delete` | 删除虚机定义（body: `{"remove_disks":true}` 时连同 qcow2 磁盘一起删除） |
| POST | `/api/vms/{id}/qga` | qemu-guest-agent：`{"action":"status"｜"install"｜"enable-rdp"}` |
| GET | `/api/networks` · `/api/storage` | 各节点的网桥 / 网络接口、存储池与本地存储探测结果 |
| GET | `/api/export/vm-connections` | 一键导出数据库内所有虚机连接信息（SSH / RDP / VNC / SPICE / RustDesk，含密码）为 JSON 备份文件 |
| PATCH | `/api/vms/{id}` | 修改连接参数（IP、SSH 用户/端口、RDP/SPICE 端口、RustDesk ID） |
| POST | `/api/vms/{id}/action` | `start` / `shutdown` / `reboot` / `destroy` / `suspend` / `resume` |
| GET | `/api/vms/{id}/connection` | 各协议连接方式 |
| GET | `/api/vms/{id}/remote.rdp` | 下载 `.rdp` 文件 |
| GET | `/api/vms/{id}/remote.vnc` | 下载 UltraVNC Viewer 可直开的 `.vnc` 连接文件 |
| GET | `/api/vms/{id}/terminal` | WebSocket：虚机 SSH 终端 |
| GET | `/api/vms/{id}/tunnel` | WebSocket ↔ TCP 隧道 |
| POST | `/mcp` | 只读 MCP（JSON-RPC，默认关闭） |
| GET | `/dl/vmworks-agent-<os>-<arch>` · `/install.sh` | 节点程序下载与安装脚本 |

## 只读 MCP

`vmworks --mcp` 启动后，`/mcp` 提供只读工具：`list_nodes`、`list_vms`、`get_vm`、`get_overview`、`list_events`。
鉴权使用启动时打印的 Bearer Token（或控制台会话 Cookie）。没有任何写操作工具。

```bash
curl -s http://127.0.0.1:8008/mcp \
  -H "Authorization: Bearer <mcp_token>" \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

## 安全说明

- 会话使用 HttpOnly + SameSite=Lax 的随机 ID Cookie；口令用 bcrypt 存哈希；
- 节点接入令牌只以 SHA-256 哈希落库，明文仅在创建时返回一次；
- agent 上行流量默认校验证书，自签证书场景用 `--insecure` 显式放开；
- SSH 终端复用节点侧连接，暂不校验虚机主机指纹（`InsecureIgnoreHostKey`），生产环境建议改为固定指纹；
- 建议把控制台放在反向代理 + TLS 之后，并把 `--public-url` 设为 https 地址，这样生成的节点安装命令也走 TLS。

## 构建

```bash
# 依赖 Go 1.26+
make build        # 先交叉编译 linux/amd64、linux/arm64 的 agent，gzip 后打进服务端
make test         # 单元测试 + 集成测试（含假 agent 的 WebSocket 往返）
make dist         # 发布：各平台服务端与 agent + install.sh
```

## 目录结构

```
cmd/vmworks/            服务端入口（安装、启动、重置密码）
cmd/vmworks-agent/      节点代理入口
internal/protocol/      server ↔ agent 线协议（JSON 控制帧 + 二进制流帧）
internal/hub/            连接中心：多路复用、请求/响应关联、TCP 隧道适配为 net.Conn
internal/agent/          代理实现：外连/被动监听、心跳、清单、pty、命令执行、隧道
internal/hostprep/       宿主机环境检查与一键配置（IOMMU / VFIO / qemu / libvirt / 用户组）
internal/server/         HTTP/WS API、鉴权、终端、协议信息、MCP、静态资源
internal/store/          SQLite 存储（用户、会话、节点、虚机、事件）
internal/assets/         内嵌前端与 agent 二进制
scripts/install.sh       服务端一键安装脚本
```

## 与 gpuworks 的关系

本项目的工程形态（单文件服务端 + 内嵌 UI / agent + SQLite + `curl | sh` 安装 + 主动外连的 agent + 中英文界面 +
只读 MCP）参考了 [gpuworks](https://github.com/flitai-io/gpuworks)，但**管理对象不同**：

- gpuworks 面向上游是 **GPU 推理集群**：`/v1` OpenAI 兼容网关、GPU/引擎指标、压测、日志检索等；
- vmworks 面向的是**虚拟机**：节点纳管、虚机清单与开关机、SSH/RDP/VNC/SPICE/RustDesk 连接、宿主机与虚机终端。

因此 gpuworks 的 `/v1` OpenAI 网关、GPU 指标与压测属于 GPU 推理平台的范畴，**不在 vmworks 范围内**（它是虚机管理器，
不做 LLM 网关）。如果你需要那部分能力，请直接使用 gpuworks。

## License

见 [LICENSE](LICENSE)。
