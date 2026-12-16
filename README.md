# vmworks

A simple, practical and fast virtual machine (VM) manager built with Go, using a **server-agent** architecture.

- **Server**: one static binary. It embeds the bilingual (Chinese/English) web console, the node-agent binaries for
  every supported platform, and stores all cluster state in a single SQLite file — no external database.
- **Agent**: one static binary. It dials **out** to the server over WebSocket, so nodes need **no inbound ports**.
  If a node cannot reach the outside at all, the server can also dial in to it.
- One server can manage ~1000 hosts; onboarding a node is a single `curl | sh` command.

> [中文说明](README.zh-CN.md) | English

---

## Features

| Feature | Detail |
| --- | --- |
| Single binary | Fully static (`CGO_ENABLED=0`), one binary for the server, one for the agent |
| Local install | `./vmworks --install --addr 192.168.0.1:8008` serves on 8008 and prints the login URL + admin password |
| One-line deploy | `bash <(curl -fsSL https://dl.vmworks.ai/install.sh)` (see `scripts/install.sh`) |
| Node onboarding | Console generates a one-time join token → run one command on the host → the agent dials back |
| VM inventory | Collects libvirt/KVM VMs (name, state, vCPU, memory, IP, VNC port) via `virsh` |
| Power actions | start / shutdown / reboot / destroy / suspend / resume, executed through the agent |
| Web terminals | Host shell and VM SSH terminal, both in the browser, tunnelled through the agent |
| Protocols | Per-VM **SSH / RDP / VNC / SPICE / RustDesk** connection URIs, client commands and `.rdp` download |
| i18n | Chinese / English switch in the console |
| Read-only MCP | Off by default; `--mcp` enables `/mcp` with a Bearer token for Claude Code and friends |
| Audit events | Logins, node up/down, command execution and VM operations |

## Architecture

```mermaid
flowchart LR
  UI[Web console<br/>i18n + terminal] <-->|HTTP / WS| WEB[Server API]
  WEB --> HUB[Connection hub]
  WEB --> DB[(SQLite file)]
  EMB[Embedded agents<br/>+ static assets] -.install.-> A1[vmworks-agent A]
  A1 -->|outbound WSS| HUB
  A2[vmworks-agent B] -->|outbound WSS| HUB
  A1 -->|virsh / PTY / TCP| V1[VMs]
  A2 -->|virsh / PTY / TCP| V2[VMs]
```

All control traffic shares one WebSocket per node: JSON control frames (`hello`, `heartbeat`, `inventory`, `exec`, …)
plus binary stream frames (`[1-byte id length][stream id][payload]`) for terminals and TCP tunnels.

Because terminals and SSH sessions are opened **by the agent**, the server never needs direct network access to the
VM network.

## Quick start

### Local install

```bash
./vmworks --install --addr 192.168.0.1:8008
```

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

### One-line install (systemd)

```bash
bash <(curl -fsSL https://dl.vmworks.ai/install.sh)
bash <(curl -fsSL https://dl.vmworks.ai/install.sh) --addr 0.0.0.0:8008 --data-dir /var/lib/vmworks --mcp
```

The script downloads the right architecture, installs to `/usr/local/bin/vmworks`, runs `vmworks init`
(which prints the password), writes a systemd unit and enables it.

### Add a node

Console → **Nodes** → **Add node** → copy the generated command and run it as root on the host:

```bash
curl -fsSL http://192.168.0.1:8008/install.sh | sudo sh -s -- \
  --server http://192.168.0.1:8008 --token <join-token>
```

The agent is downloaded from the server itself (`/dl/vmworks-agent-linux-amd64`), installed as the
`vmworks-agent` systemd service, and connects back within seconds. Install `libvirt-clients` (`virsh`)
on the host if you want VM inventory.

## Protocols

| Protocol | Default port | What the console gives you |
| --- | --- | --- |
| SSH | 22 | `ssh://` URI, client command, **web terminal** (agent tunnel + `x/crypto/ssh`) |
| RDP | 3389 | `rdp://` URI, `mstsc` command, `.rdp` file download |
| VNC | from libvirt display config (usually 5900) | `vnc://` URI, `vncviewer` command |
| SPICE | 5930 | `spice://` URI, `remote-viewer` command |
| RustDesk | — | RustDesk ID (set it in connection settings) |

There is also a raw WebSocket ↔ TCP tunnel:

