#!/usr/bin/env bash
# Starts a throwaway accounts controller and makes its one account.
# Usage: controller.sh DATA_DIR PUBLIC_URL PASSWORD; prints the session cookie's value.
set -euo pipefail
data=$1 public=$2 password=$3
REET_DATA_DIR=$data REET_ADDR=127.0.0.1:8080 REET_PUBLIC_URL=$public REET_AUTH=accounts \
	nohup reet serve >"$data/serve.log" 2>&1 &
echo $! >"$data/serve.pid"
for _ in $(seq 60); do curl -fsS http://127.0.0.1:8080/api/version >/dev/null 2>&1 && break || sleep 1; done
curl -fsS -D - -o /dev/null -H 'Content-Type: application/json' \
	-d "{\"name\":\"Pilot\",\"email\":\"pilot@example.com\",\"password\":\"$password\"}" \
	http://127.0.0.1:8080/api/v2/auth/setup | sed -n 's/^[Ss]et-[Cc]ookie: reet_session=\([^;]*\).*/\1/p'
