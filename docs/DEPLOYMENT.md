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

1. DNS: สร้าง `A social.example.com → <VPS IP>` ใน Cloudflare (Proxied) และตั้ง SSL/TLS = **Full (strict)**
2. บน VPS:
   ```bash
   git clone <repo> /opt/dream-social && cd /opt/dream-social
   cp .env.example .env && chmod 600 .env
   ```
3. แก้ `.env` อย่างน้อย (ค่าตัวอย่างอย่าง `change-me` จะทำให้ระบบไม่ start):
   - `APP_URL=https://social.example.com`, `DS_DOMAIN=social.example.com`, `ACME_EMAIL=you@example.com`
   - `POSTGRES_PASSWORD`, `REDIS_PASSWORD` (สุ่ม 32+ ตัวอักษร) และ `DATABASE_URL=postgres://dream_social:<pw>@postgres:5432/dream_social?sslmode=disable`, `REDIS_URL=redis://:<pw>@redis:6379/0`
   - `ENCRYPTION_KEYS=v1:$(openssl rand -base64 32)` — **สำรองค่านี้ไว้นอกเซิร์ฟเวอร์** (ถ้าหาย ข้อมูลที่เข้ารหัสอ่านไม่ได้)
   - **ที่เก็บไฟล์แบบ S3 (จำเป็น)** — ดูหัวข้อ "ที่เก็บไฟล์" ด้านล่าง
   - **SMTP (จำเป็น)** เช่น `SMTP_TLS=starttls` พอร์ต 587 — คำเชิญ การรีเซ็ตรหัสผ่าน และการสมัครสมาชิกส่งทางอีเมลเท่านั้น (บริการเสียเงินต้องได้รับอนุญาตก่อนเปิดใช้)
   - `METRICS_TOKEN` (สุ่ม)

   `docker-compose.yml` กำหนดค่าเหล่านี้เองและ `.env` เปลี่ยนไม่ได้: `APP_ENV=production`, `COOKIE_SECURE=true`, `ALLOW_MOCK_PROVIDER=false`, `MEDIA_DRIVER=s3`
   ส่วน `TRUSTED_PROXIES` ปล่อยว่างได้ (ใช้ subnet ของเครือข่าย edge คือ `DS_EDGE_SUBNET` ค่าเริ่มต้น `172.30.89.0/24`; เปลี่ยนถ้าชนกับเครือข่ายของเครื่อง)
   ปรับหน่วยความจำได้ด้วย `POSTGRES_MEMORY`, `REDIS_MEMORY`, `APP_MEMORY` (คู่กับ `APP_GOMEMLIMIT`), `WORKER_MEMORY` (คู่กับ `WORKER_GOMEMLIMIT`), `WEB_MEMORY`, `CADDY_MEMORY`
4. Build และเริ่ม:
   ```bash
   docker compose build
   docker compose up -d
   docker compose ps          # ทุก service ต้อง healthy, migrate = exited (0)
   ```
5. สร้างเจ้าของระบบ (ครั้งเดียว):
   ```bash
   docker compose run --rm -e BOOTSTRAP_EMAIL=owner@example.com -e BOOTSTRAP_PASSWORD='<passphrase>' api bootstrap
   ```
6. เข้า `https://social.example.com` → เปิด 2FA ทันทีที่ Settings → Security

## อัปเดตเวอร์ชัน

```bash
scripts/ops/backup.sh                                       # สำรองก่อนทุกครั้ง
git pull && docker compose build && docker compose up -d    # migrate รันก่อน api อัตโนมัติ
```

ถ้าเวอร์ชันใหม่เปลี่ยนเครือข่าย (เช่น การอัปเดตครั้งแรกหลังเพิ่ม subnet ของ edge) Compose จะสร้างเครือข่ายเดิมใหม่ไม่ได้ ให้รัน `docker compose down` แล้ว `docker compose up -d`
**ห้ามใส่ `-v`**: `down -v` ลบ volume ของฐานข้อมูล คิว และใบรับรอง HTTPS

Migration ต้อง backward compatible กับโค้ดเวอร์ชันก่อนหน้าอย่างน้อย 1 รุ่น (expand → migrate → contract) เพื่อให้ rollback ได้

## ที่เก็บไฟล์ (S3-compatible)

Container เป็น read-only จึงต้องใช้ S3 หรือบริการที่เข้ากันได้ (AWS S3, Cloudflare R2 ฯลฯ): `S3_BUCKET`, `S3_REGION`, `S3_ENDPOINT`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_FORCE_PATH_STYLE`

- Bucket เป็น private; สิทธิ์ที่ต้องมี: `s3:GetObject`, `s3:PutObject` (รวม server-side copy), `s3:DeleteObject` และ `s3:ListBucket` (prefix `incoming/`)
- CORS ของ bucket: origin = `APP_URL`, method `GET`, `HEAD`, `PUT`, header `Content-Type` และ `Range`
- Lifecycle: ลบ object ใต้ `incoming/` ที่เก่ากว่า 1 วัน (ไฟล์อัปโหลดที่ค้างหรือถูกปฏิเสธ; scheduler ลบให้ด้วย)
- ไฟล์อัปโหลดเข้า `incoming/` แล้วถูกคัดลอกเป็น key ใหม่ก่อนตรวจ — server-side copy รองรับไฟล์ไม่เกิน 5 GB
- ไฟล์ของสื่อที่ถูกลบจะถูกลบจริงหลัง `MEDIA_DELETED_RETENTION` (ค่าเริ่มต้น `168h`, ต่ำสุด `1h`); ไฟล์ที่โพสต์ซึ่งยังรอเผยแพร่ใช้อยู่จะยังไม่ถูกลบ
- ถ้า storage เป็น `http://` (ทดสอบ) ต้องเพิ่ม origin ใน `CSP_MEDIA_ORIGINS`

