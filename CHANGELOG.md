# 更新记录 / Changelog

本文件记录 vmworks 每个发布版本的功能与修复。版本号即 GitHub Tag，发布资产见
[Releases](https://github.com/zhbmath/vmworks/releases)。

> 升级提示：服务端与 agent 均默认开启自动升级（v0.4.0 起 agent、v0.5.0 起服务端）。
> 从更早版本首次升级时，仍需手工替换一次二进制（旧版本没有自动升级逻辑）。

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
