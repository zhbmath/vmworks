# 更新记录 / Changelog

本文件记录 vmworks 每个发布版本的功能与修复。版本号即 GitHub Tag，发布资产见
[Releases](https://github.com/zhbmath/vmworks/releases)。

> 升级提示：服务端与 agent 均默认开启自动升级（v0.4.0 起 agent、v0.5.0 起服务端）。
> 从更早版本首次升级时，仍需手工替换一次二进制（旧版本没有自动升级逻辑）。

## v0.7.23 (2026-12-18)

**界面：连接页按标注再收紧**
- 协议卡片去掉冗余提示：VNC 卡片下的「点击后下载 .vnc 文件…」整段说明、RustDesk 卡片的
  「在 RustDesk 客户端中按 ID 直连」提示均已移除，卡片只保留按钮与命令行，整页更紧凑。
- 底部一行改为：虚机 IP（200px）、操作系统（220px）两个窄输入框 + **保存按钮靠右对齐**，
  不再单独占一行；说明文字移到该行下方。

---

## v0.7.22 (2026-12-18)

**界面：虚机「连接」与「设置」两个标签合并为一页**
- 取消虚机详情里的独立「设置」标签，内容并入「连接」页，自上而下：
  1) **连接方式**：SSH / VNC / SPICE / RDP / RUSTDESK 协议卡片，卡内说明（命令、VNC 提示、备注）
     压缩为单行省略号显示，鼠标悬停看全文；底部隧道提示同样单行；
  2) **连接设置**：原「设置」页的地址 / 端口 / 账号 / 密码五行表单 + 虚机 IP / 操作系统，
     标题由「连接方式」改为「连接设置」；
  3) 底部原「备注」输入框已移除（虚机备注仍在硬件页的备注面板展示），保存时不再回写备注，
     避免误清空。
- 概览页操作区的「设置」按钮改为「连接设置」，直接跳转到合并后的连接页。

---

## v0.7.21 (2026-12-18)

**改进：硬件页信息逐条对齐 + 可编辑，并补齐 PVE 直通显卡探测**
- 硬件页「磁盘」「直通显卡」改为每项一行、左标签右内容：`磁盘 1 / 磁盘 2 …`、
  `直通显卡 1 / 直通显卡 2 …`（原来磁盘路径挤在表头下的单列表格，不齐）。
- 直通显卡每行显示 `PCI 地址 · 型号 · vendor:device · 驱动`，一眼看清是哪块卡。
- **PVE 环境补上直通显卡探测**：解析 `qm config` 的 `hostpci0/1/2…`（支持
  `0000:01:00`、`01:00.0`、`mapping=xxx`、`10de:2684` 四种写法），补全 PCI 地址后
  与宿主机 `lspci`/sysfs 索引匹配，得到型号与 vendor:device。
- 硬件页 **vCPU / 内存 / 磁盘路径可直接编辑**：需虚机彻底关机（运行中按钮禁用、
  服务端 409 拦截），保存经 agent 落到平台配置，重新开机后生效：
  - libvirt：改写 `dumpxml` 的 `<vcpu>`、`<memory>`/`<currentMemory>` 与磁盘
    `<source file>`（只改 `device='disk'` 的块，光驱不动）后 `virsh define`；
  - PVE：`qm set --cores/--memory` 与 `--scsiN/--virtioN/…` 替换磁盘卷。
- 新增接口 `POST /api/vms/{id}/hardware`，事件日志记录「谁改了哪台虚机的 vCPU/内存」。

---

## v0.7.20 (2026-12-18)

**新增：PVE 模板虚机单独标记，防误操作**
- agent 采集 PVE 时读取 `qm config <vmid>` 的 `template: 1`，把该虚机标记为模板
  （等价于 `qm list | grep -v VMID | awk '{print $1}' | xargs -I {} sh -c 'qm config {} | grep -q "^template: 1"'`），
  落库到 `vms.template`，旧库自动迁移。
- 控制台在虚拟机树、虚机列表、虚机详情中标出「模板」徽标并给出说明；
  模板虚机的开机 / 关机 / 重启 / 强制停止 / 删除按钮全部置灰，`...` 更多操作只提示说明。
- 服务端兜底拦截：`POST /api/vms/{id}/action`、`DELETE /api/vms/{id}` 对模板虚机返回 403，
  即使绕过前端也不会误操作。

**新增：服务端自动升级可配置周期 + 立即检查**
- 「设置」页新增「版本更新」面板：显示当前版本、最新版本、上次检查时间与结果
  （成功 / 失败原因）；检查周期可选 **每天 / 每周 / 手动**，并可按「立即检查」当场比对一次。
