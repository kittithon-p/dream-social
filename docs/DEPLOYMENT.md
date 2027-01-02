# Running Dream Social on a server

[ภาษาไทย](DEPLOYMENT.th.md) · [Keys, backups and reporting](OPERATOR_SECURITY.md)

**Installing for the first time? Start with [INSTALL.md](INSTALL.md)**, which goes step by step. This page has the technical details for setting things up by hand and for running the server.

One server, Docker Compose, automatic HTTPS. It runs on one real server so far, behind Traefik, and publishing to real platforms is switched off unless you turn it on.

## What runs

```mermaid
flowchart LR
  U[People and AI clients] -->|HTTPS| CADDY[caddy]
  CADDY -->|/api, /oauth, /webhooks| API[api]
  CADDY -->|/mcp| MCP[mcp]
  CADDY -->|everything else| WEB[web]
  API --> PG[(postgres)]
  API --> RD[(redis)]
  SCH[scheduler] --> PG
  WK[worker] --> PG
  WK --> RD
  WK --> SMTP[your mail server]
  U -->|uploads and pictures| S3[(your S3 storage)]
```

All of it is in `docker-compose.yml`. `migrate` runs once before `api` and exits.

## You need

| | Minimum | Better |
|---|---|---|
| CPU and memory | 2 vCPU, 4 GB | 4 vCPU, 8 GB |
| Disk | 40 GB SSD | 80 GB (media is not kept on the server) |
| System | Ubuntu 24.04 or Debian 12 with Docker Engine and the Compose plugin | plus unattended upgrades |
| Network | ports 80 and 443 open; 22 limited to your addresses | |
| Elsewhere | a domain, S3-compatible storage, an SMTP server | a second S3 bucket for backups |

## First installation

1. **DNS:** point an `A` record, for example `social.example.com`, at the server. Caddy then gets a certificate by itself. Cloudflare is not needed; if you use its proxy, set SSL/TLS to *Full (strict)*.
2. **Get the code:**
   ```bash
   git clone https://github.com/kittithon-p/dream-social.git /opt/dream-social && cd /opt/dream-social
   cp .env.example .env && chmod 600 .env
   ```
