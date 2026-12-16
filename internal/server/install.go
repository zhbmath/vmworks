package server

import (
	"compress/gzip"
	"io"
)

func gzipReader(r io.Reader) (io.ReadCloser, error) {
	return gzip.NewReader(r)
}

// agentInstallScript 是节点代理的一键安装脚本。占位符 {{SERVER_URL}} 与 {{TOKEN}}
// 在响应时替换为实际值。
const agentInstallScript = `#!/bin/sh
# vmworks 节点代理安装脚本（由服务端生成）
# 用法： curl -fsSL <server>/install.sh | sudo sh -s -- --server <server> --token <token>
set -eu

SERVER_URL="${SERVER_URL:-{{SERVER_URL}}}"
TOKEN="${TOKEN:-{{TOKEN}}}"
AGENT_NAME="${AGENT_NAME:-$(hostname 2>/dev/null || echo node)}"
INSECURE="${INSECURE:-0}"
PREPARE="${PREPARE:-0}"

while [ $# -gt 0 ]; do
  case "$1" in
    --server)    SERVER_URL="$2"; shift 2 ;;
    --server=*)  SERVER_URL="${1#*=}"; shift ;;
    --token)     TOKEN="$2"; shift 2 ;;
    --token=*)   TOKEN="${1#*=}"; shift ;;
    --name)      AGENT_NAME="$2"; shift 2 ;;
    --name=*)    AGENT_NAME="${1#*=}"; shift ;;
    --insecure)  INSECURE=1; shift ;;
    --prepare)   PREPARE=1; shift ;;
    -h|--help)   echo "用法: $0 --server <url> --token <token> [--name <node>] [--insecure] [--prepare]"; exit 0 ;;
    --)          shift ;;
    *)           echo "未知参数: $1" >&2; exit 1 ;;
  esac
done

if [ -z "$TOKEN" ]; then
  echo "缺少接入令牌：请在控制台「添加节点」中复制完整安装命令" >&2
  exit 1
fi

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$OS" in
  linux|darwin) ;;
  *) echo "不支持的平台: $OS" >&2; exit 1 ;;
esac

MACHINE=$(uname -m)
case "$MACHINE" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo "不支持的架构: $MACHINE" >&2; exit 1 ;;
esac

SERVER_URL="${SERVER_URL%/}"
URL="$SERVER_URL/dl/vmworks-agent-$OS-$ARCH"
BIN=/usr/local/bin/vmworks-agent
TMP=$(mktemp)

download() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$1" -o "$2"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$2" "$1"
  else
    echo "需要 curl 或 wget" >&2
    exit 1
  fi
}

echo "==> 下载节点程序: $URL"
download "$URL" "$TMP"
install -m 0755 "$TMP" "$BIN"
rm -f "$TMP"

ARGS="--server $SERVER_URL --token $TOKEN --name $AGENT_NAME"
if [ "$INSECURE" = "1" ]; then
  ARGS="$ARGS --insecure"
fi

if command -v systemctl >/dev/null 2>&1 && [ -d /etc/systemd/system ]; then
  cat > /etc/systemd/system/vmworks-agent.service <<EOF
[Unit]
Description=vmworks node agent
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=$BIN $ARGS
Restart=always
RestartSec=5
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
EOF
  systemctl daemon-reload
  systemctl enable vmworks-agent >/dev/null 2>&1 || true
  systemctl restart vmworks-agent
  echo "==> 已安装并启动 systemd 服务 vmworks-agent"
  systemctl --no-pager --lines=0 status vmworks-agent || true
else
  echo "==> 未检测到 systemd，请自行在后台启动："
  echo "    $BIN $ARGS"
fi

echo "==> 宿主机虚拟化环境检查（IOMMU / VFIO / qemu / libvirt）"
if [ "$PREPARE" = "1" ]; then
  echo "    按 --prepare 要求自动安装软件包并写入内核与模块配置 ..."
  "$BIN" prepare --apply --user "${SUDO_USER:-root}" || true
else
  "$BIN" prepare || true
  echo "    如需自动安装 qemu/libvirt、配置 IOMMU/VFIO 与内核参数，可执行："
  echo "        $BIN prepare --apply"
fi

echo "==> 完成。回到控制台刷新节点列表即可看到该节点上线。"
`
