#!/usr/bin/env bash
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
PORT=${PORT:-18443}
BASE="http://127.0.0.1:${PORT}"
WORK=$(mktemp -d)
PID=""

cleanup() {
  if [ -n "$PID" ] && kill -0 "$PID" 2>/dev/null; then
    kill "$PID" 2>/dev/null || true
    wait "$PID" 2>/dev/null || true
  fi
  rm -rf "$WORK"
}
trap cleanup EXIT

cd "$ROOT"
go build -o "$WORK/linkbox" ./cmd/linkbox
ADDR="127.0.0.1:${PORT}" DB_PATH="$WORK/linkbox.db" "$WORK/linkbox" >"$WORK/server.log" 2>&1 &
PID=$!

ready=no
for _ in $(seq 1 100); do
  if curl -fsS "$BASE/healthz" >/dev/null 2>&1; then
    ready=yes
    break
  fi
  if ! kill -0 "$PID" 2>/dev/null; then
    echo "server exited before becoming ready"
    cat "$WORK/server.log"
    exit 1
  fi
  sleep 0.1
done
if [ "$ready" != yes ]; then
  echo "server did not become ready"
  cat "$WORK/server.log"
  exit 1
fi
echo "PASS http ready"

created=$(curl -fsS -X POST "$BASE/api/links" \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/linkbox","title":"Linkbox smoke test","tag":"Demo"}')
id=$(printf '%s' "$created" | sed -n 's/.*"id":\([0-9][0-9]*\).*/\1/p')
if [ -z "$id" ]; then
  echo "FAIL create did not return an id: $created"
  exit 1
fi
echo "PASS create 201 id=$id"

list=$(curl -fsS "$BASE/api/links?q=Linkbox")
if ! printf '%s' "$list" | grep -q '"title":"Linkbox smoke test"'; then
  echo "FAIL list did not contain the created link"
  exit 1
fi
echo "PASS list and search"

deleted=$(curl -sS -o /dev/null -w '%{http_code}' -X DELETE "$BASE/api/links/$id")
if [ "$deleted" != 204 ]; then
  echo "FAIL delete returned $deleted"
  exit 1
fi
missing=$(curl -sS -o /dev/null -w '%{http_code}' "$BASE/api/links/$id")
if [ "$missing" != 404 ]; then
  echo "FAIL deleted link returned $missing"
  exit 1
fi
echo "PASS delete 204 and missing 404"

curl -fsS "$BASE/" | grep -q '<title>Linkbox</title>'
curl -fsS "$BASE/static/app.js" | grep -q 'fetch'
echo "PASS index and static assets"
echo "PASS all smoke checks"