- 设置页的**版本号改为可点击按钮**：点开即弹「检查更新」对话框，随时向
  `https://github.com/zhbmath/vmworks/releases` 查询最新 tag，显示当前 / 最新版本与结果，
  可「重新检查」或「在 GitHub 查看」；发现新版本时多出「立即升级」按钮。
- 新增接口 `GET /api/update`、`POST /api/update/check`、`PATCH /api/update`（需登录）；
  检查周期持久化到 SQLite `settings` 表，重启后保留。
- 服务端默认周期由「每 6 小时」改为「每天」，首次检查仍在启动 45 秒后；
  手动检查不必等启动宽限。原 `--update-interval` 参数由 `--update-mode`
  （`daily` / `weekly` / `manual`）取代，作为首次启动的初始值。
- 修复 Windows 非服务方式（前台 / 双击运行）升级后不会重启的问题：替换完成后由独立脚本
  在进程退出后自动拉起新版本；服务方式仍走延时 `sc start`。
- 后台检查失败不再只写 stdout：状态直接显示在控制台面板，可在界面上定位网络或权限问题。

---

## v0.7.19 (2026-12-17)

**调整：RDP 只保留全屏下载**
- 虚机「连接」页去掉「下载 .rdp 1920×1080」按钮，只保留「全屏 .rdp」，
  避免同一协议出现两个同类下载入口（RDP 文件本身仍支持 `?w=&h=` 参数）。

---

## v0.7.18 (2026-12-17)

**新增：多平台纳管（Proxmox VE）**
- `vmworks-agent` 启动时先探测宿主机用的是哪套虚拟化工具栈：`pve`（`qm` + `/etc/pve`）、
  `libvirt`（`virsh`）或 `none`，随 hello 与清单上报，节点记录里的 `hypervisor` 即节点类型。
- PVE 节点改用 `qm` 工具栈采集虚机：`qm list` + `qm config` 得到 vmid、名称、状态、vCPU（cores×sockets）、
  内存、磁盘、网桥、`onboot`、qemu-guest-agent；`qm agent` 探测 guest IP 与操作系统，
  `qm showcmd` 解析 VNC 端口；存储改用 `pvesm status` + `/etc/pve/storage.cfg`（path / vgname / thinpool），
  采集失败时回落到通用探测。
- 虚机操作按平台分流：PVE 节点走 `qm start/stop/shutdown/reboot/reset/suspend/resume`，
  删除走 `qm destroy`；创建虚机请在 PVE 内完成（控制台对 PVE 节点置灰并给出提示）。
- 协议与数据库新增虚机 `ext_id`（PVE 为 vmid，老库自动迁移），VM 操作、删除与 QGA 请求都携带该 ID。
- Web 控制台：左侧树节点、节点列表、节点概要、虚机概要显示 `PVE` / `libvirt` / `未检测到` 徽章，
  虚机名旁显示 `#vmid`；`qm agent` 探测到的系统信息会写回虚机 OS。

---

## v0.7.17 (2026-12-17)

**新增：数据中心 · 备份模块（一键导出虚机连接信息）**
- 左侧树在数据中心下新增「备份」，与「存储 / 网络」平级；备份页提供
  「一键导出（JSON）」按钮，导出 SQLite 中保存的全部虚机连接参数：
  SSH / RDP / VNC / SPICE / RustDesk 的主机、端口、账号、密码，以及虚机标识、
  节点名、IP、系统、磁盘与备注，用于备份与迁移。
- 新增接口 `GET /api/export/vm-connections`（需登录），返回
  `application/json` 附件 `vmworks-vm-connections-YYYYMMDD-HHMMSS.json`，
  并写入一条导出事件；文件中含明文密码，界面已给出保管提示。
- 原数据中心概要页的导出入口移到「备份」模块，避免与快捷操作混排。

---

## v0.7.16 (2026-12-17)

**新增：硬件页显示直通设备**
- 虚机「硬件」标签页新增「直通设备（PCI / 显卡）」区块，列出 hostdev 的
  类型、PCI 地址（`0000:3b:00.0`）、型号（如 `NVIDIA Corporation AD102 [GeForce RTX 4090]`）、
  `vendor:device`（如 `10de:2684`）与驱动（`vfio`）。
