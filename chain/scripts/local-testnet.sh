#!/usr/bin/env bash
# Added for SHARD (see chain/NOTICE): run a 4-validator SHARD testnet on this machine.
# Every validator is its own process, and every port listens on 127.0.0.1 only.
#
#   scripts/local-testnet.sh start   # build first: CGO_ENABLED=1 go build -o build/ ./cmd/shardd
#   scripts/local-testnet.sh stop
#
# Node 0 serves EVM JSON-RPC on http://127.0.0.1:8545 and CometBFT RPC on http://127.0.0.1:26657.
# Testnet SHRD has no value. Needs bash and GNU sed (Git Bash on Windows, Linux).
set -euo pipefail
cd "$(dirname "$0")/.."
BIN=./build/shardd
[ -x "$BIN" ] || BIN=./build/shardd.exe
DIR=./.testnets
CHAIN_ID=shard_731337-1

stop() {
  for p in "$DIR"/node*/shardd.pid; do
    [ -f "$p" ] && kill "$(cat "$p")" 2>/dev/null || true
    rm -f "$p"
  done
  if command -v taskkill >/dev/null 2>&1; then taskkill //F //IM shardd.exe >/dev/null 2>&1 || true; fi
}

case "${1:-start}" in
stop)
  stop
  echo "stopped"
  ;;
start)
  stop
  rm -rf "$DIR"
  "$BIN" testnet init-files --validator-count 4 --single-host --output-dir "$DIR" \
    --keyring-backend test --commit-timeout 1s --config-changes mempool.type=app >/dev/null
  for i in 0 1 2 3; do
    cfg="$DIR/node$i/shardd/config"
    sed -i -e 's#tcp://0.0.0.0:#tcp://127.0.0.1:#g' -e 's#"0.0.0.0:#"127.0.0.1:#g' "$cfg/config.toml" "$cfg/app.toml"
    # The node reads its chain ID from client.toml at start; init-files does not write one.
    if [ -f "$cfg/client.toml" ]; then
      sed -i "s#^chain-id = \"\"#chain-id = \"$CHAIN_ID\"#" "$cfg/client.toml"
    else
      printf 'chain-id = "%s"\nkeyring-backend = "test"\n' "$CHAIN_ID" >"$cfg/client.toml"
    fi
    "$BIN" start --home "$DIR/node$i/shardd" >"$DIR/node$i/shardd.log" 2>&1 &
    echo $! >"$DIR/node$i/shardd.pid"
  done
  echo "4 validators starting; logs in $DIR/node*/shardd.log"
  echo "EVM JSON-RPC  http://127.0.0.1:8545   (chain ID 731337)"
  echo "CometBFT RPC  http://127.0.0.1:26657"
  echo "Funded key    $DIR/node0/shardd/key_seed.json (testnet only)"
  ;;
*)
  echo "usage: $0 start|stop" >&2
  exit 2
  ;;
esac
