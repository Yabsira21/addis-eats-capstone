#!/usr/bin/env bash
set -euo pipefail

export PORT="${PORT:-18080}"
export JWT_SECRET="${JWT_SECRET:-test-shutdown-secret-at-least-32-chars}"
export ALLOWED_ORIGINS="${ALLOWED_ORIGINS:-http://localhost:3000}"

go build -o /tmp/addis-eats-probe ./cmd/api
/tmp/addis-eats-probe &
PID=$!

sleep 1
curl -fsS "http://127.0.0.1:${PORT}/v1/healthcheck" >/dev/null

START=$(date +%s)
kill -TERM "$PID"
wait "$PID"
ELAPSED=$(( $(date +%s) - START ))

rm -f /tmp/addis-eats-probe
echo "Clean shutdown in ${ELAPSED}s (target <= 20s)"
test "$ELAPSED" -le 20
