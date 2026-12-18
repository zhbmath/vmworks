<p align="center"><img src="docs/logo.png" alt="vmworks" width="132" /></p>

# vmworks

A simple, practical and fast virtual machine (VM) manager built with Go, using a **server-agent** architecture.

- **Server**: one static binary. It embeds the bilingual (Chinese/English) web console, the node-agent binaries for
  every supported platform, and stores all cluster state in a single SQLite file — no external database.
- **Agent**: one static binary. It dials **out** to the server over WebSocket, so nodes need **no inbound ports**.
  If a node cannot reach the outside at all, the server can also dial in to it.
- One server can manage ~1000 hosts; onboarding a node is a single `curl | sh` command.

> [中文说明](README.zh-CN.md) | English | [Changelog](CHANGELOG.md)

---

## Features

| Feature | Detail |
| --- | --- |
| Single binary | Fully static (`CGO_ENABLED=0`), one binary for the server, one for the agent |
| Quick run | `./vmworks --addr 192.168.0.1:8008` serves in the foreground — handy for a quick test (Ctrl-C to quit) |
| Local install | `./vmworks --install --addr 192.168.0.1:8008` creates the admin account and registers the program as a system service (Windows SCM / Linux systemd) with auto-start |
| One-line deploy | `bash <(curl -fsSL https://raw.githubusercontent.com/zhbmath/vmworks/main/scripts/install.sh)` (script: `scripts/install.sh`) |
| Node onboarding | Console generates a one-time join token → run one command on the host → the agent dials back |
| Auto-upgrade | The agent compares versions on connect (and hourly), downloads the matching binary from `/dl/`, self-checks it, replaces itself and restarts (`--auto-update=false` to disable) |
| Server self-update | The server queries GitHub Releases `/releases/latest` 45s after start, then on the interval chosen in the console (daily / weekly / manual, with a *Check now* button); when a newer tag exists it downloads its own platform binary, self-checks with `--version`, swaps it in and restarts. Disable with `--auto-update=false` |
| VM inventory | Collects libvirt/KVM VMs (name, state, vCPU, memory, IP, VNC port, disk paths) via `virsh` |
| Power actions | start / shutdown / reboot / destroy / suspend / resume, executed through the agent |
| VM lifecycle | Create (virt-install, qcow2 + virtio + selected bridge/ISO), undefine, destroy, and delete-with-disks (removes the qcow2 files) |
| Storage module | Datacenter → Storage: libvirt pools (dir / logical / netfs / fs) plus host local directories, LVM volume groups and NFS mounts |
| Standard dirs | On node join the agent prepares `/vms` → `/data/vms`, `/iso` → `/data/iso`, `/img` → `/data/img`; the storage page shows each one's capacity / used / free plus the host system disk, and new VMs default to `/vms/<name>.qcow2` |
| Network module | Datacenter → Network: libvirt networks (virbr0 / NAT) and host kernel bridges (br0 …) with the VMs attached to each; every bridge is tagged with its **purpose** (management / BMC, storage, compute, business) inferred from its name |
| Scoped storage / network | The tree carries Storage / Network under the datacenter (all nodes) and under each node (that node's pools, bridges and interfaces); a VM keeps them out of the tree — its disks (mapped back to the pool and file size) and NICs (with host-side vnet interfaces) live in the Storage / Network tabs of the main area |
| Guest agent | Detects the qemu-guest-agent channel and whether the agent runs in the guest, with per-OS (Linux / Windows) install & configure flows; `guest-get-osinfo` fetches the guest OS name and version (e.g. Ubuntu 22.04.3 LTS / Windows 11 Pro) shown in the VM summary, with a manual "Detect OS" refresh |
| One-click RDP | For desktop Linux guests the agent runs `grdctl` inside the guest via the guest agent, creates a TLS cert and enables GNOME Remote Desktop (empty password, port 3389) — no xrdp, connect with mstsc; the VM's RDP settings are filled in automatically |
| Web terminals | Host shell and VM SSH terminal, both in the browser, tunnelled through the agent |
| Protocols | Per-VM **SSH / RDP / VNC / SPICE / RustDesk** connection URIs, client commands, `.rdp` download and a `.vnc` file for the local UltraVNC Viewer |
| i18n | Chinese / English switch in the console |
| PVE-style layout | Server tree (datacenter → node → VM), tabbed work area, docked task / cluster-log panel |
| Host self-check | `--install` / installer scripts check IOMMU, VFIO, qemu/libvirt and kernel args; `host-prepare` fixes them |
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

### Quick run vs. install

```bash
# Quick test: serve in the foreground, Ctrl-C to quit
./vmworks --addr 192.168.0.1:8008

# Real install: create the admin user, register a system service and enable it, then return
./vmworks --install --addr 192.168.0.1:8008
```

On Windows `--install` creates the `vmworks` service (`sc query vmworks`); the binary is then hosted by
the service manager via `--service` and logs to `<data-dir>\vmworks.log`. On Linux it writes
`/etc/systemd/system/vmworks.service` and runs `systemctl enable --now vmworks`.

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
  [!] 内核 IOMMU 参数: 当前内核参数缺少 amd_iommu=on iommu=pt
------------------------------------------------------------
```

> The host check printed at the end of the install is **read-only**; see
> [Host environment check & one-shot fix](#host-environment-check--one-shot-fix) to apply the fixes.

### One-line install (systemd)

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/zhbmath/vmworks/main/scripts/install.sh)
bash <(curl -fsSL https://raw.githubusercontent.com/zhbmath/vmworks/main/scripts/install.sh) --addr 0.0.0.0:8008 --data-dir /var/lib/vmworks --mcp
```

The script downloads the right architecture, installs to `/usr/local/bin/vmworks`, runs `vmworks init`
(which prints the password), writes a systemd unit and enables it.

Prefer the raw binary? Grab it straight from the latest release (no script involved):

```bash
curl -fL -o vmworks https://github.com/zhbmath/vmworks/releases/latest/download/vmworks-linux-amd64
chmod +x vmworks
sudo ./vmworks --install --addr 0.0.0.0:8008
```

Replace `amd64` with `arm64` on ARM hosts; for Windows use
`https://github.com/zhbmath/vmworks/releases/latest/download/vmworks-windows-amd64.exe`.

### Add a node

Console → **Nodes** → **Add node** → copy the generated command and run it as root on the host:

```bash
curl -fsSL http://192.168.0.1:8008/install.sh | sudo sh -s -- \
  --server http://192.168.0.1:8008 --token <join-token>
```

The agent is downloaded from the server itself (`/dl/vmworks-agent-linux-amd64`), installed as the
`vmworks-agent` systemd service, and connects back within seconds. Install `libvirt-clients` (`virsh`)
on the host if you want VM inventory.

### Auto-upgrade

Both binaries keep themselves in sync with the published releases; no cron job needed.

| Component | Trigger | Source | Restart |
| --- | --- | --- | --- |
| Server | 45s after start, then on the interval set in the console (daily / weekly / manual) | GitHub Releases `latest` (`--update-repo`) | Windows: delayed `sc start vmworks` when running as a service, a relaunch script otherwise; Linux: systemd `Restart=always` / forked process |
| Agent | On `welcome` (each connect), then hourly | The server it is connected to (`/dl/`) | systemd again, or a forked process |

The server check interval is configurable under **Settings → Version update**: daily, weekly or manual,
plus a *Check now* button. The same panel shows the current version, the latest tag and the result of the
last check, so a failed check no longer stays invisible in stdout. The **version number itself is a button**:
click it to query the latest tag on GitHub Releases at any time.

```bash
./vmworks --install --addr 0.0.0.0:8008                 # auto-upgrade on (default, daily)
./vmworks --auto-update=false                            # opt out
./vmworks --update-mode=weekly --update-repo=zhbmath/vmworks
vmworks-agent --server http://srv:8008 --token <t> --auto-update=false
```

The new binary is always executed with `--version` first and must report the target tag, so a broken or
mismatched download can never replace a working install. `dev` builds never auto-upgrade.
See [CHANGELOG.md](CHANGELOG.md) for the full history.

## Host environment check & one-shot fix

`./vmworks --install ...` (as well as `scripts/install.sh` and the node install script) runs a **read-only**
host check right after the install and prints what is missing at the BIOS / kernel / package level.
To actually fix it, pick one of:

| Where | Command | What it does |
| --- | --- | --- |
| Server, check | `vmworks host-check [--json]` | Read-only, prints `[ OK ] / [WARN] / [FAIL] / [SKIP]` per item |
| Server, fix | `vmworks host-prepare [--reboot] [--host-user U] [--kargs a,b]` | Installs packages, writes kernel args + modules, adds groups, starts libvirtd |
| Node, check | `vmworks-agent prepare` | Same logic, no server required |
| Node, fix | `vmworks-agent prepare --apply [--reboot]` | Same, applies the fixes |
| Node installer | `curl .../install.sh \| sudo sh -s -- --server ... --token ... --prepare` | Runs `prepare --apply` right after the agent is installed |
| Server installer | `scripts/install.sh --host-prepare` | Runs `host-prepare` right after the server is installed |
| Console | Node → detail → **Check** / **Fix all** | Sent over the node WebSocket, per node |

Checks and what can be automated:

| Group | Items | Auto-fix |
| --- | --- | --- |
| BIOS | CPU virtualization (SVM / VT-x), IOMMU groups, Re-Size BAR, ACS, AER | No — reported with the BIOS menu path |
| Kernel | `amd_iommu=on` / `intel_iommu=on` + `iommu=pt`, `vfio-pci.ids=`, nouveau blacklist | Yes — writes `/etc/default/grub`, rebuilds grub + initramfs |
| Modules | `/etc/modules-load.d/vfio.conf` (vfio, vfio_pci, vfio_iommu_type1, vfio_virqfd), whether `vfio_pci` is loaded | Yes |
| Packages | qemu-system-x86, libvirt-daemon-system, libvirt-clients, bridge-utils, virtinst (rpm: qemu-kvm, libvirt, virt-install…), plus curl / wget / vim / htop / tmux | Yes — apt-get or dnf |
| Service | libvirtd / virtqemud, `virsh -c qemu:///system list`, membership of `libvirt,kvm`, `/dev/kvm` | Yes — `usermod -aG` + `systemctl enable --now` |
| Passthrough | Per-GPU VID:PID, current driver, IOMMU group and its neighbours | No — advice only |

Notes:

- GPU IDs come from `lspci -nn` at runtime (e.g. L20 `10de:26ba`, RTX 6000D `10de:2bb9`); `amd_iommu` or `intel_iommu` is chosen from the CPU vendor.
- `/etc/default/grub` is backed up to `/etc/default/grub.vmworks.bak`, then `update-grub` / `grub2-mkconfig` and `update-initramfs -u` (`dracut -f` on rpm distros) run.
- Kernel args, modules and initramfs need a **reboot**; the report sets `needs_reboot` and only `--reboot` actually reboots.
- BIOS items (Re-Size BAR, IOMMU not-Auto, ACS, AER) cannot be changed by software — the report prints the menu path:
  `Advanced → PCI Subsystem Settings → Re-Size BAR Support`, `Advanced → CPU Configuration → SVM Mode`,
  `AMD CBS → NBIO Common Options → IOMMU/Security → IOMMU`, `AMD CBS → NBIO Common Options → PCIE → ACS Enable / Enable AER Cap`.
- On Windows / macOS the check simply returns "Linux only".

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

### Multi-platform onboarding: Proxmox VE

On startup the agent detects which virtualization stack the host runs and reports it as the node type:

| Node type | Detected when | Inventory source |
| --- | --- | --- |
| `pve` | `qm` exists and `/etc/pve` is available | `qm list` / `qm config` / `qm agent` / `qm showcmd`; storage via `pvesm status` + `/etc/pve/storage.cfg` |
| `libvirt` | `virsh` exists | existing `virsh` + `dumpxml` pipeline |
| `none` | neither | host-level monitoring only (CPU / memory / disk / network) |

For PVE nodes the console marks the node with a `PVE` badge (tree, node list, node summary, VM summary) and shows
`#vmid` next to each VM. VMs, states, vCPU / memory, disks, bridges, `onboot`, qemu-guest-agent state plus guest IP / OS
are collected automatically. Start / shutdown / reboot / stop / delete are routed through `qm`; create VMs in PVE itself
and vmworks will pick them up.

Template VMs are detected from `template: 1` in `qm config <vmid>` (same as
`qm list | grep -v VMID | awk '{print $1}' | xargs -I {} sh -c 'qm config {} | grep -q "^template: 1"'`) and marked
with a `Template` badge in the tree, VM list and VM summary; power and delete actions are disabled in the UI and
rejected with `403` by the server so a template cannot be stopped or removed by accident.

Passthrough GPUs are read from `hostpciN` in `qm config` (`0000:01:00`, `01:00.0`, `mapping=xxx`, `10de:2684` forms),
enriched with model / vendor:device from `lspci` or sysfs. The VM **Hardware** tab lists one disk and one GPU per row
and lets you edit vCPU, memory and disk paths while the VM is fully powered off (libvirt: `virsh define` on the patched
XML; PVE: `qm set --cores/--memory/--scsiN`); changes apply on the next power on.

## Commands

```bash
vmworks --addr 192.168.0.1:8008             # quick test: serve in the foreground
vmworks --install --addr 192.168.0.1:8008   # install as a system service (auto-start)
vmworks init --addr 0.0.0.0:8008            # initialize only (prints password)
vmworks serve --addr 0.0.0.0:8008           # serve
vmworks host-check                          # read-only host / GPU passthrough check
vmworks host-prepare                        # fix: packages, kernel args, vfio modules, libvirtd, groups
vmworks host-prepare --reboot --host-user ubuntu   # fix and reboot
vmworks --mcp                               # enable read-only MCP
vmworks --reset-password --user admin
vmworks --version
```

```bash
vmworks-agent --server https://vm.example.com:8008 --token <token> --name gpu-node-01
vmworks-agent --listen-addr 0.0.0.0:9000 --token <token>   # server dial-in fallback
vmworks-agent prepare                                      # read-only host check
vmworks-agent prepare --apply --reboot                     # fix and reboot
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
| POST | `/api/nodes/{id}/prepare` | Host environment check / one-shot fix (`{"apply":false,"reboot":false}`) |
| GET | `/api/nodes/{id}/terminal` | WS: host shell |
| GET | `/api/vms` · `/api/vms/{id}` | VM list / detail |
| PATCH | `/api/vms/{id}` | Update connection settings |
| POST | `/api/vms/{id}/action` | `start` / `shutdown` / `reboot` / `destroy` / `suspend` / `resume` |
| GET | `/api/vms/{id}/connection` | Protocol connection info |
| GET | `/api/vms/{id}/remote.rdp` | Download `.rdp` |
| GET | `/api/vms/{id}/remote.vnc` | Download a `.vnc` file that UltraVNC Viewer opens directly |
| GET | `/api/vms/{id}/terminal` | WS: VM SSH terminal |
| GET | `/api/vms/{id}/tunnel` | WS ↔ TCP tunnel |
| GET | `/api/export/vm-connections` | Export all VM connection info (SSH / RDP / VNC / SPICE / RustDesk, passwords included) as a JSON backup file |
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
internal/hostprep/    host environment check / one-shot fix (IOMMU, VFIO, qemu, libvirt, groups)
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
