# Deployment

This directory holds the files the running instance actually uses, so the
environment can be rebuilt from the repository instead of from shell history.

Layout:

```
deploy/
  systemd/news-platform.service   unit for the application
  systemd/news-tunnel.service     unit for the public tunnel (optional)
  systemd/dns-pin.service         pins the container DNS to the fast resolver
  scripts/start_news_platform.sh  wrapper: loads .env, pins the Telegram proxy
  scripts/run_lhr_tunnel.sh       localhost.run tunnel with health-check restart
  scripts/public_url.sh           prints the current public URL
```

## Fresh install (Incus container, Ubuntu 24.04)

```bash
# 1. prerequisites
apt-get update && apt-get install -y postgresql-16 git curl
sudo -u postgres createuser --createdb news
sudo -u postgres createdb -O news news_platform

# 2. code and configuration
git clone https://github.com/d3l4var/Newsavar /srv/news-platform
cd /srv/news-platform
cp .env.example .env      # then fill in DATABASE_URL, ADMIN_TOKEN, TELEGRAM_BOT_TOKEN, AI_*
chmod 600 .env

# 3. schema (the binary also applies embedded migrations at startup)
set -a; . ./.env; set +a
./scripts/migrate.sh

# 4. build
export PATH=/opt/go1.27/bin:$PATH    # any Go >= 1.24 toolchain
go build -o bin/news-platform ./cmd/server

# 5. services
install -m 0755 deploy/scripts/start_news_platform.sh /root/start_news_platform.sh
install -m 0644 deploy/systemd/news-platform.service /etc/systemd/system/
systemctl daemon-reload && systemctl enable --now news-platform
```

## Notes

- The wrapper is not decoration: it sources `.env` and guarantees
  `TELEGRAM_PROXY_URL` is set, because Telegram is unreachable directly from the
  deployment network. The systemd unit runs the wrapper, not the binary.
- `deploy/systemd/news-platform.service` runs as root from `/srv/news-platform`
  because the wrapper writes `var/media`. A hardened variant (dedicated `news`
  user, `ProtectSystem=strict`, `ReadWritePaths=/srv/news-platform/var`) is
  recommended once the media path is owned by that user.
- The service runs as an unprivileged `news` user under `ProtectSystem=strict`;
  only `var/` is writable. Create the user and hand it the tree first:
  `useradd --system --no-create-home --shell /usr/sbin/nologin news &&
   chown -R news:news /srv/news-platform && chmod 640 /srv/news-platform/.env`.
- `dns-pin.service` exists because the Incus link DNS includes a dead IPv6
  server; systemd-resolved spends its per-server timeout on it, which turned
  every lookup into seconds and stalled startup. The unit pins the bridge
  resolver first and the host resolver second.
- The tunnel is optional and only needed for a public URL; it restarts itself
  with a fresh hostname after three failed `/health` probes. Read the current
  URL with `deploy/scripts/public_url.sh`, never cache it.
- Migrations live in `internal/database/migrations` and are embedded in the
  binary; `scripts/migrate.sh` applies the same files for a pre-boot setup.
