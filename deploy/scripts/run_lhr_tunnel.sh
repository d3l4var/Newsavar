#!/usr/bin/env bash
# Persistent public tunnel for the news platform via localhost.run (free tier).
#
# localhost.run assigns a rotating *.app.lhr.life hostname and prints it on
# connect. This wrapper:
#   1. starts the reverse tunnel,
#   2. records the assigned URL in /root/tunnel_url.txt (single source of truth
#      for scripts and for the operator),
#   3. health-checks the public URL every 30s and tears the tunnel down after two
#      consecutive failures so systemd (Restart=always) reconnects with a fresh
#      hostname instead of leaving a dead endpoint behind (the free tier drops an
#      anonymous session roughly every 20 minutes; a shorter probe interval keeps
#      the dead window near a minute instead of three).
set -uo pipefail

URL_FILE=/root/tunnel_url.txt
LOG=/var/log/lhr-tunnel.log
: > "$LOG"

ssh -o BatchMode=yes \
    -o StrictHostKeyChecking=no \
    -o ServerAliveInterval=30 \
    -o ServerAliveCountMax=3 \
    -o ExitOnForwardFailure=yes \
    -o TCPKeepAlive=yes \
    -R 80:127.0.0.1:8080 \
    nokey@localhost.run 2>&1 | tee -a "$LOG" | while IFS= read -r line; do
  url=$(printf '%s' "$line" | grep -aoE 'https://[a-z0-9]+\.app\.lhr\.life' | head -1 || true)
  if [ -n "${url:-}" ]; then
    printf '%s\n' "$url" > "$URL_FILE"
    logger -t news-tunnel "public url: $url"
  fi
done &
TUNNEL_PID=$!

fails=0
while kill -0 "$TUNNEL_PID" 2>/dev/null; do
  sleep 30
  url=$(cat "$URL_FILE" 2>/dev/null || true)
  [ -z "$url" ] && continue
  code=$(curl -s -o /dev/null -m 15 -w '%{http_code}' "$url/health" || echo 000)
  if [ "$code" = "200" ]; then
    fails=0
  else
    fails=$((fails + 1))
    logger -t news-tunnel "health check failed ($code) attempt $fails"
    if [ "$fails" -ge 2 ]; then
      logger -t news-tunnel "tunnel unhealthy, restarting for a fresh hostname"
      kill "$TUNNEL_PID" 2>/dev/null
      break
    fi
  fi
done

wait "$TUNNEL_PID" 2>/dev/null
exit 1
