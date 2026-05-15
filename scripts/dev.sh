#!/usr/bin/env bash
# redivisor — local development launcher.
#
# Starts the Go API server (`redivisor serve`) and the Vite dev server
# side by side. The Vite server proxies /api, /healthz, /readyz back to
# the Go server so the dashboard talks to a single origin.
#
# Sandbox state lives under ./.dev (master key + sqlite + backups) and
# is git-ignored. Delete it any time to start from scratch.
#
# Usage:
#   scripts/dev.sh                  # 127.0.0.1:8080 + dashboard on :5173
#   REDIVISOR_DEV_ADDR=:9090 scripts/dev.sh
#   REDIVISOR_DEV_WEB_PORT=5174 scripts/dev.sh
#
# Stop with Ctrl-C; both processes are torn down in lockstep.

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

DEV_DIR="$REPO_ROOT/.dev"
KEY_FILE="$DEV_DIR/master.key"
mkdir -p "$DEV_DIR/data" "$DEV_DIR/backups"

if [[ ! -f "$KEY_FILE" ]]; then
  echo "redivisor-dev: generating master key → $KEY_FILE"
  umask 077
  openssl rand -base64 32 > "$KEY_FILE"
fi
chmod 600 "$KEY_FILE"

REDIVISOR_MASTER_KEY="$(cat "$KEY_FILE")"
export REDIVISOR_MASTER_KEY

ADDR="${REDIVISOR_DEV_ADDR:-127.0.0.1:8080}"
WEB_PORT="${REDIVISOR_DEV_WEB_PORT:-5173}"
LOG_LEVEL="${REDIVISOR_DEV_LOG_LEVEL:-info}"

# Ensure required tools are present early so the error message lands
# before we start spawning background processes.
command -v go    >/dev/null 2>&1 || { echo "redivisor-dev: go is not installed";    exit 1; }
command -v pnpm  >/dev/null 2>&1 || { echo "redivisor-dev: pnpm is not installed";  exit 1; }

# Install web deps if pnpm-lock.yaml is newer than node_modules. Cheap
# when up-to-date.
if [[ ! -d "$REPO_ROOT/web/node_modules" \
      || "$REPO_ROOT/web/pnpm-lock.yaml" -nt "$REPO_ROOT/web/node_modules/.package-lock.json" ]]; then
  echo "redivisor-dev: installing web dependencies..."
  pnpm --dir "$REPO_ROOT/web" install --frozen-lockfile
fi

GO_PID=""
WEB_PID=""

cleanup() {
  local code=$?
  trap - INT TERM EXIT
  if [[ -n "$WEB_PID" ]] && kill -0 "$WEB_PID" 2>/dev/null; then
    kill -INT "$WEB_PID" 2>/dev/null || true
  fi
  if [[ -n "$GO_PID"  ]] && kill -0 "$GO_PID"  2>/dev/null; then
    kill -INT "$GO_PID"  2>/dev/null || true
  fi
  wait 2>/dev/null || true
  exit "$code"
}
trap cleanup INT TERM EXIT

# Build a browser-friendly URL: an ADDR that starts with ':' is shorthand
# for "all interfaces on this port", but a browser needs an explicit host.
if [[ "$ADDR" == :* ]]; then
  API_URL="http://127.0.0.1$ADDR"
else
  API_URL="http://$ADDR"
fi

cat <<EOF
redivisor-dev
  API:        $API_URL  (raw: $ADDR)
  Dashboard:  http://127.0.0.1:$WEB_PORT
  Sandbox:    $DEV_DIR
  Master key: $KEY_FILE (chmod 600, git-ignored)
EOF
echo

# Backend (Go) -----------------------------------------------------------------
go run ./cmd/redivisor serve \
  --addr "$ADDR" \
  --data-dir "$DEV_DIR/data" \
  --backup-dir "$DEV_DIR/backups" \
  --log-format console \
  --log-level "$LOG_LEVEL" &
GO_PID=$!

# Frontend (Vite) --------------------------------------------------------------
REDIVISOR_API_ORIGIN="http://$ADDR" \
  pnpm --dir "$REPO_ROOT/web" dev --host 127.0.0.1 --port "$WEB_PORT" &
WEB_PID=$!

# `wait -n` returns as soon as either child exits, so we tear the other
# one down instead of leaving a half-running stack.
if wait -n 2>/dev/null; then
  :
else
  : # one of the children exited non-zero; cleanup runs via trap
fi
