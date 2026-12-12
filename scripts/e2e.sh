#!/usr/bin/env bash
# Runs the Go e2e tests against the real Worker in workerd via `wrangler dev`.
# Usage: scripts/e2e.sh   (from the repo root; needs pnpm install in worker/ and Go)
set -euo pipefail
cd "$(dirname "$0")/.."

PORT="${RELAY_E2E_PORT:-8787}"
SECRET="$(openssl rand -hex 24)"
LOG="$(mktemp)"

(cd worker && exec pnpm exec wrangler dev --port "$PORT" \
  --var "ALLOW:127.0.0.1:18443,127.0.0.1:18080" --var "SECRETS:$SECRET") >"$LOG" 2>&1 &
WRANGLER=$!
trap 'kill "$WRANGLER" 2>/dev/null || true; wait "$WRANGLER" 2>/dev/null || true; rm -f "$LOG"' EXIT

for _ in $(seq 1 60); do
  if curl -s -o /dev/null "http://127.0.0.1:$PORT/"; then break; fi
  sleep 0.5
done
curl -s -o /dev/null "http://127.0.0.1:$PORT/" || { echo "wrangler dev did not start:"; cat "$LOG"; exit 1; }

RELAY_E2E_URL="http://127.0.0.1:$PORT" RELAY_E2E_SECRET="$SECRET" go test -tags e2e -count=1 -run E2E ./relay "$@"
