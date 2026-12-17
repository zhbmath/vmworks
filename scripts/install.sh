#!/bin/sh
# vmworks 服务端一键安装脚本
#
# 用法：
#   bash <(curl -fsSL https://raw.githubusercontent.com/zhbmath/vmworks/main/scripts/install.sh)
#   bash <(curl -fsSL https://raw.githubusercontent.com/zhbmath/vmworks/main/scripts/install.sh) --addr 10.0.0.5:8008
#   curl -fsSL <server>/install.sh | sudo sh -s -- --addr 0.0.0.0:8008
#   也可以直接从 GitHub Releases 下载二进制：
#   curl -fL -o vmworks https://github.com/zhbmath/vmworks/releases/latest/download/vmworks-linux-amd64
#
# 支持 debian / ubuntu / centos / rocky 等使用 systemd 的发行版。
set -eu

BASE_URL="${VMWORKS_DL:-https://github.com/zhbmath/vmworks/releases/latest/download}"
ADDR="${VMWORKS_ADDR:-0.0.0.0:8008}"
DATA_DIR="${VMWORKS_DATA_DIR:-/var/lib/vmworks}"
ENABLE_MCP=0
HOST_PREPARE=0

usage() {
  cat <<'USAGE'
vmworks 服务端安装脚本

  --addr <host:port>   监听地址，默认 0.0.0.0:8008
  --data-dir <dir>     数据目录，默认 /var/lib/vmworks
  --dl <base-url>      二进制下载地址前缀
  --mcp                启用只读 MCP 端点
  --host-prepare       同时检查并配置本机虚拟化 / GPU 直通环境
  -h, --help           显示帮助
USAGE
}

while [ $# -gt 0 ]; do
  case "$1" in
    --addr)      ADDR="$2"; shift 2 ;;
    --addr=*)    ADDR="${1#*=}"; shift ;;
    --data-dir)  DATA_DIR="$2"; shift 2 ;;
    --data-dir=*) DATA_DIR="${1#*=}"; shift ;;
    --dl)        BASE_URL="$2"; shift 2 ;;
    --dl=*)      BASE_URL="${1#*=}"; shift ;;
    --mcp)       ENABLE_MCP=1; shift ;;
    --host-prepare) HOST_PREPARE=1; shift ;;
    -h|--help)   usage; exit 0 ;;
    --)          shift ;;
    *)           echo "未知参数: $1" >&2; usage; exit 1 ;;
  esac
done

if [ "$(id -u)" != "0" ]; then
  echo "请使用 root 运行（或 sudo）" >&2
  exit 1
fi

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
MACHINE=$(uname -m)
case "$MACHINE" in
  x86_64|amd64)  ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo "不支持的架构: $MACHINE" >&2; exit 1 ;;
esac
if [ "$OS" != "linux" ]; then
  echo "该脚本仅支持 Linux；其它平台请直接从 releases 下载二进制运行" >&2
  exit 1
fi

MCP_FLAG=""
if [ "$ENABLE_MCP" = "1" ]; then
  MCP_FLAG="--mcp"
fi

BIN=/usr/local/bin/vmworks
TMP=$(mktemp)
URL="$BASE_URL/vmworks-$OS-$ARCH"

echo "==> 下载 vmworks ($OS/$ARCH)"
echo "    $URL"
if command -v curl >/dev/null 2>&1; then
  curl -fsSL "$URL" -o "$TMP"
elif command -v wget >/dev/null 2>&1; then
  wget -qO "$TMP" "$URL"
else
  echo "需要 curl 或 wget" >&2
  exit 1
fi
install -m 0755 "$TMP" "$BIN"
rm -f "$TMP"

echo "==> 初始化并打印登录信息"
"$BIN" init --addr "$ADDR" --data-dir "$DATA_DIR" $MCP_FLAG

if [ "$HOST_PREPARE" = "1" ]; then
  echo "==> 检查并配置本机虚拟化 / GPU 直通环境"
  "$BIN" host-prepare --host-user "${SUDO_USER:-root}" || true
else
  echo "==> 本机虚拟化环境检查（不修改系统）"
  "$BIN" host-check || true
  echo "    如需自动安装 qemu/libvirt、配置 IOMMU/VFIO，可执行： $BIN host-prepare"
fi

if command -v systemctl >/dev/null 2>&1 && [ -d /etc/systemd/system ]; then
  echo "==> 安装 systemd 服务"
  cat > /etc/systemd/system/vmworks.service <<EOF
[Unit]
Description=vmworks - virtual machine manager
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=$BIN serve --addr $ADDR --data-dir $DATA_DIR $MCP_FLAG
Restart=always
RestartSec=3
LimitNOFILE=65536
WorkingDirectory=$DATA_DIR

[Install]
WantedBy=multi-user.target
EOF
  systemctl daemon-reload
  systemctl enable vmworks >/dev/null 2>&1 || true
  systemctl restart vmworks
  sleep 1
  systemctl --no-pager --lines=0 status vmworks || true
  echo "==> 完成。浏览器打开上面的登录地址即可使用。"
else
  echo "==> 未检测到 systemd，请手动启动："
  echo "    $BIN serve --addr $ADDR --data-dir $DATA_DIR $MCP_FLAG"
fi