- agent 解析虚机 XML 的 `<hostdev>`，支持 `<address>` 与 `<vendor>/<product>` 两种写法，
  再用 `lspci -D -nn` 补全型号与缺失的 ID；协议与数据库新增 `hostdevs` 字段（自动迁移）。

---

## v0.7.15 (2026-12-17)

**文档**
- README（中 / 英）的一键部署命令改用仓库内脚本的实际地址：
  `https://raw.githubusercontent.com/zhbmath/vmworks/main/scripts/install.sh`
  （原 `dl.vmworks.ai` 域名尚未启用）。
- 增加「不愿用脚本就直接下载二进制」的推荐做法：
  `https://github.com/zhbmath/vmworks/releases/latest/download/vmworks-linux-amd64`
  （附 arm64 / Windows 说明）。
- `scripts/install.sh` 头部注释同步更新，去掉未启用的域名。

---

## v0.7.14 (2026-12-17)

**修复**
- 虚机「安装 / 配置」按钮不再只看 qga 通道是否配置：新增 `qga_running` 状态
  （agent 用 `guest-ping` 判断 guest 内 agent 是否真的在运行，随清单上报并落库）。
  只有 guest 内 agent 真正运行时按钮才变灰，否则保持蓝色，可继续安装 / 配置。
- 虚机概要的 qga 列与 qga 面板的「Guest 状态」改为三态：**guest 内已运行**（绿）、
  **已配置未运行**（浅黄警告，悬停提示如何安装）、**未配置**（灰）。
- 服务端在每次 qga 检测 / 安装 / 探测系统后同步刷新该状态；
  数据库新增 `vms.qga_running` 列（自动迁移）。

---

## v0.7.13 (2026-12-17)

**改进**
- RDP / VNC 连接文件的下载名改为 `<虚机名>_<节点名>.rdp` / `<虚机名>_<节点名>.vnc`，
  一眼能看出虚机所在节点，也避免不同节点上的同名虚机下载后互相覆盖；
  文件名中的空格、`/ \ : * ? " < > |` 统一替换为 `_`。

---

## v0.7.12 (2026-12-17)

**修复 / 改进**
- 虚机网卡 `vnetX` / `tapX` 状态不再误报 `UNKNOWN`：vnet 设备没有载体检测，operstate 恒为 unknown，
  agent 改为读取 `/sys/class/net/<dev>/flags` 的 `IFF_UP` 位判定（sysfs 不可用时解析 `ip -o link` 的 flags）。
- 网络接口状态配色：`UP` 绿色；`DOWN` / `NO-CARRIER` / `UNKNOWN` / `DORMANT` 等异常状态改为
  **浅黄色警告**标签（悬停提示排查方向），无状态时灰色。

---

## v0.7.11 (2026-12-17)

**调整**
- 虚机概要与 qga 面板的「探测系统信息」按钮改为**蓝色主按钮**。
- qga 通道已配置的虚机，「安装 / 配置」按钮由蓝色改为**灰色**（仍可点击），
  悬停提示：guest 内 agent 未运行时可点「检测」查看安装指引。

---

## v0.7.10 (2026-12-17)

**改进**
- qga 安装的提示（含 guest 内 `apt install qemu-guest-agent` 等指引）停留时间从 2 秒延长到 **60 秒**，
  并保留在 qga 面板下方的输出区（失败时不再自动刷新清空），点击提示可提前关闭。
- toast 支持自定义停留时长。

---

## v0.7.9 (2026-12-17)

**新增：自动获取 guest 操作系统**
- agent 通过 qemu-guest-agent 的 `guest-get-osinfo` 读取 guest 系统名称与版本
  （如 `Ubuntu 22.04.3 LTS`、`Windows 11 Pro`），随清单上报；服务端仅在虚机 OS 为空时写入，
  不覆盖用户手工填写的值。
- 虚机概要的 OS 行：未探测时提示可通过 guest agent 获取，并提供「探测系统信息」按钮
  （qga 面板内也加了同一按钮），探测成功后自动刷新。
- 新增 qga 动作 `osinfo`，协议 `QGAResp` 增加 `os_info` / `os_family` 字段。

---

## v0.7.8 (2026-12-17)

**调整**
- 节点概要中的版本行直接写全名 **`vmworks-agent 版本`**（不再简写 Agent），版本号用绿色标签强调；
  与服务器版本不一致时仍附橙色提示，未上报时提示 vmworks-agent 可能过旧。

---

## v0.7.7 (2026-12-17)

