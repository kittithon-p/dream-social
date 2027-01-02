# DEPLOYMENT — การติดตั้ง Dream Social บน VPS

[English](DEPLOYMENT.md) · [กุญแจ การสำรอง และการแจ้งช่องโหว่](OPERATOR_SECURITY.md)

> **ติดตั้งครั้งแรก? เริ่มที่ [INSTALL.th.md](INSTALL.th.md)** ซึ่งพาทำทีละขั้น เอกสารนี้เป็นรายละเอียดเชิงเทคนิคสำหรับคนที่อยากตั้งค่าเองหรือดูแลระบบต่อ ตอนนี้ใช้งานอยู่บนเซิร์ฟเวอร์จริงหนึ่งเครื่องหลัง Traefik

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
  WK --> SOC[Social APIs]
  WK --> S3[(ที่เก็บไฟล์ S3)]
```

ทุก service อยู่ใน `docker-compose.yml` ไฟล์เดียว: `postgres`, `redis`, `migrate` (รันครั้งเดียวก่อน api), `api`, `worker`, `scheduler`, `web`, `caddy` — image Go ตัวเดียว (distroless, non-root, ~80 MB) มี 4 binary

## ข้อกำหนด VPS

| รายการ | ขั้นต่ำ | แนะนำ |
|---|---|---|
| CPU / RAM | 2 vCPU / 4 GB | 4 vCPU / 8 GB |
| Disk | 40 GB SSD | 80 GB SSD (media เก็บที่ S3) |
| OS | Ubuntu 24.04 LTS / Debian 12 | + unattended-upgrades |
| Software | Docker Engine + Compose plugin | |
| Firewall | เปิด 22 (จำกัด IP), 80, 443 เท่านั้น | Cloudflare-only สำหรับ 80/443 |

## ขั้นตอนติดตั้งครั้งแรก

1. DNS: ชี้ระเบียน `A` เช่น `social.example.com` มาที่เซิร์ฟเวอร์ Caddy จะขอใบรับรองเอง ไม่จำเป็นต้องใช้ Cloudflare ถ้าใช้ proxy ของ Cloudflare ให้ตั้ง SSL/TLS = **Full (strict)**
2. บน VPS:
   ```bash
   git clone https://github.com/kittithon-p/dream-social.git /opt/dream-social && cd /opt/dream-social
   cp .env.example .env && chmod 600 .env
   ```
3. แก้ `.env` อย่างน้อย (ค่าตัวอย่างอย่าง `change-me` จะทำให้ระบบไม่ start):
   - `APP_URL=https://social.example.com`, `DS_DOMAIN=social.example.com`, `ACME_EMAIL=you@example.com`
   - `POSTGRES_PASSWORD`, `REDIS_PASSWORD` (สุ่มคนละค่าด้วย `openssl rand -hex 24` เพราะค่านี้อยู่ใน URL ด้วย) และ `DATABASE_URL=postgres://dream_social:<pw>@postgres:5432/dream_social?sslmode=disable`, `REDIS_URL=redis://:<pw>@redis:6379/0`
   - `ENCRYPTION_KEYS=v1:$(openssl rand -base64 32)` — **สำรองค่านี้ไว้นอกเซิร์ฟเวอร์** (ถ้าหาย ข้อมูลที่เข้ารหัสอ่านไม่ได้)
   - **ที่เก็บไฟล์แบบ S3 (จำเป็น)** — ดูหัวข้อ "ที่เก็บไฟล์" ด้านล่าง
   - **SMTP (จำเป็น)** เช่น `SMTP_TLS=starttls` พอร์ต 587 — คำเชิญ การรีเซ็ตรหัสผ่าน และการสมัครสมาชิกส่งทางอีเมลเท่านั้น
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

## ติดตั้งด้วยสคริปต์

`scripts/ops/install.sh` ทำขั้นตอนของ "ขั้นตอนติดตั้งครั้งแรก" ให้ โดยรันบนเซิร์ฟเวอร์:

```bash
git clone https://github.com/kittithon-p/dream-social.git /opt/dream-social && cd /opt/dream-social
sudo scripts/ops/install.sh --check     # ดูอย่างเดียว: ขนาดเครื่อง ดิสก์ Docker เวลา ไฟร์วอลล์ พอร์ต 80 และ 443
sudo scripts/ops/install.sh             # ถาม ตรวจ แล้วติดตั้ง
```

