#!/usr/bin/env bash
# Opens a short-lived public HTTPS address for 127.0.0.1:8080 and prints it. Quick tunnels refuse shared
# runner addresses at times, so it tries one a few times and then two others.
set -uo pipefail
found() { # LOG PATTERN SECONDS
	for _ in $(seq "$3"); do
		url=$(grep -ao "$2" "$1" 2>/dev/null | head -n 1)
		[ -n "$url" ] && { echo "$url"; return 0; }
		sleep 1
	done
	return 1
}
curl -fsSL -o cloudflared https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-amd64 && chmod +x cloudflared
for try in 1 2 3; do
	nohup ./cloudflared tunnel --no-autoupdate --url http://127.0.0.1:8080 >"tunnel-cf-$try.log" 2>&1 &
	pid=$!
	found "tunnel-cf-$try.log" 'https://[a-z0-9-]*\.trycloudflare\.com' 30 && exit 0
	kill $pid 2>/dev/null
	sleep $((try * 20))
done
ssh_tunnel() { # LOG PATTERN SSH-ARGS...
	local log=$1 pattern=$2
	shift 2
	nohup ssh -o StrictHostKeyChecking=accept-new -o ServerAliveInterval=30 -o ExitOnForwardFailure=yes -T "$@" >"$log" 2>&1 </dev/null &
	found "$log" "$pattern" 40
}
[ -f ~/.ssh/id_ed25519 ] || ssh-keygen -q -t ed25519 -N '' -f ~/.ssh/id_ed25519
ssh_tunnel tunnel-lhr.log 'https://[a-z0-9-]*\.lhr\.life' -R 80:127.0.0.1:8080 nokey@localhost.run && exit 0
ssh_tunnel tunnel-pinggy.log 'https://[a-z0-9-]*\.[a-z0-9-]*\.pinggy\.link' -p 443 -R0:127.0.0.1:8080 a.pinggy.io && exit 0
tail -n 5 tunnel-*.log >&2
exit 1