**新增**
- 节点「概要」中明确显示 **Agent 版本**（原为笼统的 `Agent` 行）：优先取节点记录中的版本，
  缺失时回落到该节点上报的清单版本；与服务器版本不一致时标注「与服务器版本不一致」，
  完全未上报时提示 agent 可能过旧。

---

## v0.7.6 (2026-12-17)

**新增：网桥用途**
- 网络页与虚机网络页的网桥表新增「用途」列，区分**管理网络 (BMC) / 存储网络 / 计算网络 / 业务网络**。
- agent 按网桥 / 网络名称自动识别：`bmc/ipmi/idrac/ilo/mgmt` → 管理，
  `stor/san/nas/iscsi/nfs/ceph` → 存储，`compute/gpu/rdma/infiniband/fabric/vxlan/ib0` → 计算，
  其余归为业务网络；协议 `Bridge` 增加 `purpose` 字段。

---

## v0.7.5 (2026-12-17)

**调整**
- 左侧树图标：「节点」分组改为机架服务器图标，单个节点改为塔式服务器 / 工作站图标，
  不再与存储 / 网络共用文件夹类图标；虚机保持显示器（电脑）图标。

---

## v0.7.4 (2026-12-17)

**调整**
- 左侧树的展开箭头「>」移到行尾（文字右侧），「节点」分组与「存储」「网络」的图标、文字左对齐；
  存储 / 网络子项的图标尺寸与父级统一为 14px，消除缩进错位。

---

## v0.7.3 (2026-12-17)

**调整**
- 去掉虚机层级下的「存储」「网络」树子项，避免层级过深；左侧树只在数据中心与节点两级保留，
  虚机的磁盘 / 网卡仍在主操作区的「存储」「网络」标签中查看。

---

## v0.7.2 (2026-12-17)

**新增**
- VNC 连接卡片增加「UltraVNC 连接」按钮：下载 `.vnc` 连接文件（`[Connection] host/port`），
  与 `vncviewer.exe` 关联后双击即用本地 UltraVNC Viewer 连接，无需手抄地址端口。
- 新增接口 `GET /api/vms/{id}/remote.vnc`（含 VNC 密码提示与 `vncviewer` 命令）。

---

## v0.7.1 (2026-12-17)

**改进**
- 左侧树在「数据中心」下新增「节点」分组，与「存储」「网络」平级；节点列表收进该分组，
  可整体折叠 / 展开（搜索时自动展开），选中节点或虚机时自动展开。

---

## v0.7.0 (2026-12-17)

**新增：PVE 式分层资源树**
- 左侧树按「数据中心 → 节点 → 虚拟机」三层展开，每一层都挂「存储」「网络」子项，
  并显示该层范围内的数量（数据中心=全部节点汇总，节点=该节点，虚机=该虚机磁盘 / 网卡）。
- 虚机行新增展开箭头，展开后显示属于该虚机的「存储」「网络」；选中虚机会自动展开。
- 选中某一层的存储 / 网络时，右侧只展示该范围的明细，标题带层级路径（如 `zp-nc224 › 存储`）。
- 地址栏支持分层路由：`#/storage/dc`、`#/storage/node/<id>`、`#/storage/vm/<id>`，
  网络同理。

**新增：虚机级存储 / 网络视图**
- 虚机「存储」：列出该虚机的磁盘文件路径，并映射回所在节点的存储池、格式、实际大小，
  未在节点上报数据中找到时标注「未上报」，可一键跳到节点存储。
- 虚机「网络」：列出该虚机的网卡（网桥 / libvirt 网络）、网桥状态与地址，
  并列出宿主机侧对应的 vnet 接口（接口 / 类型 / 状态 / 所属网桥 / MAC / IP）。
- 节点与虚机详情页也新增「存储」「网络」标签，内容与该层级的树子项一致。

---

## v0.6.1 (2026-12-17)

**新增**
- 存储页每个存储池 / 标准目录都有「详情」按钮，展开后列出其中的文件（qcow2、iso、img 等）：
  名称、完整路径、格式、实际大小（字节级换算为 KB/MB/GB）。
- 标准目录 `/vms`、`/iso`、`/img` 由 agent 扫描目录内容一并上报，qcow2 可直接在页面看到。
- 节点在线但 agent 版本过旧（未上报标准目录）时，页面仍显示三条占位行并标注
  「未上报 + 请升级到 v0.6.0+」，避免看起来缺少 img / iso。
- 协议 `Volume` 增加 `size_bytes`。

---

## v0.6.0 (2026-12-17)