```
ws(s)://<server>/api/vms/<vm-id>/tunnel?proto=vnc&host=<ip>&port=5900
```

## Supported platforms

- **Server**: Linux (amd64/arm64), macOS, Windows; validated on debian / ubuntu / centos / rocky.
- **Agent**: Linux (amd64/arm64, KVM/libvirt); Windows and macOS run but host-level only.
- The server embeds `linux/amd64` and `linux/arm64` agents; other platforms are available from Releases.

## Commands

```bash
vmworks --install --addr 192.168.0.1:8008   # initialize and serve
vmworks init --addr 0.0.0.0:8008            # initialize only (prints password)
vmworks serve --addr 0.0.0.0:8008           # serve
vmworks --mcp                               # enable read-only MCP
vmworks --reset-password --user admin
vmworks --version
```

```bash
vmworks-agent --server https://vm.example.com:8008 --token <token> --name gpu-node-01
vmworks-agent --listen-addr 0.0.0.0:9000 --token <token>   # server dial-in fallback
```

## API

| Method | Path | Description |
| --- | --- | --- |
| GET | `/healthz` | Health check |
| POST | `/api/login` · `/api/logout` | Session login / logout |
| GET | `/api/overview` | Stats + recent events |
| GET/POST | `/api/nodes` | List / create node (returns join token and install command) |
| GET/PATCH/DELETE | `/api/nodes/{id}` | Node detail / update / delete |
| POST | `/api/nodes/{id}/exec` | Run a command on the node |
| GET | `/api/nodes/{id}/terminal` | WS: host shell |
| GET | `/api/vms` · `/api/vms/{id}` | VM list / detail |
| PATCH | `/api/vms/{id}` | Update connection settings |
| POST | `/api/vms/{id}/action` | `start` / `shutdown` / `reboot` / `destroy` / `suspend` / `resume` |
| GET | `/api/vms/{id}/connection` | Protocol connection info |
| GET | `/api/vms/{id}/remote.rdp` | Download `.rdp` |
| GET | `/api/vms/{id}/terminal` | WS: VM SSH terminal |
| GET | `/api/vms/{id}/tunnel` | WS ↔ TCP tunnel |
| POST | `/mcp` | Read-only MCP (JSON-RPC, disabled by default) |
| GET | `/dl/vmworks-agent-<os>-<arch>` · `/install.sh` | Agent download / install script |

## Read-only MCP

`vmworks --mcp` exposes `list_nodes`, `list_vms`, `get_vm`, `get_overview`, `list_events` — no write tools.

```bash
curl -s http://127.0.0.1:8008/mcp \
  -H "Authorization: Bearer <mcp_token>" \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

## Security notes

- Session cookies are random IDs, `HttpOnly` + `SameSite=Lax`; passwords are bcrypt hashes.
- Join tokens are stored as SHA-256 hashes; the plaintext is shown once.
- The agent verifies TLS by default (`--insecure` for self-signed).
- VM SSH does not pin host keys yet (`InsecureIgnoreHostKey`); pin fingerprints for production.
- Put the console behind TLS and set `--public-url` so generated install commands use https.

## Build

```bash
# Go 1.26+
make build    # cross-compile linux agents, gzip them, embed into the server
make test
make dist     # release binaries for all platforms + install.sh
```

## Layout

```
cmd/vmworks/          server entrypoint
cmd/vmworks-agent/    agent entrypoint
internal/protocol/    wire protocol
internal/hub/         connection hub, request/response, TCP tunnel as net.Conn
internal/agent/       agent runtime
internal/server/      HTTP/WS API, auth, terminals, MCP, static files
internal/store/       SQLite persistence
internal/assets/      embedded UI and agent binaries
scripts/install.sh    server installer
```

## Relationship to gpuworks

The engineering shape (single-binary server with embedded UI/agents, SQLite, `curl | sh` install, outbound-only
agents, i18n, optional read-only MCP) follows [gpuworks](https://github.com/flitai-io/gpuworks). The managed object
is different: gpuworks targets **GPU inference clusters** (OpenAI-compatible `/v1` gateway, GPU metrics, benchmarks),
while vmworks targets **virtual machines**. The `/v1` OpenAI gateway, GPU metrics and benchmarking are therefore
**out of scope** here — use gpuworks if you need them.

## License

See [LICENSE](LICENSE).
