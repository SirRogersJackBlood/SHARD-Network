#!/bin/sh
# Install and enroll a SHARD node on Linux, then run it as a systemd service.
#   sudo sh install-node.sh <verifier-url> <operator-0x-address> [node-name]
# Run from the folder that contains the shard-node binary.
set -eu
VERIFIER=${1:?usage: install-node.sh <verifier-url> <operator-address> [name]}
OPERATOR=${2:?usage: install-node.sh <verifier-url> <operator-address> [name]}
NAME=${3:-}
HERE=$(cd "$(dirname "$0")" && pwd)
BIN=$HERE/shard-node
[ -x "$BIN" ] || BIN=$HERE/../shard-node
[ "$(id -u)" = 0 ] || { echo "Run with sudo." >&2; exit 1; }
[ -e /dev/tpmrm0 ] || { echo "No TPM resource manager (/dev/tpmrm0). Is TPM 2.0 enabled in the firmware?" >&2; exit 1; }

getent group tss >/dev/null || groupadd --system tss
id shard-node >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin --gid tss shard-node
install -m 0755 "$BIN" /usr/local/bin/shard-node
install -d -m 0700 -o shard-node -g tss /var/lib/shard-node

if [ ! -f /var/lib/shard-node/state.json ]; then
  echo "Enrolling this machine's TPM with $VERIFIER ..."
  /usr/local/bin/shard-node enroll -verifier "$VERIFIER" -operator "$OPERATOR" -name "$NAME" -state /var/lib/shard-node/state.json
  chown shard-node:tss /var/lib/shard-node/state.json
fi

install -m 0644 "$HERE/shard-node.service" /etc/systemd/system/shard-node.service
systemctl daemon-reload
systemctl enable --now shard-node
echo "Running. Logs: journalctl -u shard-node -f   Status: sudo shard-node status -state /var/lib/shard-node/state.json"