- ก่อนรัน: สร้าง DNS record และ bucket ที่ตั้งค่าด้วยไฟล์สามไฟล์จาก `scripts/ops/s3-json.sh <bucket> https://โดเมนของคุณ`
- สคริปต์ถามโดเมน อีเมลของคุณ เซิร์ฟเวอร์อีเมล และที่เก็บไฟล์ รหัสผ่านและกุญแจของระบบสร้างให้เองและไม่แสดงบนจอ
- ก่อนเริ่มระบบจะตรวจ DNS เขียนและลบไฟล์ทดสอบใน bucket และส่งอีเมลทดสอบ
- สร้างบัญชีเจ้าของและตั้งสำรองข้อมูลทุกวัน การเผยแพร่จริงยังปิดอยู่
- รันซ้ำได้: เก็บ `.env` เดิมและถามเฉพาะสิ่งที่ยังขาด
- **ถ้ามีเว็บเซิร์ฟเวอร์อื่นใช้พอร์ต 80 และ 443 อยู่แล้ว** (nginx, Caddy, Traefik) Dream Social จะฟังที่พอร์ตภายในเครื่อง (หรือเข้าร่วม Docker network ของเซิร์ฟเวอร์นั้น) ถ้าเป็น Traefik ที่เปิด Docker provider (ใช้ host network หรือ network ของตัวเอง) สคริปต์จะบอก Traefik ด้วย label ใน `var/compose.proxy.yml` ไม่ต้องเพิ่มอะไรเอง เว็บเซิร์ฟเวอร์อื่นจะมีค่าที่ต้องเพิ่มเขียนไว้ใน `var/install/` ไม่แก้การตั้งค่าของเซิร์ฟเวอร์เดิม บน Docker network ที่ใช้ร่วมกับเซิร์ฟเวอร์นั้น container อื่นเข้าถึง Caddy ของเราได้ (ซึ่งตอบในชื่อ `caddy` ด้วย) และระบุ IP ผู้ใช้เองได้ จึงควรใช้ร่วมเฉพาะกับ container ที่ไว้ใจ ถ้าเซิร์ฟเวอร์นั้นอยู่หลัง Cloudflare อีกชั้น ให้ตั้งให้ส่ง IP จริงของผู้ใช้ต่อมา (nginx `real_ip`)
- ไม่เปลี่ยนอย่างอื่น: ไม่ติดตั้งแพ็กเกจ ไม่แก้กฎไฟร์วอลล์หรือบริการอื่น

## ลองบนคอมพิวเตอร์เครื่องเดียว

ใช้ container ชุดเดียวกับที่ใช้จริง โดยมีตัวแทนของ storage และเซิร์ฟเวอร์อีเมล ห้ามใช้บนเซิร์ฟเวอร์จริง ตั้งค่าใน `.env` (นอกจากรหัสผ่าน ที่อยู่ฐานข้อมูล/Redis และ `ENCRYPTION_KEYS` ตามข้อ 3):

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

แล้วทำข้อ 4 และ 5 เบราว์เซอร์จะเตือนเรื่องใบรับรอง (Caddy ออกให้ `localhost` เอง) อีเมลดูได้ที่ <http://localhost:8025>

storage ในเครื่องจะสร้าง bucket เมื่ออัปโหลดครั้งแรก ก่อนหน้านั้น scheduler จะ log `NoSuchBucket` ซึ่งไม่เป็นปัญหาในชุดทดลอง

**พอร์ตถูกใช้อยู่:** ตั้ง `DS_HTTP_PORT`, `DS_HTTPS_PORT` (แล้วใช้ `APP_URL=https://localhost:<พอร์ต https>`), `LOCAL_S3_PORT` (แก้ใน `S3_ENDPOINT` และ `CSP_MEDIA_ORIGINS` ด้วย) และ `LOCAL_MAIL_UI_PORT` **ชุดที่สองในเครื่องเดียวกัน**ต้องมี `COMPOSE_PROJECT_NAME`, `DS_IMAGE`, `DS_WEB_IMAGE` และ `DS_EDGE_SUBNET` ของตัวเอง ไม่เช่นนั้นจะแทนที่ container ของชุดแรก ลบชุดทดลองพร้อมข้อมูลด้วย `docker compose down -v`

## อัปเดตเวอร์ชัน

```bash
scripts/ops/backup.sh                                       # สำรองก่อนทุกครั้ง
git pull && docker compose build && docker compose up -d    # migrate รันก่อน api อัตโนมัติ
docker compose restart caddy                                # Caddy อ่าน Caddyfile ที่เปลี่ยนตอนเริ่มทำงานเท่านั้น
```

ถ้าอัปเดตทีละบริการ ให้อัปเดต `api` ทุกตัวก่อน `web` เพราะหน้าเว็บใหม่อาจต้องใช้คำตอบที่เซิร์ฟเวอร์เก่ายังไม่มี

ถ้าเวอร์ชันใหม่เปลี่ยนเครือข่าย (เช่น การอัปเดตครั้งแรกหลังเพิ่ม subnet ของ edge) Compose จะสร้างเครือข่ายเดิมใหม่ไม่ได้ ให้รัน `docker compose down` แล้ว `docker compose up -d`
**ห้ามใส่ `-v`**: `down -v` ลบ volume ของฐานข้อมูล คิว และใบรับรอง HTTPS

