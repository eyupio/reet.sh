#!/usr/bin/env bash
# tunnel.sh PROVIDER: opens a short-lived public HTTPS address for 127.0.0.1:8080, prints it and
# leaves the tunnel's process id in tunnel.pid. Quick tunnels refuse shared runner addresses at
# times, so the caller tries one provider after another.
set -uo pipefail
log=tunnel-$1.log
case $1 in
cloudflare)
	[ -x cloudflared ] || { curl -fsSL -o cloudflared https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-amd64 && chmod +x cloudflared; }
	nohup ./cloudflared tunnel --no-autoupdate --url http://127.0.0.1:8080 >"$log" 2>&1 &
	pattern='https://[a-z0-9-]*\.trycloudflare\.com'
	;;
localtunnel)
	nohup npx -y localtunnel --port 8080 >"$log" 2>&1 &
	pattern='https://[a-z0-9-]*\.loca\.lt'
	;;
serveo | lhr)
	[ -f ~/.ssh/id_ed25519 ] || ssh-keygen -q -t ed25519 -N '' -f ~/.ssh/id_ed25519
	target=serveo.net pattern='https://[a-z0-9-]*\.serveo[a-z]*\.[a-z]*'
	[ "$1" = lhr ] && target=nokey@localhost.run pattern='https://[a-z0-9.-]*\.lhr\.life'
	nohup ssh -o StrictHostKeyChecking=accept-new -o ServerAliveInterval=30 -o ExitOnForwardFailure=yes -T \
		-R 80:127.0.0.1:8080 "$target" >"$log" 2>&1 </dev/null &
	;;
*) exit 2 ;;
esac
echo $! >tunnel.pid
for _ in $(seq 40); do
	url=$(grep -ao "$pattern" "$log" 2>/dev/null | head -n 1)
	[ -n "$url" ] && { echo "$url"; exit 0; }
	sleep 1
done
kill "$(cat tunnel.pid)" 2>/dev/null
tail -n 3 "$log" >&2
exit 1
