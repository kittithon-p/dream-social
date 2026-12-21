# DEPLOYMENT — การติดตั้ง Dream Social บน VPS

> ⚠️ ห้าม Deploy Production โดยไม่ได้รับอนุญาตจากเจ้าของ (กฎข้อ 17) เอกสารนี้คือขั้นตอนที่เตรียมไว้ — ยังไม่ได้ deploy จริง

## สถาปัตยกรรมการติดตั้ง

```mermaid
flowchart LR
  U[ผู้ใช้ / ChatGPT] -->|HTTPS| CF[Cloudflare DNS + Proxy<br/>SSL Full strict]
  CF --> CADDY[Caddy :443<br/>TLS + routing]
  CADDY -->|/api/*| API[api :8080]
  CADDY -->|อื่น ๆ| WEB[web Next.js :3000]
  API --> PG[(PostgreSQL 18)]
  API --> RD[(Redis 8 AOF)]
  SCH[scheduler] --> PG
  SCH --> RD
  WK[worker] --> RD
  WK --> PG
  WK --> SMTP[SMTP / Amazon SES]
  WK -. Phase 3 .-> SOC[Social APIs]
  WK -. Phase 2 .-> S3[(S3 dream-social-media)]
```

ทุก service อยู่ใน `docker-compose.yml` ไฟล์เดียว: `postgres`, `redis`, `migrate` (รันครั้งเดียวก่อน api), `api`, `worker`, `scheduler`, `web`, `caddy` — image Go ตัวเดียว (distroless, non-root, ~80 MB) มี 4 binary

## ข้อกำหนด VPS

| รายการ | ขั้นต่ำ | แนะนำ |
|---|---|---|
| CPU / RAM | 2 vCPU / 4 GB | 4 vCPU / 8 GB (FFmpeg ใน Phase 2) |
| Disk | 40 GB SSD | 80 GB SSD (media เก็บที่ S3) |
| OS | Ubuntu 24.04 LTS / Debian 12 | + unattended-upgrades |
| Software | Docker Engine + Compose plugin | |
| Firewall | เปิด 22 (จำกัด IP), 80, 443 เท่านั้น | Cloudflare-only สำหรับ 80/443 |

## ขั้นตอนติดตั้งครั้งแรก

1. DNS: สร้าง `A social.sunnybooks.com → <VPS IP>` ใน Cloudflare (Proxied) และตั้ง SSL/TLS = **Full (strict)**
2. บน VPS:
   ```bash
   git clone <repo> /opt/dream-social && cd /opt/dream-social
   cp .env.example .env && chmod 600 .env
   ```
3. แก้ `.env` อย่างน้อย:
   - `APP_ENV=production`, `APP_URL=https://social.sunnybooks.com`, `COOKIE_SECURE=true`
   - `POSTGRES_PASSWORD`, `REDIS_PASSWORD` (สุ่ม 32+ ตัวอักษร) และ `DATABASE_URL=postgres://dream_social:<pw>@postgres:5432/dream_social?sslmode=disable`, `REDIS_URL=redis://:<pw>@redis:6379/0`
   - `ENCRYPTION_KEYS=v1:$(openssl rand -base64 32)` — **สำรองค่านี้ไว้นอกเซิร์ฟเวอร์** (ถ้าหาย ข้อมูลที่เข้ารหัสอ่านไม่ได้)
   - `TRUSTED_PROXIES=172.16.0.0/12` (เครือข่าย Docker ที่ Caddy อยู่) เพื่อให้ IP ผู้ใช้ถูกต้อง
   - SMTP (เช่น Amazon SES `email-smtp.ap-southeast-1.amazonaws.com:587`, `SMTP_TLS=starttls`) — ต้องได้รับอนุญาตก่อนเปิดใช้บริการเสียเงิน
   - `METRICS_TOKEN` (สุ่ม)