Migration ต้อง backward compatible กับโค้ดเวอร์ชันก่อนหน้าอย่างน้อย 1 รุ่น (expand → migrate → contract) เพื่อให้ rollback ได้

## เปลี่ยน PostgreSQL เป็นเวอร์ชันหลัก (major) ใหม่

เวอร์ชันหลักใหม่ (เช่น 18 เป็น 19) อ่านไฟล์ข้อมูลของเวอร์ชันเก่าไม่ได้ ถ้าเปลี่ยนแค่ image ข้อมูลไม่เสียหาย แต่ PostgreSQL จะไม่ยอมเริ่มและ restart วนไปเรื่อย ๆ ต้องย้ายข้อมูลด้วยการ dump ทำเมื่อ release ของ Dream Social ต้องการเวอร์ชันใหม่ หรือคุณตรวจแล้วว่ารองรับ และเผื่อเวลาหยุดบริการไว้หลายนาที

```bash
docker compose stop api worker scheduler transcoder mcp     # nothing writes any more
scripts/ops/backup.sh                                       # ไฟล์ dump มีข้อมูลครบ ให้คัดลอกเก็บนอกเซิร์ฟเวอร์ด้วย
docker compose down                                         # ห้ามใส่ -v เพราะจะลบข้อมูล

# เก็บข้อมูลเดิมไว้จนกว่าเวอร์ชันใหม่จะใช้งานได้ดี
docker volume create dream-social_pgdata_old
docker run --rm -v dream-social_pgdata:/from:ro -v dream-social_pgdata_old:/to alpine cp -a /from/. /to/
docker volume rm dream-social_pgdata

# แก้ image ใน docker-compose.yml (หรือ git pull release ที่เปลี่ยนแล้ว) จากนั้น:
docker compose up -d --wait postgres
docker compose exec -T postgres pg_restore -U dream_social -d dream_social --no-owner --exit-on-error < var/backups/<file>.dump
docker compose up -d
```

ตรวจว่าเข้าสู่ระบบได้และคิวถูกต้อง แล้วลบข้อมูลเก่าหลังใช้งานไปสองสามวัน: `docker volume rm dream-social_pgdata_old`

ขั้นตอนนี้ใช้ `pg_restore` ไม่ใช้ `restore.sh`: ไฟล์ dump ถูกสร้างตอนที่ทุกอย่างหยุดแล้ว จึงไม่มีอะไรเกิดขึ้นหลังจากนั้น ไม่ต้องพักการเผยแพร่หรือให้ทุกคนออกจากระบบ

**ย้อนกลับ** (ก่อนที่ข้อมูลใหม่จะสำคัญ): `docker compose down` เปลี่ยน image กลับ แล้ว `docker volume rm dream-social_pgdata`, `docker volume create dream-social_pgdata` และคัดลอก `_old` กลับเข้าไปด้วยวิธีเดียวกัน สิ่งที่บันทึกในเวอร์ชันใหม่จะหายไป

ชื่อ volume ขึ้นต้นด้วยชื่อโปรเจกต์ (`dream-social` ถ้าไม่ได้เปลี่ยน) ดูได้จาก `docker volume ls`

## ที่เก็บไฟล์ (S3-compatible)

Container เป็น read-only จึงต้องใช้ S3 หรือบริการที่เข้ากันได้ (AWS S3, Cloudflare R2 ฯลฯ): `S3_BUCKET`, `S3_REGION`, `S3_ENDPOINT`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_FORCE_PATH_STYLE`

- **ต้องสร้าง bucket ก่อน** ระบบไม่สร้างให้ (ไม่งั้น scheduler จะ log `NoSuchBucket`); bucket เป็น private; สิทธิ์ที่ต้องมี: `s3:GetObject`, `s3:PutObject` (รวม server-side copy), `s3:DeleteObject` และ `s3:ListBucket` (prefix `incoming/`)
- CORS ของ bucket: origin = `APP_URL`, method `GET`, `HEAD`, `PUT`, header `Content-Type` และ `Range`
- Lifecycle: ลบ object ใต้ `incoming/` ที่เก่ากว่า 1 วัน (ไฟล์อัปโหลดที่ค้างหรือถูกปฏิเสธ; scheduler ลบให้ด้วย)
- ไฟล์อัปโหลดเข้า `incoming/` แล้วถูกคัดลอกเป็น key ใหม่ก่อนตรวจ — server-side copy รองรับไฟล์ไม่เกิน 5 GB
- ไฟล์ของสื่อที่ถูกลบจะถูกลบจริงหลัง `MEDIA_DELETED_RETENTION` (ค่าเริ่มต้น `168h`, ต่ำสุด `1h`); ไฟล์ที่โพสต์ซึ่งยังรอเผยแพร่ใช้อยู่จะยังไม่ถูกลบ
- **ควรตั้ง `CSP_MEDIA_ORIGINS`** เป็นที่อยู่ที่เบราว์เซอร์โหลดสื่อ เช่น `https://<account>.r2.cloudflarestorage.com` (หลายค่าคั่นด้วยช่องว่าง) ถ้าไม่ตั้ง เว็บจะยอมให้โหลดรูปและวิดีโอจากเว็บ https ใดก็ได้ และบน production หน้า Server setup จะเตือน ส่วน storage แบบ `http://` ต้องใส่เสมอ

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
3. ถ้าย้อนไปก่อน migration 00051: การบันทึกแบรนด์บนรุ่นเก่าจะทำให้ค่า “รอมาให้อนุมัติ” (โพสต์ที่ส่งด้วย API Key) หายไป และการรัน Down ของ 00051 จะลืมว่าชุดโพสต์ซ้ำ กฎอัตโนมัติ และโพสต์ของกฎไหนที่ Key สร้าง สิ่งเหล่านั้นจึงอาจออกได้โดยไม่ต้องอนุมัติหลังอัปเดตอีกครั้ง ให้ตรวจการตั้งค่าของทุกแบรนด์ ชุดโพสต์ซ้ำ และกฎอัตโนมัติที่ Key สร้าง

