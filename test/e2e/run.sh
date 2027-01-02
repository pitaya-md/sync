#!/bin/sh
set -eu

root=$(cd "$(dirname "$0")/../.." && pwd)
work=$(mktemp -d)
cleanup() {
	status=$?
	for pid in "$work"/*.pid; do
		[ -f "$pid" ] && kill "$(cat "$pid")" 2>/dev/null || true
	done
	if [ "$status" -ne 0 ]; then
		for log in "$work"/*.log; do
			[ -f "$log" ] || continue
			echo "== $log"
			tail -n 50 "$log"
		done
	fi
	rm -rf "$work"
}
trap cleanup EXIT

export PITAYA_SERVER_ENV=production
export PITAYA_DEPLOYMENT=cluster
export PITAYA_PROTECTION=off
export PITAYA_DATABASE_URL="${PITAYA_E2E_DATABASE_URL:-postgres://pitaya:pitaya@127.0.0.1:5432/pitaya_sync?sslmode=disable}"
export PITAYA_STORAGE_BACKEND=local
export PITAYA_STORAGE_ENDPOINT="${PITAYA_E2E_S3_ENDPOINT:-127.0.0.1:9000}"
export PITAYA_STORAGE_ACCESS_KEY=minioadmin
export PITAYA_STORAGE_SECRET_KEY=minioadmin
export PITAYA_STORAGE_BUCKET=pitaya-snapshots
export PITAYA_AUTH_ACCESS_TOKEN_SECRET=e2e-secret-that-is-at-least-32-characters
export PITAYA_VAULT_KEY_SECRET=e2e-vault-key-secret-at-least-32-chars
export PITAYA_RATE_LIMIT_REQUESTS_PER_SECOND=1000
export PITAYA_RATE_LIMIT_BURST=1000
export PITAYA_RATE_LIMIT_SENSITIVE_REQUESTS_PER_SECOND=100
export PITAYA_RATE_LIMIT_SENSITIVE_BURST=100
export PITAYA_SERVER_DRAIN_DELAY=2s
export PITAYA_COLLAB_FLUSH_INTERVAL=1s
export PITAYA_JOBS_SWEEP_INTERVAL=2s

port_a=${PITAYA_E2E_PORT:-8080}
port_b=$((port_a + 1))
port_minimal=$((port_a + 2))
port_single=$((port_a + 3))
port_disk=$((port_a + 4))

for port in "$port_a" "$port_b" "$port_minimal" "$port_single" "$port_disk"; do
	if curl -sf "http://127.0.0.1:$port/health" >/dev/null; then
		echo "port $port is already serving; stop the running sync server first"
		exit 1
	fi
done

go build -o "$work/pitaya-sync" "$root/cmd/server"
PITAYA_SERVER_PUBLIC_URL=http://127.0.0.1 "$work/pitaya-sync" migrate up

start() {
	name=$1
	port=$2
	shift 2
	env PITAYA_SERVER_PORT="$port" PITAYA_SERVER_PUBLIC_URL="http://127.0.0.1:$port" "$@" \
		"$work/pitaya-sync" >"$work/$name.log" 2>&1 &
	echo $! >"$work/$name.pid"
}

smtp="PITAYA_MAIL_DRIVER=smtp PITAYA_MAIL_HOST=127.0.0.1 PITAYA_MAIL_PORT=1025 PITAYA_MAIL_TLS_MODE=none"
start a "$port_a" $smtp
start b "$port_b" $smtp
start minimal "$port_minimal" PITAYA_MAIL_DRIVER=none PITAYA_TENANCY_MODE=multi PITAYA_FEATURES=
start single "$port_single" PITAYA_DEPLOYMENT=single PITAYA_DATABASE_MIGRATE_ON_START=true $smtp

wait_ready() {
	for port in "$@"; do
		tries=0
		until curl -sf "http://127.0.0.1:$port/ready" >/dev/null; do
			tries=$((tries + 1))
			[ "$tries" -lt 60 ] || { echo "instance on :$port not ready"; exit 1; }
			sleep 0.5
		done
	done
}
wait_ready "$port_a" "$port_b" "$port_minimal" "$port_single"

cd "$root"
PITAYA_E2E_URL_A="http://127.0.0.1:$port_a" \
	PITAYA_E2E_URL_B="http://127.0.0.1:$port_b" \
	PITAYA_E2E_URL_MINIMAL="http://127.0.0.1:$port_minimal" \
	PITAYA_E2E_DRAIN_B="kill $(cat "$work/b.pid")" \
	go test -tags e2e ./test/e2e/... -count=1 -race -v "$@"

single="http://127.0.0.1:$port_single"
PITAYA_E2E_URL_A="$single" \
	PITAYA_E2E_URL_B="$single" \
	PITAYA_E2E_URL_MINIMAL="http://127.0.0.1:$port_minimal" \
	go test -tags e2e ./test/e2e/... -count=1 -race -v -run 'TestSyncContracts|TestGuestScope|TestGroupsAndPathAccess|TestKeysPreloginAndReset|TestNoteShares' "$@"

# Every instance drains the same queue of blob deletions, so two storages never run together.
for name in a b minimal single; do
	kill "$(cat "$work/$name.pid")" 2>/dev/null || true
	wait "$(cat "$work/$name.pid")" 2>/dev/null || true
	rm "$work/$name.pid"
done
start disk "$port_disk" PITAYA_DEPLOYMENT=single PITAYA_STORAGE_BACKEND=disk PITAYA_STORAGE_PATH="$work/blobs" $smtp
wait_ready "$port_disk"

disk="http://127.0.0.1:$port_disk"
PITAYA_E2E_URL_A="$disk" \
	PITAYA_E2E_URL_B="$disk" \
	go test -tags e2e ./test/e2e/... -count=1 -race -v -run 'TestSyncContracts|TestNoteShares' "$@"