4. Build และเริ่ม:
   ```bash
   docker compose build
   docker compose up -d
   docker compose ps          # ทุก service ต้อง healthy, migrate = exited (0)
   ```
5. สร้างเจ้าของระบบ (ครั้งเดียว):
   ```bash
   docker compose run --rm -e BOOTSTRAP_EMAIL=owner@sunnybooks.com -e BOOTSTRAP_PASSWORD='<passphrase>' api bootstrap
   ```
6. เข้า `https://social.sunnybooks.com` → เปิด 2FA ทันทีที่ Settings → Security

## อัปเดตเวอร์ชัน

```bash
git pull && docker compose build && docker compose up -d   # migrate รันก่อน api อัตโนมัติ
```
Migration ต้อง backward compatible กับโค้ดเวอร์ชันก่อนหน้าอย่างน้อย 1 รุ่น (expand → migrate → contract) เพื่อให้ rollback ได้

## Rollback

1. `git checkout <tag ก่อนหน้า> && docker compose build && docker compose up -d`
2. ถ้า migration ใหม่ไม่ compatible: `docker compose run --rm api migrate down` (ทีละ 1 version) **หลัง** backup

## Backup & Restore

| ข้อมูล | วิธี | ความถี่ | เก็บ |
|---|---|---|---|
| PostgreSQL | `docker compose exec -T postgres pg_dump -U dream_social -Fc dream_social > backup.dump` แล้วอัปโหลดขึ้น S3 (bucket แยก, SSE, lifecycle) | ทุกวัน + ก่อน deploy | 30 วัน |
| `.env` + `ENCRYPTION_KEYS` | password manager / secret store แยกจาก backup DB | ทุกครั้งที่เปลี่ยน | ตลอด |
| Redis | ไม่ต้อง backup (เป็นแค่ transport; outbox ใน PostgreSQL กู้คืนงานได้) | — | — |
| Media | อยู่บน S3 อยู่แล้ว (เปิด versioning) | — | ตาม lifecycle |

Restore: `docker compose exec -T postgres pg_restore -U dream_social -d dream_social --clean < backup.dump` — ทดสอบ restore ลงเครื่องอื่นอย่างน้อยเดือนละครั้ง (Phase 7 จะทำสคริปต์อัตโนมัติ)

## Monitoring

- `/readyz` ของ api (ผ่าน Caddy ถูกปิดไว้ — ตรวจจากภายใน `docker compose exec api /app/api healthcheck http://127.0.0.1:8080/readyz`)
- `/metrics` ของ api/worker/scheduler (port 8080/8081/8082 ภายใน network) สำหรับ Prometheus + Grafana (⏳ Phase 7: `infrastructure/monitoring`)
- Log เป็น JSON ทาง stdout → `docker compose logs -f api worker scheduler`; ทุก request มี `request_id`
- สัญญาณที่ต้อง alert: `/readyz` 503, outbox `pending` ค้างนาน, จำนวน `dead`, 5xx rate, การ login ล้มเหลวพุ่ง

## Security checklist ก่อนเปิดใช้งาน

- [ ] `APP_ENV=production` (ระบบจะไม่ start ถ้า COOKIE_SECURE=false หรือ APP_URL ไม่ใช่ https)
- [ ] `.env` permission 600, ไม่อยู่ใน git
- [ ] Firewall เปิดเฉพาะ 80/443 (+22 จำกัด IP), Postgres/Redis ไม่ publish port
- [ ] เปิด 2FA ให้ Owner/Admin ทุกคน
- [ ] ตั้ง backup อัตโนมัติ + ทดสอบ restore
- [ ] `ALLOW_SIGNUP=false` (invite-only)

## Local development

ดู [README.md](../README.md): `make dev-up` ใช้ `docker-compose.dev.yml` เปิด Postgres/Redis บน 127.0.0.1 และ Mailpit (`http://localhost:8025`) สำหรับดูอีเมล