**新增：节点标准存储目录**
- agent（Linux，root）在每次清单采集时确保三个标准目录存在并上报容量：
  `/vms` → `/data/vms`（虚机 qcow2）、`/iso` → `/data/iso`（安装 ISO）、`/img` → `/data/img`（模板镜像）；
  已存在同名真实目录时不改动，软链指向别处时在备注里标出。
- 目录容量通过 `statfs` 按 `/data` 所在文件系统统计（总容量 / 已用 / 可用），并在存储页单独成表展示。
- 存储页同时显示节点系统盘的总量与剩余；标准目录未就绪（权限、软链失败）时给出具体原因。
- 创建虚机未指定存储池时，磁盘默认落到 `/vms/<name>.qcow2`。
- 协议 `Pool` 增加 `note` 字段。

---

## v0.5.4 (2026-12-17)

**改进**
- `--install` / 前台启动的横幅里打印**版本号**（`版本 Version : vX.Y.Z`），并提示服务日志路径。
- Windows 服务安装改为「先停止并删除旧服务 → 重新创建 → 等待 RUNNING（15s）」，
  彻底摆脱旧版注册（`serve --addr ...`、卡在 START_PENDING）导致的 1053；
  15 秒仍未 RUNNING 时直接报错并指向 `<数据目录>\vmworks.log`。

---

## v0.5.3 (2026-12-17)

**修复：Windows 服务启动报 1053 / 服务没有及时响应启动或控制请求**
- 之前把普通控制台进程直接注册成服务，进程从不向 SCM 汇报 `SERVICE_RUNNING`，所以必然 1053。
  现在实现了真正的服务宿主：`svc.Run` + `StartPending → Running → StopPending` 状态机，
  支持 `sc stop` / 关机停止，监听异常时以非零退出码结束。
- 服务启动参数改为 `"<exe>" --service --data-dir <dir>`，监听地址从配置文件读取
  （`--install --addr ...` 会先写入配置），重复 `--install` 会把旧注册的参数改过来。
- 服务没有控制台，日志写入 `<数据目录>/vmworks.log`。
- 服务已存在但卡在 START_PENDING 时给出明确提示：`sc stop` + `sc delete` 后重新 `--install`。
- Linux systemd unit 的 `Restart=on-failure` 改为 `Restart=always`，保证自动升级后
  （进程正常退出）能被 systemd 重新拉起。
- 顺带把 run() 拆成 initApp / Start / Stop / Wait，便于服务托管复用同一套初始化逻辑。

---

## v0.5.2 (2026-12-17)

**修复**
- 点击左侧树中的「存储」「网络」时内容区显示的是「设置」面板：`renderContent()` 只路由了
  数据中心 / 节点 / 虚机三种类型，`storage`、`network` 落到默认分支。现在二者分别渲染
  存储池表与「网桥 + 网络接口」两张表。

---

## v0.5.1 (2026-12-17)

**新增**
- 全新 logo：透明背景 PNG（绿立方体 + V/M 字母），用于登录页、顶栏品牌区、浏览器 favicon
  与 `docs/logo.png`（README 展示）；原 SVG 占位图标移除。

**文档**
- 新增本 CHANGELOG，补齐 v0.2.0 以来所有变更；README 中英文同步（logo、功能表、
  自动升级参数、文档链接）。

---

## v0.5.0 (2026-12-17)

**新增：服务端自动升级**
- 启动 45 秒后检查一次，之后每 6 小时查询
  `https://api.github.com/repos/zhbmath/vmworks/releases/latest`。
- 语义版本比较（`v0.5.0 > v0.4.9`，支持 `-rc1` 后缀），仅更高版本才升级；`dev` 不参与。
- 按平台下载 `vmworks-<os>-<arch>[.exe]`，用 `--version` 自检通过后再替换。
- Windows：运行中的 exe 先改名为 `.old` 再写入新文件，随后延时脚本 `sc start vmworks`
  重启；下次启动自动清理 `.old`。Linux：原子 rename，交给 systemd（`Restart=always`）。
- 升级成功写入事件日志；新增参数 `--auto-update`、`--update-interval`、`--update-repo`。

---

## v0.4.2 (2026-12-17)

**修复**
- 老数据库 `node_assets` 表缺少 `ifaces` 列，导致 `/api/nodes/{id}` 空指针 panic、
  节点网络/存储清单保存一直失败。现在 `migrate()` 会自动补列（幂等）。
- `NodeAssets()` 查询失败返回已初始化的空结构，调用方不再解引用 nil。

---

## v0.4.1 (2026-12-17)

