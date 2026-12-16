# vmworks

简单实用、高性能的虚拟机（VM）管理平台。基于 Go 的 **server-agent** 架构：

- **服务端**只有一个静态单文件：内置中英文 Web 控制台、各平台节点代理程序、集群状态（单个 SQLite 文件），不用另外装数据库；
- **节点代理**只有一个静态单文件：默认**主动外连**服务端（WebSocket），节点**无需开放任何入站端口**；实在连不出去的节点，也可以反过来由服务端连入；
- 一台服务端可以纳管上千台宿主机，`curl | sh` 一条命令装好节点即可纳管。

> English | [English README](README.md)

---

## 特性

| 能力 | 说明 |
| --- | --- |
| 单文件部署 | `CGO_ENABLED=0` 静态编译，服务端 / 代理各一个二进制 |
| 本地安装 | `./vmworks --install --addr 192.168.0.1:8008`，8008 端口起服务并把登录地址、管理员密码直接打印在终端 |
| 一键部署 | `bash <(curl -fsSL https://dl.vmworks.ai/install.sh)`（脚本见 `scripts/install.sh`） |
| 节点纳管 | 控制台「添加节点」生成接入令牌 → 节点上执行一条安装命令 → agent 主动连回，无需开端口 |
| 虚拟机清单 | 自动采集 libvirt / KVM 虚拟机（名称、状态、vCPU、内存、IP、VNC 端口） |
| 开关机 | 开机 / 关机 / 重启 / 强制停止 / 暂停 / 恢复，均通过 agent 在宿主机执行 |
| 远程终端 | 宿主机 Shell 与虚拟机 SSH 终端，都在浏览器内直接打开，流量经 agent 隧道穿透 |
| 多协议连接 | 为每台虚机生成 **SSH / RDP / VNC / SPICE / RustDesk** 的连接地址与客户端命令，可下载 `.rdp` 文件 |
| 中英文界面 | 控制台一键切换中文 / English |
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

### 1. 本地安装（推荐先这样试）

```bash
# 打印登录地址与管理员密码，然后在前台启动服务
./vmworks --install --addr 192.168.0.1:8008
```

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
```

### 2. 一键部署（systemd 托管）

```bash
bash <(curl -fsSL https://dl.vmworks.ai/install.sh)
# 或指定监听地址 / 数据目录 / 开启 MCP
bash <(curl -fsSL https://dl.vmworks.ai/install.sh) --addr 0.0.0.0:8008 --data-dir /var/lib/vmworks --mcp
```

脚本会：下载对应架构的 `vmworks` → 安装到 `/usr/local/bin/vmworks` → 执行 `vmworks init` 初始化并打印密码 →
写入 `/etc/systemd/system/vmworks.service` → `systemctl enable --now vmworks`。

> 仓库里的 `scripts/install.sh` 就是该脚本，也可以放到自己的 CDN / `dl.vmworks.ai` 上；
> 二进制地址默认取 GitHub Releases（`VMWORKS_DL` 可覆盖）。

### 3. 添加节点

控制台 → **节点** → **添加节点** → 填名字 → 复制生成的命令，在宿主机上以 root 执行：

```bash
curl -fsSL http://192.168.0.1:8008/install.sh | sudo sh -s -- \
  --server http://192.168.0.1:8008 --token <接入令牌>
```

命令会下载本服务端内置的 agent（`/dl/vmworks-agent-linux-amd64`）、安装为 systemd 服务 `vmworks-agent`，
agent 随后主动连回服务端，节点几秒内变为**在线**。

节点只需满足：能访问服务端端口（默认 8008）；想采集虚拟机则安装 `libvirt-clients`（提供 `virsh`）。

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

## 常用命令

```bash
vmworks --install --addr 192.168.0.1:8008      # 初始化并启动（默认本地安装）
vmworks init --addr 0.0.0.0:8008               # 只初始化并打印密码（不启动服务）
vmworks serve --addr 0.0.0.0:8008              # 启动服务
vmworks --mcp                                  # 启用只读 MCP 端点 /mcp
vmworks --reset-password --user admin          # 重置管理员密码
vmworks --version
```

| 参数 | 说明 |
| --- | --- |
| `--addr` | 监听地址，默认 `0.0.0.0:8008` |
| `--data-dir` | 数据目录（`config.json` + `vmworks.db`），root 下默认 `/var/lib/vmworks` |
| `--public-url` | 反向代理后的对外地址，用于生成节点安装命令 |
| `--agent-dir` | 开发调试：从磁盘目录提供 agent 二进制 |
| `--mcp` | 开启只读 MCP（Bearer Token 随机生成并在启动信息中打印） |

节点代理：

```bash
vmworks-agent --server https://vm.example.com:8008 --token <token> --name gpu-node-01
vmworks-agent --listen-addr 0.0.0.0:9000 --token <token>   # 节点无法外连时的兜底：服务端主动连入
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
| GET | `/api/nodes/{id}/terminal` | WebSocket：宿主机 Shell |
| GET | `/api/vms` · `/api/vms/{id}` | 虚拟机列表 / 详情 |
| PATCH | `/api/vms/{id}` | 修改连接参数（IP、SSH 用户/端口、RDP/SPICE 端口、RustDesk ID） |
| POST | `/api/vms/{id}/action` | `start` / `shutdown` / `reboot` / `destroy` / `suspend` / `resume` |
| GET | `/api/vms/{id}/connection` | 各协议连接方式 |
| GET | `/api/vms/{id}/remote.rdp` | 下载 `.rdp` 文件 |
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