3. **Edit `.env`.** Values left as the examples stop the start-up.

   | Setting | Value |
   |---|---|
   | `DS_DOMAIN`, `APP_URL`, `ACME_EMAIL` | `social.example.com`, `https://social.example.com`, your address |
   | `POSTGRES_PASSWORD`, `REDIS_PASSWORD` | two different outputs of `openssl rand -hex 24` (hex, because they also go into addresses) |
   | `DATABASE_URL` | `postgres://dream_social:<postgres password>@postgres:5432/dream_social?sslmode=disable` (host `postgres`, not `localhost`) |
   | `REDIS_URL` | `redis://:<redis password>@redis:6379/0` (host `redis`) |
   | `ENCRYPTION_KEYS` | `v1:` followed by the output of `openssl rand -base64 32`. **Store a copy away from the server and away from the backups** |
   | `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_TLS`, `MAIL_FROM` | your mail server, usually port 587 with `starttls`. Invitations and password resets are only sent by e-mail |
   | `S3_*` | see [File storage](#file-storage) |
   | `METRICS_TOKEN` | `openssl rand -hex 24` |

   `docker-compose.yml` sets these itself, whatever `.env` says: `APP_ENV=production`, `COOKIE_SECURE=true`, `ALLOW_MOCK_PROVIDER=false`, `MEDIA_DRIVER=s3`.
4. **Build and start** (the first build takes 10 to 40 minutes, longer with little memory):
   ```bash
   docker compose build
   docker compose up -d
   docker compose ps -a       # everything healthy, migrate "Exited (0)"
   ```
5. **Create the owner**, once. The password needs at least 12 characters; it stays in your shell history unless you start the line with a space or change it after signing in.
   ```bash
   docker compose run --rm -e BOOTSTRAP_EMAIL=you@example.com -e BOOTSTRAP_PASSWORD='a long passphrase' api bootstrap
   ```
6. **Sign in** at `https://social.example.com`, turn on two-factor sign-in (Settings, Security) and open **Settings, Server setup**: it lists what is still missing.
7. **Schedule backups** now, see [Backup & Restore](#backup--restore).

## Install with the script

`scripts/ops/install.sh` does the steps of "First installation" for you, on the server itself:

```bash
git clone https://github.com/kittithon-p/dream-social.git /opt/dream-social && cd /opt/dream-social
sudo scripts/ops/install.sh --check     # looks only: size, disk, Docker, clock, firewall, ports 80 and 443
sudo scripts/ops/install.sh             # asks, checks, installs
```

- Before you run it: the DNS record, and a bucket set up with the three files of `scripts/ops/s3-json.sh <bucket> https://your-domain`.
- It asks for the domain, your e-mail address, the mail server and the storage. Passwords and keys of the installation are generated and never shown.
- Before anything starts it checks the DNS record, writes and deletes a test file in the bucket, and sends a test message.
- It creates the owner account and schedules a daily backup. Real publishing stays off.
- Running it again is safe: it keeps `.env` and asks only what is still missing.
- **If another web server already uses ports 80 and 443** (nginx, Caddy, Traefik), Dream Social listens on a local port (or joins that server's Docker network). A Traefik with the Docker provider (host network or its own) is told by container labels in `var/compose.proxy.yml`, so nothing is added by hand; for other servers the script writes the site to add into `var/install/`. The other server's configuration is not touched. On a Docker network shared with that server, its other containers can reach this installation's Caddy, which also answers there to the name `caddy`, and can name any visitor address; share the network only with containers you trust. If that server is itself behind Cloudflare, have it pass the visitor's real address on (nginx `real_ip`).
- It changes nothing else: no packages, firewall rules or other services.

## Try it on one computer

The same production containers, with stand-ins for the storage and the mail server. Not for a real server.

```bash
cp .env.example .env
```

Set in `.env`, besides the passwords, database and Redis addresses and `ENCRYPTION_KEYS` of step 3:

```bash
COMPOSE_FILE=docker-compose.yml:infrastructure/deployment/compose.local.yml
DS_DOMAIN=localhost
APP_URL=https://localhost
ACME_EMAIL=you@example.com
SMTP_HOST=mailpit
SMTP_PORT=1025
SMTP_TLS=none
S3_ENDPOINT=http://s3.localhost:9000
S3_ACCESS_KEY_ID=localtrial
S3_SECRET_ACCESS_KEY=any-long-random-string
S3_FORCE_PATH_STYLE=true
CSP_MEDIA_ORIGINS=http://s3.localhost:9000
```

Then steps 4 and 5. Your browser warns about the certificate (Caddy makes its own for `localhost`); mail arrives at <http://localhost:8025>.

The local storage creates its bucket at the first upload; until then the scheduler logs `NoSuchBucket`, which is harmless here.

**Ports taken?** Set `DS_HTTP_PORT` and `DS_HTTPS_PORT` (then `APP_URL=https://localhost:<https port>`), `LOCAL_S3_PORT` (also in `S3_ENDPOINT` and `CSP_MEDIA_ORIGINS`) and `LOCAL_MAIL_UI_PORT`. **A second stack on the same computer** also needs `COMPOSE_PROJECT_NAME`, `DS_IMAGE`, `DS_WEB_IMAGE` and `DS_EDGE_SUBNET` of its own, or it replaces the first one's containers. `docker compose down -v` removes the trial with its data.

## Update

```bash
cd /opt/dream-social
scripts/ops/backup.sh                  # always first
git pull
docker compose build
docker compose up -d                   # migrations run before the api starts
docker compose restart caddy           # it reads a changed Caddyfile only when it starts
docker compose ps -a
```

If you replace the services one at a time, update every `api` before `web`: a new page can need an answer that an old server does not have.

Compare `.env.example` with your `.env` for new settings (`git diff HEAD@{1} -- .env.example`). If Compose cannot recreate a network, run `docker compose down` and `docker compose up -d`. **Never add `-v`**: it deletes the database, the queue and the certificates.

## A new PostgreSQL major version

A new major version (18 to 19, say) cannot read the data files of the old one. Changing only the image does no harm, but PostgreSQL then refuses to start and restarts over and over. The data has to be moved with a dump. Do this only when a release of Dream Social asks for the new version, or you have checked that it supports it; plan some minutes of downtime.

```bash
docker compose stop api worker scheduler transcoder mcp     # nothing writes any more
scripts/ops/backup.sh                                       # the dump holds everything; also copy it off the server
docker compose down                                         # never add -v: that deletes the data

# keep the old data until the new version has proved itself
docker volume create dream-social_pgdata_old
docker run --rm -v dream-social_pgdata:/from:ro -v dream-social_pgdata_old:/to alpine cp -a /from/. /to/
docker volume rm dream-social_pgdata

# now change the image in docker-compose.yml (or git pull the release that does), then:
docker compose up -d --wait postgres
docker compose exec -T postgres pg_restore -U dream_social -d dream_social --no-owner --exit-on-error < var/backups/<file>.dump
docker compose up -d
```

Check that you can sign in and that the queue looks right, then remove the old data after a few days: `docker volume rm dream-social_pgdata_old`.

Use `pg_restore` here and not `restore.sh`: the dump was taken with everything stopped, so nothing has happened since, and there is no reason to pause publishing or sign everyone out.

**Going back** (before new data matters): `docker compose down`, put the old image back, then `docker volume rm dream-social_pgdata`, `docker volume create dream-social_pgdata` and copy `_old` back into it the same way. Anything written under the new version is lost.

The volume names start with the project name (`dream-social` unless you changed it): see `docker volume ls`.

## Rollback

1. `git checkout <previous commit> && docker compose build && docker compose up -d`
2. Only if the newer database does not work with the older code: restore the backup made before the update (below). `docker compose run --rm api migrate down` undoes one migration at a time and can lose what the newer version stored.
3. After going back past migration 00051, look at every brand that chose to hold what an API key sends until a person approves it. Saving a brand on the older version drops that choice, and running the Down of 00051 also forgets which series, automations and posts of those rules a key made, so they can go out without an approval after the next update. Check the setting of each brand, and the series and automations that keys set up.

## File storage

The containers are read-only, so pictures and videos need S3-compatible storage (AWS S3, Cloudflare R2 and others): `S3_BUCKET`, `S3_REGION`, `S3_ENDPOINT`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_FORCE_PATH_STYLE`.

- **Create the bucket first**; the app does not (the scheduler logs `NoSuchBucket` otherwise). It is private. Rights needed: `s3:GetObject`, `s3:PutObject` (server-side copy included), `s3:DeleteObject`, `s3:ListBucket` on `incoming/`.
- **CORS**, or uploads from the browser fail: allowed origin `APP_URL`, methods `GET`, `HEAD`, `PUT`, headers `Content-Type` and `Range`.
- A lifecycle rule that deletes objects under `incoming/` after a day.
- Files of deleted media are removed after `MEDIA_DELETED_RETENTION` (7 days).
- **Set `CSP_MEDIA_ORIGINS`** to the address the browser loads media from, for example `https://<account>.r2.cloudflarestorage.com` (several: separate with spaces). Without it the web app lets pictures and videos load from any https site; in production the Server setup page says so. Storage reached over `http://` must be listed.

## Backup & Restore

| What | How | Keep it |
|---|---|---|
| Database | `scripts/ops/backup.sh`, daily and before every update | off the server, 30 days |
| `.env` with `ENCRYPTION_KEYS` | password manager, after every change | **apart from the database backups**: a backup without the key cannot give back encrypted secrets, and whoever gets both gets everything |
| Media | versioning on the S3 bucket | |
| Redis | not needed | |

**Nothing is backed up until you schedule it.** `backup.sh` writes `var/backups/` (newest 14 kept) and, with `BACKUP_S3_URI` set and the `aws` CLI installed, copies the file to another bucket. A copy that stays on the server is lost with the server. The upload asks for server-side encryption (`--sse AES256`), which the backup storage must accept; if the upload fails the script says so and exits with an error, and the local file is kept. Without S3, copy `var/backups/` elsewhere with `rsync` or `rclone`.

Pick one schedule:

- **systemd** (recommended: failures show in `systemctl --failed`):
  ```bash
  mkdir -p /etc/dream-social && echo 'BACKUP_S3_URI=s3://my-backups/dream-social' > /etc/dream-social/backup.env && chmod 600 /etc/dream-social/backup.env
  cp infrastructure/deployment/backup/dream-social-backup.{service,timer} /etc/systemd/system/
  systemctl daemon-reload && systemctl enable --now dream-social-backup.timer
  systemctl start dream-social-backup.service      # try it once now
  ```
- **cron:** edit and copy `infrastructure/deployment/backup/dream-social.cron` to `/etc/cron.d/dream-social`.

**Notice when it stops.** A schedule that stops is silent. Use at least one of these:

- **Settings, Server setup** in the app warns when no backup was recorded for 48 hours.
- `scripts/ops/check-backup.sh` exits with an error when the last backup is older than 26 hours (`REQUIRE_OFFSITE=1`: or stayed on the server). Both schedules above run it.
- Both stop with the machine. For that case use an outside "dead man's switch" (healthchecks.io, Uptime Kuma push and similar): `scripts/ops/check-backup.sh && curl -fsS <your ping address>`; the service alerts you when the ping does not come.

### Restore

Only with the script, never with `pg_restore` by hand: the script stops all publishing and ends the sessions the backup brings back.

```bash
docker compose stop api worker scheduler mcp                   # and transcoder, if used
RESTORE_CONFIRM=dream_social scripts/ops/restore.sh var/backups/<file>.dump dream_social
docker compose up -d
```

A file from S3 comes back with `aws s3 cp s3://.../<file>.dump var/backups/` (and its `.sha256`). On a new server first start the stack with the **same `ENCRYPTION_KEYS`**.

Afterwards:

1. Every workspace's publishing is paused; sessions, connected apps, open invitations and reset links are ended.
2. Check API keys and team members: what you revoked after the backup is back.
3. Compare the queue with what is already online and cancel what was published since the backup.
4. Press Resume on the Queue page of each workspace.

Rehearse monthly with `scripts/ops/restore-drill.sh`; it restores into a scratch database and does not touch the live one.

## Administration

- **Locked out of two-factor sign-in:** check who is asking, then `docker compose run --rm api users reset-2fa <email>`.
- **New encryption key:** [OPERATOR_SECURITY.md](OPERATOR_SECURITY.md#changing-the-encryption-key).
- **Logs:** `docker compose logs -f api worker scheduler`; every request has a `request_id`.
- **Monitoring:** `/metrics` of api, worker and scheduler on ports 8080 to 8082 inside the network, see `docker-compose.monitoring.yml` and [OBSERVABILITY.md](OBSERVABILITY.md). Caddy does not publish `/metrics` or `/readyz`; ask with `docker compose exec api /app/api healthcheck http://127.0.0.1:8080/readyz`.
- **Video conversion:** `VIDEO_TRANSCODING=true` in `.env` and `docker compose --profile video up -d`.
- **Memory:** `POSTGRES_MEMORY`, `REDIS_MEMORY`, `APP_MEMORY` (with `APP_GOMEMLIMIT`), `WORKER_MEMORY` (with `WORKER_GOMEMLIMIT`), `WEB_MEMORY`, `CADDY_MEMORY`.
- **Network clash:** the edge network is `172.30.89.0/24`; change `DS_EDGE_SUBNET`.

## Before you open it to others

- [ ] `APP_URL` is https; `.env` has mode 600 and is not in git
- [ ] only ports 80 and 443 (and limited 22) are reachable
- [ ] two-factor sign-in for every owner and administrator
- [ ] backups scheduled, the off-site copy checked, one restore rehearsed
- [ ] `ENCRYPTION_KEYS` stored apart from the backups
- [ ] `ALLOW_SIGNUP=false` unless you mean to host for strangers
