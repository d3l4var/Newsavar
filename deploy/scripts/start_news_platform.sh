#!/usr/bin/env bash
# Start the news platform: load .env, guarantee the Telegram proxy, exec the binary.
set -euo pipefail
cd /srv/news-platform
set -a
. ./.env
set +a

export MEDIA_DIR="./var/media"
# Telegram is only reachable through a working SOCKS endpoint. A container-local
# Tor without bridges cannot reach it, so the host Tor is the default and .env
# may override it.
: "${TELEGRAM_PROXY_URL:=socks5://10.39.99.1:9150}"
export TELEGRAM_PROXY_URL
# The fallback single-source RSS feed must not shadow the database registry.
unset RSS_FEED_URL
unset RSS_SOURCE_SLUG

exec ./bin/news-platform