## Backup & Restore

| ข้อมูล | วิธี | ความถี่ | เก็บ |
|---|---|---|---|
| PostgreSQL | `docker compose exec -T postgres pg_dump -U dream_social -Fc dream_social > backup.dump` แล้วอัปโหลดขึ้น S3 (bucket แยก, SSE, lifecycle) | ทุกวัน + ก่อน deploy | 30 วัน |
| `.env` + `ENCRYPTION_KEYS` | password manager / secret store แยกจาก backup DB | ทุกครั้งที่เปลี่ยน | ตลอด |
| Redis | ไม่ต้อง backup (เป็นแค่ transport; outbox ใน PostgreSQL กู้คืนงานได้) | — | — |
| Media | อยู่บน S3 อยู่แล้ว (เปิด versioning) | — | ตาม lifecycle |

### ตั้งเวลาสำรองและรู้ตัวเมื่อหยุดทำงาน

**ระบบไม่สำรองเองจนกว่าจะตั้งเวลา** `backup.sh` เขียนไฟล์ไว้ที่ `var/backups/` (เก็บ 14 ไฟล์ล่าสุด) และถ้าตั้ง `BACKUP_S3_URI` พร้อมติดตั้ง `aws` CLI จะคัดลอกไป bucket อื่น สำเนาที่อยู่บนเซิร์ฟเวอร์อย่างเดียวจะหายไปพร้อมเซิร์ฟเวอร์ การอัปโหลดขอ server-side encryption (`--sse AES256`) ซึ่ง storage ปลายทางต้องรองรับ ถ้าอัปโหลดไม่สำเร็จ สคริปต์จะแจ้ง จบด้วย error และยังเก็บไฟล์ในเครื่องไว้

- **systemd** (แนะนำ: ถ้าล้มเหลวจะเห็นใน `systemctl --failed`):
  ```bash
  mkdir -p /etc/dream-social && echo 'BACKUP_S3_URI=s3://my-backups/dream-social' > /etc/dream-social/backup.env && chmod 600 /etc/dream-social/backup.env
  cp infrastructure/deployment/backup/dream-social-backup.{service,timer} /etc/systemd/system/
  systemctl daemon-reload && systemctl enable --now dream-social-backup.timer
  systemctl start dream-social-backup.service      # ลองรันหนึ่งครั้ง
  ```
- **cron:** แก้ `infrastructure/deployment/backup/dream-social.cron` แล้วคัดลอกไปที่ `/etc/cron.d/dream-social`

**รู้ตัวเมื่อหยุด** (ใช้อย่างน้อยหนึ่งวิธี): หน้า Settings → Server setup เตือนเมื่อไม่มี backup ที่บันทึกไว้เกิน 48 ชั่วโมง; `scripts/ops/check-backup.sh` จบด้วย error เมื่อ backup ล่าสุดเก่ากว่า 26 ชั่วโมง (`REQUIRE_OFFSITE=1`: หรือยังอยู่แค่บนเซิร์ฟเวอร์); เผื่อกรณีเครื่องดับ ให้ใช้บริการภายนอกแบบ dead man's switch: `scripts/ops/check-backup.sh && curl -fsS <ที่อยู่ ping>`

**`ENCRYPTION_KEYS` ต้องเก็บแยกจาก backup ฐานข้อมูลเสมอ** ไม่มีกุญแจ = กู้ข้อมูลที่เข้ารหัสไม่ได้; ใครได้ทั้งสองอย่าง = อ่านได้ทั้งหมด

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