**新增：一键开启 GNOME Remote Desktop（RDP，无需 xrdp）**
- 通过 qemu-guest-agent 的 `guest-exec` 在 guest 内执行：识别桌面用户与 UID，以该用户身份
  生成 TLS 证书并执行 `grdctl rdp set-tls-key / set-tls-cert / set-credentials /
  disable-view-only / enable`（空密码、端口 3389），并尽力放通 ufw / firewalld 的 3389。
- 非桌面版、缺 `grdctl`、无桌面用户、guest 未运行 qga 等场景返回明确提示与原始输出。
- 成功后自动把 RDP 地址/端口/用户写回该虚机的连接设置，可直接下载 `.rdp` 用 mstsc 连接。

---

## v0.4.0 (2026-12-17)

**新增：agent 自动跟随服务端版本升级**
- 服务端 `welcome` 携带 `server_version`，agent 收到即比对；此后每小时复查。
- 与 `/dl/` 下载同版本二进制 → `--version` 自检 → 原子替换 → 退出由 systemd 拉起
  （非托管时自行 fork）。
- 30 分钟冷却 + 单进程最多 3 次尝试，避免异常时反复重启；Windows 只提示手工升级。
- 新增参数 `--auto-update`（默认开启）、`--update-interval`。

---

## v0.3.3 (2026-12-17)

**修复：`.rdp` 文件缺少分辨率设置**
- 生成 `.rdp` 时写入 `desktopwidth` / `desktopheight`（默认 1920×1080），并开启
  `dynamic resolution` / `smart sizing`；`?full=1` 输出全屏（`screen mode id:i:2`），
  `?w=&h=` 自定义分辨率。
- 连接页 RDP 卡片提供「1920×1080」与「全屏」两个下载入口。

---

## v0.3.2 (2026-12-17)

**改进**
- 网页终端直接复用「连接设置」中保存的 SSH 地址/端口/账号/密码，不再重复弹窗
  （未配置时才提示填写）。
- 网络模块重做：按节点展示「网桥」与「网络接口」两张表。接口信息来自
  `/sys/class/net` + `ip -br a`，含类型（网桥/物理网卡/VLAN/vnet/veth/隧道/回环）、
  状态、MAC、MTU、所属网桥、IP、对应虚拟机；网桥补充成员接口与挂载虚机，
  成员关系缺失时退回 `brctl show`。
- 节点在线但未上报清单时提示「agent 可能不是最新版本」。

---

## v0.3.1 (2026-12-17)

**改进**
- 连接设置统一为固定 4 列：地址 / 端口 / 账号 / 密码，逐列对齐；密码框全部走
  `type=password` 掩码。新增 `ssh_password`、`vnc_user`、`spice_user` 字段（老库自动补列）。
- 修复空清单上报会把节点主机名覆盖为空、导致节点偶发判定离线的问题。

---

## v0.3.0 (2026-12-17)

**新增**
- 启动方式：`--addr` 单独使用时前台运行；`--install` 初始化管理员并注册系统服务
  （Windows 服务管理器 / Linux systemd `enable --now`），随后立即返回。
- 虚拟机生命周期：创建（virt-install + qcow2 + virtio + 网桥/ISO 选择）、销毁、删除
  （undefine）、彻底删除（含 qcow2 磁盘文件）。
- 数据中心新增「存储」「网络」模块：libvirt 存储池（dir/logical/netfs/fs）、本地目录、
  LVM 卷组、NFS 挂载；libvirt 网络与内核网桥，并标出挂载的虚拟机。
- qemu-guest-agent：探测通道与 guest 内运行状态，按 Linux / Windows 分流安装与配置。

---

## v0.2.1 (2026-11)

**新增**
- 每种协议的连接参数可手工配置：SSH / VNC / SPICE / RDP / RustDesk 的地址、端口、账号、密码。
- VNC 显示号与端口换算（`5900 + n`）；老库自动补 11 个连接字段。

---

## v0.2.0

**改进**
- 控制台按 PVE 风格重做：左侧资源树（数据中心 → 节点 → 虚拟机）、中部标签页工作区、
  底部任务 / 集群日志面板。

---

## v0.1.x

**初始版本**
- Go 编写的 server-agent 架构：单二进制服务端（内嵌 Web 控制台、各平台 agent、SQLite）、
  单二进制 agent（主动外连 WebSocket）。
- 节点纳管、虚机清单与电源操作、浏览器终端（宿主机 shell / 虚机 SSH）、TCP 隧道、
  多协议连接信息、中英文界面、只读 MCP 端点、审计事件。
