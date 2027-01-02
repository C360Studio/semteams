#!/usr/bin/env bash
# Checks that Caddy prints no sign-in code or state with the given Caddyfile.
#
#   ui/scripts/check-caddy-logs.sh ui/Caddyfile
#
# It starts that Caddy in one container beside a stand-in backend (a second
# Caddy), sends callbacks with marked values that succeed, are refused, and find
# the backend down, and reads everything Caddy printed. It needs Docker and
# opens no port on this machine. BACKEND_HOST and GRAPHQL_HOST are set, as the
# tasks and compose files that start Caddy set them, and the file must also be
# valid without them.
#
# Exit status: 0 no marked value printed, 1 one was printed, 2 the check did not run.
set -euo pipefail

file="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"

inside='
cat > /tmp/backend <<"EOF"
{
	admin off
	auto_https off
}
:8080 {
	route {
		redir /auth/login https://127.0.0.1:1/?state=MARKED-STATE 303
		@refused query refused=yes
		respond @refused "refused" 403
		redir /auth/callback /health 303
		respond "ok"
	}
}
EOF
XDG_CONFIG_HOME=/tmp/b caddy run --adapter caddyfile --config /tmp/backend >/dev/null 2>&1 &
backend=$!
env -u BACKEND_HOST -u GRAPHQL_HOST caddy validate --adapter caddyfile --config /etc/caddy/Caddyfile >/tmp/log 2>&1 ||
	{ cat /tmp/log; echo "Caddy refuses the file when its variables are unset"; exit 2; }
caddy run --adapter caddyfile --config /etc/caddy/Caddyfile >/tmp/log 2>&1 &
site=http://127.0.0.1:3000
callback="$site/auth/callback?state=MARKED-STATE&code=MARKED-CODE"
i=0
until wget -q -O /dev/null "$site/health"; do
	i=$((i + 1))
	[ $i -lt 50 ] || { cat /tmp/log; echo "Caddy did not start"; exit 2; }
	sleep 0.1
done
ask() { wget -S -q -O /dev/null "$@" 2>&1 | grep -m1 -o "HTTP/1.1 [0-9]*" | cut -d" " -f2; }
# Each answer is checked, so that a wrong route cannot pass for a clean log.
got="$(ask "$site/auth/login") $(ask "$callback") $(ask "$callback&refused=yes") $(ask --header "Referer: $callback" "$site/health")"
kill $backend; wait $backend 2>/dev/null
got="$got $(ask "$callback")"
sleep 0.5
echo "answers: $got"
[ "$got" = "303 303 403 200 502" ] || { cat /tmp/log; exit 2; }
[ "$(grep -c /auth/callback /tmp/log)" -ge 3 ] || { cat /tmp/log; echo "the callbacks are not in the log"; exit 2; }
if grep -n MARKED /tmp/log; then echo "a sign-in value is in the log"; exit 1; fi
echo "no sign-in value in $(wc -l < /tmp/log) log lines"
'

status=0
docker run --rm --network none --add-host backend:127.0.0.1 --add-host ui:127.0.0.1 \
	-e LOG_LEVEL=DEBUG -e BACKEND_HOST=backend:8080 -e GRAPHQL_HOST=backend:8080 -v "$file:/etc/caddy/Caddyfile:ro" \
	caddy:2-alpine sh -c "$inside" || status=$?
case $status in 0 | 1) exit $status ;; *) exit 2 ;; esac