## งานของผู้ดูแลระบบ

**เปลี่ยนกุญแจเข้ารหัส** (ลำดับสำคัญ):

1. เพิ่มกุญแจใหม่ `ENCRYPTION_KEYS=v1:...,v2:$(openssl rand -base64 32)` และตั้ง `ENCRYPTION_ACTIVE_KEY=v2`
2. `docker compose up -d` ให้ทุก service ใช้กุญแจใหม่
3. `docker compose run --rm api keys rotate` — เข้ารหัสความลับที่เก็บไว้ใหม่ รันซ้ำได้; ต้องรายงาน `left 0` ทุกแถว
4. เอา `v1` ออกเมื่อไม่มี backup ที่ยังต้องใช้แล้ว (backup เก่าอ่านได้ด้วยกุญแจเก่าเท่านั้น)

**ผู้ใช้หลุดจาก 2FA** (ทำโทรศัพท์และ recovery code หาย): ยืนยันตัวตนของผู้ขอก่อน แล้วรัน
`docker compose run --rm api users reset-2fa <email>` — ปิด 2FA, ออกจากระบบทุกอุปกรณ์, ส่งอีเมลแจ้งเจ้าของบัญชี และบันทึก audit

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

### Restore

ใช้สคริปต์เท่านั้น ห้ามรัน `pg_restore` เอง: สคริปต์หยุดการเผยแพร่ทั้งหมดและยกเลิก session ที่ฟื้นกลับมาจาก backup

```bash
docker compose stop api worker scheduler mcp                      # และ transcoder ถ้าใช้
RESTORE_CONFIRM=dream_social scripts/ops/restore.sh var/backups/<ไฟล์>.dump dream_social
docker compose up -d
```

หลัง restore (สคริปต์พิมพ์ขั้นตอนนี้ด้วย):

1. ทุก workspace ถูกพักการเผยแพร่แบบฉุกเฉิน; session, แอปที่เชื่อมต่อ, คำเชิญที่ค้าง และลิงก์รีเซ็ตรหัสผ่านถูกยกเลิก
2. ตรวจ API key และสมาชิกทีม — สิ่งที่เพิกถอนหลังวันที่ backup จะกลับมา
3. เทียบคิวกับโพสต์ที่ออนไลน์แล้ว ยกเลิกรายการที่เผยแพร่ไปหลังวันที่ backup
4. กด Resume ที่หน้า Queue ของแต่ละ workspace

ซ้อมโดยไม่แตะฐานข้อมูลจริงด้วย `scripts/ops/restore-drill.sh` อย่างน้อยเดือนละครั้ง

## Monitoring

- `/readyz` ของ api (ผ่าน Caddy ถูกปิดไว้ — ตรวจจากภายใน `docker compose exec api /app/api healthcheck http://127.0.0.1:8080/readyz`)
- `/metrics` ของ api/worker/scheduler (port 8080/8081/8082 ภายใน network) สำหรับ Prometheus + Grafana (`infrastructure/monitoring` และ `docker-compose.monitoring.yml`)
- Log เป็น JSON ทาง stdout → `docker compose logs -f api worker scheduler`; ทุก request มี `request_id`
- สัญญาณที่ต้อง alert: `/readyz` 503, outbox `pending` ค้างนาน, จำนวน `dead`, 5xx rate, การ login ล้มเหลวพุ่ง

## Security checklist ก่อนเปิดใช้งาน

- [ ] `APP_URL` เป็น https และไม่มีค่าตัวอย่างเหลือใน `.env` (ระบบจะไม่ start)
- [ ] `.env` permission 600, ไม่อยู่ใน git
- [ ] Firewall เปิดเฉพาะ 80/443 (+22 จำกัด IP), Postgres/Redis ไม่ publish port
- [ ] เปิด 2FA ให้ Owner/Admin ทุกคน
- [ ] ตั้ง backup อัตโนมัติ + ทดสอบ restore
- [ ] `ALLOW_SIGNUP=false` (invite-only)

## Local development

ดู [README.md](../README.md): `make dev-up` ใช้ `docker-compose.dev.yml` เปิด Postgres/Redis บน 127.0.0.1 และ Mailpit (`http://localhost:8025`) สำหรับดูอีเมล และ S3 ในเครื่อง (SeaweedFS) ที่ `127.0.0.1:9000`: `docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d s3` แล้วทดสอบด้วย `TEST_S3_ENDPOINT=http://127.0.0.1:9000 go test ./internal/platform/storage ./internal/media -run LiveS3`
