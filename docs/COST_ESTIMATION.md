# COST_ESTIMATION — Dream Social

> **ตรวจสอบล่าสุด 2026-12-21** (Asia/Bangkok) · สกุลเงินหลัก THB (MASTER_PROMPT §2)
>
> **อัตราแลกเปลี่ยนที่ใช้:** **1 USD ≈ 35 THB** (ช่วงที่ใช้คำนวณ 33–36 THB) — เป็น **สมมติฐาน (UNVERIFIED)** ไม่ได้ดึงจากแหล่งทางการในวันนี้ (หน้าอัตราแลกเปลี่ยนของ ธปท. https://www.bot.or.th/en/statistics/exchange-rate.html แสดงตัวเลขด้วย JavaScript จึงอ่านค่าไม่ได้) **ต้องอัปเดตก่อนใช้ตัดสินใจเรื่องงบประมาณ**
>
> **กติกาของเอกสาร:** ราคาทุกตัวอ้างอิง URL ทางการที่ fetch ในวันนี้ หรือเขียนว่า **UNVERIFIED** · ปริมาณการใช้งาน (จำนวนโพสต์ ขนาดไฟล์ จำนวนอีเมล ฯลฯ) เป็น **สมมติฐาน** ที่ระบุไว้ชัดในหัวข้อ 2 ไม่ใช่ข้อเท็จจริง · ราคา social API อ้างอิงจาก [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md) และ `docs/research/*` ที่ตรวจกับเอกสารทางการวันที่ 2026-12-21 · ทุกราคาเป็นราคาก่อนภาษี (VAT/ภาษีบริการต่างประเทศ **UNVERIFIED** ต้องตรวจจากใบแจ้งหนี้จริง) ยกเว้นที่ระบุ
>
> **ขอบเขต:** ค่าใช้จ่าย **ส่วนเพิ่ม (incremental) ต่อเดือน** จากการเปิดใช้ Dream Social เจ้าของมี VPS, AWS S3 (bucket `dream-social-media`) และโดเมน example.com อยู่แล้ว (§2) · ไม่รวมค่าแรง ค่าโฆษณา และค่า Stripe/Billing (ยังไม่อยู่ใน MVP ตาม §15)

## สารบัญ

1. [ราคาอ้างอิงที่ตรวจแล้ว](#1-ราคาอ้างอิงที่ตรวจแล้ว)
2. [สถานการณ์และสมมติฐานการใช้งาน](#2-สถานการณ์และสมมติฐานการใช้งาน)
3. [รายละเอียดแต่ละรายการค่าใช้จ่าย](#3-รายละเอียดแต่ละรายการค่าใช้จ่าย)
4. [ตารางสรุปรายสถานการณ์](#4-ตารางสรุปรายสถานการณ์)
5. [ตัวขับต้นทุนหลัก](#5-ตัวขับต้นทุนหลัก)
6. [ฟีเจอร์ควบคุมต้นทุนที่ระบบต้องมี](#6-ฟีเจอร์ควบคุมต้นทุนที่ระบบต้องมี)
7. [บริการเสียเงินที่ต้องได้รับอนุมัติจากเจ้าของก่อนเปิดใช้ (กฎข้อ 16)](#7-บริการเสียเงินที่ต้องได้รับอนุมัติจากเจ้าของก่อนเปิดใช้-กฎข้อ-16)
8. [รายการ UNVERIFIED และสิ่งที่ต้องอัปเดต](#8-รายการ-unverified-และสิ่งที่ต้องอัปเดต)

## 1. ราคาอ้างอิงที่ตรวจแล้ว

### 1.1 Object storage

| รายการ | AWS S3 Standard — Singapore (`ap-southeast-1`) | AWS S3 Standard — Bangkok (`ap-southeast-7`) | Cloudflare R2 Standard |
| --- | --- | --- | --- |
| Storage | $0.025/GB-เดือน (50 TB แรก) · $0.024 (450 TB ถัดไป) · $0.023 (>500 TB) | $0.0225/GB-เดือน (50 TB แรก) · $0.0216 · $0.0207 | **$0.0185/GB-เดือน** สำหรับ subscription ใหม่ตั้งแต่ 2027-01-01 (subscription เดิมก่อนวันนั้นจ่าย $0.015 จนถึง 2027-03-15) |
| เขียน (PUT/COPY/POST/LIST) | $0.005 ต่อ 1,000 requests | $0.0045 ต่อ 1,000 requests | Class A $4.50 ต่อ 1 ล้าน requests |
| อ่าน (GET และอื่น ๆ) | $0.004 ต่อ 10,000 requests | $0.0036 ต่อ 10,000 requests | Class B $0.36 ต่อ 1 ล้าน requests |
| Data transfer out ไปอินเทอร์เน็ต | ฟรี 100 GB/เดือน (รวมทั้งบัญชี AWS ทุก region) จากนั้น **$0.120/GB** (10 TB แรก) · $0.085 · $0.082 · $0.080 | ฟรี 100 GB/เดือน (รวมทั้งบัญชี) จากนั้น **$0.108/GB** (10 TB แรก) · $0.0765 · $0.0738 · $0.072 | **ฟรี (ไม่มีค่า egress)** |
| Free tier | 100 GB DTO รวมทั้งบัญชี (ดูข้างบน) | เหมือนกัน | 10 GB-เดือน storage, 1 ล้าน Class A, 10 ล้าน Class B ต่อเดือน (Standard เท่านั้น) |
| หมายเหตุ | — | — | ปัดขึ้นเป็นหน่วยถัดไป (เช่น 1.1 GB-เดือน คิด 2 GB-เดือน) · DeleteObject ฟรี |
| Source | https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonS3/current/ap-southeast-1/index.json (offer version 20261214230727) · https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AWSDataTransfer/current/ap-southeast-1/index.json (version 20261216201215) · หน้าคน: https://aws.amazon.com/s3/pricing/ | https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonS3/current/ap-southeast-7/index.json · https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AWSDataTransfer/current/ap-southeast-7/index.json | https://developers.cloudflare.com/r2/pricing/ |

- หน้าเว็บ https://aws.amazon.com/s3/pricing/ fetch ได้ (HTTP 200) แต่ตารางราคาแสดงด้วย JavaScript จึงอ่านตัวเลขจาก **AWS Price List API** (JSON ทางการของ AWS) แทน
- S3 Standard-Infrequent Access (Singapore) สำหรับ backup: $0.0138/GB-เดือน, ดึงข้อมูล $0.01/GB, PUT $0.01 ต่อ 1,000, GET $0.01 ต่อ 10,000 — https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonS3/current/ap-southeast-1/index.json · ระยะเวลาจัดเก็บขั้นต่ำและขนาด object ขั้นต่ำของ Standard-IA: **UNVERIFIED** (ไม่อยู่ใน JSON ที่ตรวจ)
- Region ปัจจุบันของ bucket `dream-social-media`: **UNVERIFIED** (ต้องตรวจใน AWS Console) — เอกสารนี้คำนวณด้วย Singapore เป็นค่าหลักและแสดง Bangkok เปรียบเทียบ

### 1.2 AI API (USD ต่อ 1 ล้าน tokens, Standard tier)

| Provider | Model | Input | Output | หมายเหตุ | Source |
| --- | --- | --- | --- | --- | --- |
| OpenAI | `gpt-6-luna` | $0.10 | $0.50 | short context (≤272K input tokens) | https://developers.openai.com/api/docs/pricing |
| OpenAI | `gpt-6.1-terra` | $1.00 | $5.00 | short context | https://developers.openai.com/api/docs/pricing |
| OpenAI | `gpt-6.2-sol` | $2.00 | $10.00 | short context | https://developers.openai.com/api/docs/pricing |
| OpenAI | `gpt-5.4-mini` | $0.75 | $4.50 | — | https://developers.openai.com/api/docs/pricing |
| OpenAI | `gpt-4o-mini` | $0.15 | $0.60 | — | https://developers.openai.com/api/docs/pricing |
| Anthropic | Claude Haiku 5.5 | $0.10 | $0.50 | prompts ≤100,000 tokens | https://platform.claude.com/docs/en/about-claude/pricing |
| Anthropic | Claude Haiku 4.5 | $1.00 | $5.00 | — | https://platform.claude.com/docs/en/about-claude/pricing |
| Anthropic | Claude Sonnet 5.5 | $2.00 | $10.00 | — | https://platform.claude.com/docs/en/about-claude/pricing |
| Anthropic | Claude Opus 5.5 | $4.00 | $20.00 | — | https://platform.claude.com/docs/en/about-claude/pricing |
| Google | Gemini 3.1 Flash-Lite | $0.25 | $1.50 | text/image/video input · free tier: ข้อมูล *Used to improve our products: Yes* (paid tier: No) | https://ai.google.dev/gemini-api/docs/pricing |
| Google | Gemini 3.5 Flash-Lite | $0.30 | $2.50 | — | https://ai.google.dev/gemini-api/docs/pricing |
| Google | Gemini 3.8 Flash | $0.75 → **$1.50** | $3.75 → **$7.50** | ราคาต่ำถึง 2026-12-31 · **ขึ้นราคาตั้งแต่ 2027-01-01** | https://ai.google.dev/gemini-api/docs/pricing |

- URL https://ai.google.dev/gemini-api/docs/pricing redirect ไป `https://aistudio.google.com/docs/pricing` (หน้า *Gemini Developer API pricing*) ซึ่งเป็นที่มาของตัวเลข Gemini
- Anthropic ระบุว่า Claude 4.7 ขึ้นไปใช้ tokenizer ใหม่ที่ *produces approximately 30% more tokens for the same text* → ค่าใช้จ่ายจริงของ Haiku/Sonnet/Opus 5.5 อาจสูงกว่าตารางข้อ 3.6 ประมาณนั้น — https://platform.claude.com/docs/en/about-claude/pricing
- จำนวน token ของข้อความภาษาไทยต่อ caption: **UNVERIFIED** (ใช้สมมติฐาน 1,500 input + 400 output ตามโจทย์ ต้องวัดจริงจากตาราง `ai_usage`)

### 1.3 Social API (จากงานวิจัยที่ตรวจกับเอกสารทางการ 2026-12-21)

| Platform | ราคา | Source |
| --- | --- | --- |
| X | Pay-per-use (ไม่มี subscription): Post: Create **$0.015** · **Post: Create (with URL) $0.200** · Post: Create (summoned) $0.010 · Interaction: Delete $0.010 · Content: Manage $0.005 · Media Metadata $0.005 · Posts: Read $0.005/resource · User: Read $0.010/resource · Owned Reads $0.001/resource · Webhook `post.create` $0.005/event · โบนัส $20 เมื่อซื้อเครดิตครั้งแรก + match auto-recharge ครั้งแรกสูงสุด $50 (หมดอายุ 3 เดือน) · นิยาม "with URL" และราคา analytics/media upload: **UNVERIFIED** | https://docs.x.com/x-api/getting-started/pricing · https://docs.x.com/x-api/getting-started/free-credits |
| LINE OA (ไทย) | ฟรี 0 บาท (300 ข้อความ, ส่งเพิ่มไม่ได้) · เบสิก 1,280 บาท (15,000 ข้อความ + 0.1 บาท/ข้อความเพิ่ม) · โปร 1,780 บาท (35,000 ข้อความ + 0.06 บาท/ข้อความเพิ่ม) · *ราคายังไม่รวม VAT 7%* · **1 ผู้รับ = 1 ข้อความ**, reply ไม่นับ | https://lineforbusiness.com/th/service/line-oa-features/broadcast-message (ตรวจซ้ำวันนี้) · https://developers.line.biz/en/docs/messaging-api/pricing/ |
| Facebook, Instagram, Threads | ไม่พบค่าธรรมเนียม (ฟรี) · Platform Terms 11.f: *We do not guarantee that Platform will always be free.* | https://developers.facebook.com/terms/ |
| YouTube / YouTube Shorts | ไม่มีราคา USD ใช้ quota (100 uploads/วัน/project) | https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits |
| Bluesky | ฟรี (ไม่พบ paid tier) | https://bsky.network/docs/bluesky-api |
| Mastodon | ฟรี (ขึ้นกับ instance) | https://docs.joinmastodon.org/spec/oauth/ |
| TikTok | **UNVERIFIED** (ไม่พบหน้าราคา) | https://developers.tiktok.com/docs/en/content-posting-api-overview |
| LinkedIn | **UNVERIFIED** (ไม่พบในเอกสาร Marketing API) | https://learn.microsoft.com/en-us/linkedin/marketing/increasing-access |
| Pinterest | **UNVERIFIED** (ไม่พบ paid tier) | https://developers.pinterest.com/docs/key-concepts/access-tiers/ |
| Google Business Profile | **UNVERIFIED** (เอกสารเขียน *If prompted, enable billing*) | https://developers.google.com/my-business/content/basic-setup |

### 1.4 บริการอื่น

| บริการ | ราคา | Source |
| --- | --- | --- |
| Amazon SES — Pricing plans | Essentials **$0.16** / Pro $0.22 / Enterprise $0.23 ต่อ 1,000 อีเมล (0–10M/เดือน) · ค่าแผนต่อบัญชีต่อ region ต่อเดือน: Essentials ไม่มี, Pro $105, Enterprise $500 · *New SES accounts … will start on the Essentials plan beginning July 21, 2026* และเปลี่ยนเป็น à la carte ได้ทุกเมื่อ | https://aws.amazon.com/ses/pricing/ |
| Amazon SES — à la carte | Outbound **$0.10 ต่อ 1,000 อีเมล** + $0.12/GB ของไฟล์แนบ | https://aws.amazon.com/ses/pricing/ |
| AWS Free Tier (บัญชีใหม่) | เครดิตสูงสุด $200 ใช้ได้ภายใน 12 เดือน (บัญชีเดิมของเจ้าของอาจไม่มีสิทธิ์: **UNVERIFIED**) | https://aws.amazon.com/ses/pricing/ |
| Sentry Developer | **Free** · 1 user · 5,000 errors, 5M spans, 50 replays, 5 GB logs, 1 GB attachments, 1 uptime monitor, 1 cron monitor · *does not allow additional volume beyond the included amount* | https://sentry.io/pricing/ |
| Sentry Team | **$29/เดือน** · unlimited users · 50,000 errors · ส่วนเกิน errors เริ่ม $0.000363/error | https://sentry.io/pricing/ |
| Cloudflare Free | **$0/เดือน** · DNS, Unmetered DDoS Protection, CDN, Universal SSL | https://www.cloudflare.com/plans/ |
| Cloudflare Pro | $20/เดือน (รายปี) หรือ $25/เดือน (รายเดือน) | https://www.cloudflare.com/plans/ |
| ChatGPT Business (ทางเลือก สำหรับ MCP) | Standard seat **THB 630/เดือน** (รายปี) หรือ **THB 780/เดือน** (รายเดือน) · Premium seat THB 3,150 / 3,900 · การรวม VAT: **UNVERIFIED** | https://openai.com/business/pricing/ (หน้าที่ `openai.com/api/pricing/` redirect ไป) |
| VPS (ของเดิม) | ผู้ให้บริการและราคา: **UNVERIFIED** | — |
| Prometheus / Grafana self-hosted | ซอฟต์แวร์ open-source ไม่มีค่า license (ใช้ทรัพยากร VPS) | — |

- งานวิจัย MCP ระบุว่า custom MCP server แบบเต็มรูปแบบใช้ได้บน ChatGPT **Business และ Enterprise/Edu** ส่วน Plus/Pro/Go/Free เป็น **UNVERIFIED** และ Claude ใช้ custom connector ได้ตั้งแต่ Free (1 connector) — [research/mcp.md](research/mcp.md)

## 2. สถานการณ์และสมมติฐานการใช้งาน

ตัวเลขในหัวข้อนี้เป็น **สมมติฐานสำหรับประมาณการ** (ไม่ใช่ข้อมูลจริง) ต้องแทนด้วยค่าจริงจากตาราง `api_usage`, `ai_usage` และ storage metrics หลังระบบทำงาน

| สมมติฐาน | S1 เจ้าของปัจจุบัน | S2 เติบโต | S3 SaaS ขนาดเล็ก | หมายเหตุ |
| --- | --- | --- | --- | --- |
| Workspaces / แบรนด์ | 1 / 2 (แบรนด์ A, แบรนด์ B) | 1 / 5 | 20 workspaces | ตามโจทย์ |
| Social accounts | ~10 | ~25 (สมมติ 5 ต่อแบรนด์) | ~200 (สมมติ 10 ต่อ workspace) | S2/S3 เป็นสมมติฐาน |
| โพสต์ต่อเดือน (นับต่อปลายทาง = post target) | 300 | 1,500 | 10,000 | ตามโจทย์ |
| สัดส่วนประเภทโพสต์ | รูป 50% · วิดีโอ/Reel 30% · ข้อความ 20% | เหมือนกัน | เหมือนกัน | สมมติฐาน |
| Media asset ใหม่ต่อเดือน (ใช้ซ้ำข้ามแพลตฟอร์ม) | รูป 60 · วิดีโอ 25 | รูป 300 · วิดีโอ 125 | รูป 2,000 · วิดีโอ 833 | 1 รูปใช้ ~2.5 ปลายทาง, 1 วิดีโอใช้ ~3.6 ปลายทาง |
| ขนาดที่เก็บต่อ asset | รูป 3 MB (ต้นฉบับ + resize + thumbnail) · วิดีโอ 120 MB (ต้นฉบับ 80 MB + transcode) | เหมือนกัน | เหมือนกัน | สมมติฐาน (Reel 1080×1920 ยาว ≤90 วินาที) |
| Storage สะสม (คิดที่เดือนที่ 12, ไม่ลบ) | 38.2 GB | 190.8 GB | 1,272 GB | = asset ใหม่/เดือน × 12 |
| Data transfer out จาก storage ต่อเดือน | 7.9 GB | 39.5 GB | 256.6 GB | provider ดึงไฟล์/worker ดาวน์โหลดเพื่ออัปโหลด (2 MB ต่อรูป, 40 MB ต่อวิดีโอต่อปลายทาง) + FFmpeg ดาวน์โหลดต้นฉบับ + preview บน dashboard (2/10/60 GB) |
| Storage requests ต่อเดือน | PUT 550 · GET 3,450 | PUT 2,750 · GET 17,250 | PUT 18,330 · GET 114,990 | 5 PUT/รูป, 10 PUT/วิดีโอ, 3 GET/ปลายทาง, 30 GET preview/asset |
| โพสต์ X ที่มีลิงก์ | 30 | 150 | 1,000 | S1 ตามโจทย์ · S2/S3 สมมติ 10% ของโพสต์เป็น X ที่มีลิงก์ |
| การอ่าน X (analytics/reconcile) | 7 reads/โพสต์ X | เหมือนกัน | เหมือนกัน | คิดแบบอนุรักษ์ที่ Posts: Read $0.005/resource (การ map endpoint analytics → ราคา **UNVERIFIED**) |
| AI caption generations | 450 | 2,250 | 15,000 | 1.5 ครั้ง/โพสต์ (รวม rewrite) · 1,500 input + 400 output tokens/ครั้ง ตามโจทย์ |
| อีเมลระบบ (แจ้งเตือน, อนุมัติ, reset password) | 1,000 | 5,000 | 50,000 | สมมติฐาน |
| ขนาดฐานข้อมูล PostgreSQL | 1 GB | 5 GB | 30 GB | สมมติฐาน |
| Backup | pg_dump รายวัน (บีบอัด ~20% ของ DB) เก็บ 30 วัน = 6 GB | 30 GB | 180 GB | สมมติฐาน |
| ผู้ใช้ Sentry | 1 คน | 1 คน | หลายคน | Developer plan รองรับ 1 user |

## 3. รายละเอียดแต่ละรายการค่าใช้จ่าย

### 3.1 VPS (มีอยู่แล้ว)

- **ค่าใช้จ่ายส่วนเพิ่ม: ~0 THB** สำหรับ S1 และ S2 ถ้า VPS ปัจจุบันมีทรัพยากรเหลือ · ผู้ให้บริการและราคา VPS ปัจจุบัน: **UNVERIFIED**
- **สเปกที่แนะนำ (ข้อเสนอ): 4 vCPU / 8 GB RAM** สำหรับ PostgreSQL + Redis + API + Worker + Scheduler + Next.js + Prometheus/Grafana บนเครื่องเดียว (Modular Monolith ตาม §5)
- **สิ่งที่ต้องเฝ้าดู:**
  - CPU spike จาก **FFmpeg transcoding** (§6.8) → จำกัด concurrency ของ media worker (เช่น 1 งานพร้อมกัน) และตั้ง `nice`/cgroup limit
  - RAM: PostgreSQL `shared_buffers` + Redis + Node.js; เฝ้า OOM kill
  - Disk: ไฟล์ชั่วคราวของวิดีโอระหว่าง transcode/upload, WAL ของ PostgreSQL, Prometheus TSDB retention, Docker images
  - **Bandwidth ขาออกของ VPS:** worker ต้องอัปโหลด bytes ไป X, YouTube, LinkedIn, Bluesky, Mastodon, TikTok (FILE_UPLOAD) → กินโควตา bandwidth ของ VPS (โควตาของแพ็กเกจปัจจุบัน **UNVERIFIED**)
  - S3 ต้องการเครื่องแยกหรือขยาย (DB แยก, worker หลายตัว) ราคา **UNVERIFIED** — ประมาณการ S3 ในเอกสารนี้ **ยังไม่รวม** ค่าขยาย VPS

### 3.2 PostgreSQL + Redis (self-hosted บน VPS)

- ค่าใช้จ่ายส่วนเพิ่ม **0 THB** (open-source, รันใน Docker Compose บน VPS เดิม) · ต้นทุนจริงคือ RAM/disk ของ VPS และเวลาดูแล

### 3.3 Object storage (AWS S3 เดิม หรือ Cloudflare R2)

| รายการ (USD/เดือน) | S1 | S2 | S3 | สูตร |
| --- | --- | --- | --- | --- |
| S3 Singapore — storage | $0.95 | $4.77 | $31.79 | GB สะสม × $0.025 |
| S3 Singapore — PUT | $0.0028 | $0.01 | $0.09 | PUT × $0.005/1,000 |
| S3 Singapore — GET | $0.0014 | $0.0069 | $0.05 | GET × $0.004/10,000 |
| S3 Singapore — data transfer out (ไม่ใช้ free tier) | $0.95 | $4.74 | $30.80 | GB × $0.120 |
| **รวม S3 Singapore (ค่าหลัก)** | $1.91 | $9.53 | $62.72 | — |
| รวม S3 Singapore ถ้าได้ใช้ free 100 GB DTO เต็ม | $0.96 | $4.79 | $50.72 | free tier รวมทั้งบัญชี AWS อาจถูกใช้ไปกับบริการอื่นแล้ว |
| รวม S3 Bangkok (`ap-southeast-7`, ไม่ใช้ free tier) | $1.72 | $8.58 | $56.45 | $0.0225/GB · $0.108/GB DTO |
| รวม Cloudflare R2 Standard (ราคาใหม่ 2027) | $0.54 | $3.35 | $23.35 | ceil(GB − 10) × $0.0185 · requests อยู่ใน free tier · egress ฟรี |

- ราคาอ้างอิงหัวข้อ 1.1 · ค่าใช้จ่ายหลักของ S3 คือ **data transfer out** (วิดีโอที่ provider ดึงหรือ worker ดาวน์โหลด) และ storage ที่สะสมทุกเดือน
- **Cloudflare R2:** ไม่มีค่า egress ทำให้ถูกกว่าใน S2/S3 (ประหยัดราว $6.18/เดือน ใน S2 และ $39.38/เดือน ใน S3 ตามสมมติฐาน) · MASTER_PROMPT §6.8 รองรับ R2 อยู่แล้ว · ข้อควรระวัง: (1) ต้องเปิด subscription ใหม่ (ต้องได้รับอนุมัติ) (2) ค่า egress ครั้งเดียวตอนย้ายข้อมูลออกจาก S3 = ขนาด bucket เดิม × $0.120/GB (ขนาด bucket `dream-social-media` ปัจจุบัน **UNVERIFIED**) (3) ต้องตรวจว่า provider ดึงไฟล์จาก R2 public bucket/custom domain ได้ตามข้อกำหนดใน SOCIAL_API_MATRIX หัวข้อ 6.1
- **(ข้อเสนอ)** ลดค่า S3 ได้ด้วย: lifecycle rule ลบ rendition ชั่วคราวหลังเผยแพร่, ใช้ thumbnail แทนต้นฉบับใน preview, ให้ Cloudflare cache ไฟล์ preview, Duplicate Detection (§6.8)

### 3.4 Social API

| รายการ (USD/เดือน) | S1 | S2 | S3 | สูตร / หมายเหตุ |
| --- | --- | --- | --- | --- |
| X — โพสต์ที่มีลิงก์ | $6.00 | $30.00 | $200.00 | จำนวนโพสต์ × $0.200 (ถ้าไม่มีลิงก์: S1 $0.45, S2 $2.25, S3 $15.00 ที่ $0.015) |
| X — reads (analytics/reconcile, อนุรักษ์) | $1.05 | $5.25 | $35.00 | โพสต์ × 7 × $0.005 (ถ้าเป็น Owned Reads $0.001 จะถูกลง 5 เท่า; mapping **UNVERIFIED**) |
| X — ลบโพสต์ / media upload | ไม่รวม | ไม่รวม | ไม่รวม | Delete $0.010/ครั้ง ถ้ามี · ราคา media upload **UNVERIFIED** |
| Facebook / Instagram / Threads | $0 | $0 | $0 | ฟรี (Terms 11.f ไม่รับประกัน) |
| YouTube / Shorts | $0 | $0 | $0 | quota 100 uploads/วัน/project · S3 อาจต้องใช้หลาย Google Cloud project หรือขอเพิ่ม quota (ผ่าน audit) |
| Bluesky / Mastodon | $0 | $0 | $0 | ฟรี |
| TikTok / LinkedIn / Pinterest / GBP | ❓ | ❓ | ❓ | **UNVERIFIED** — ไม่รวมในยอด |
| LINE OA | ดูตารางด้านล่าง | ดูตารางด้านล่าง | ดูตารางด้านล่าง | คิดตาม **จำนวนเพื่อน × จำนวนครั้งที่ broadcast** ไม่ใช่จำนวนโพสต์ — ไม่รวมในยอด |

- X: เครดิตโบนัส $20 เมื่อซื้อครั้งแรก + match สูงสุด $50 (หมดอายุ 3 เดือน) จะครอบคลุม S1 ได้ราว 2–3 เดือนแรก (ไม่ได้หักออกจากประมาณการ) — https://docs.x.com/x-api/getting-started/free-credits
- ใน S3 (SaaS) ถ้าแต่ละ workspace ใช้ X app ของตัวเอง (bring-your-own-app ตาม SOCIAL_API_MATRIX หัวข้อ 6.2) ค่า X จะเป็นของลูกค้า ไม่ใช่ของเจ้าของระบบ

**LINE OA — ตัวอย่างค่าใช้จ่ายตามจำนวนเพื่อน** (เลือกแผนที่ถูกที่สุด · ราคา THB ไม่รวม VAT 7% · จำนวนเพื่อนจริงของ OA แบรนด์ A/แบรนด์ B: **UNVERIFIED**)

| เพื่อน (ไม่รวมที่บล็อก) | broadcast/เดือน | ข้อความ/เดือน | แผนที่ถูกที่สุด | ค่าใช้จ่าย/เดือน (THB) | รวม VAT 7% (THB) |
| --- | --- | --- | --- | --- | --- |
| 150 | 2 | 300 | ฟรี | 0 | 0 |
| 1,000 | 4 | 4,000 | เบสิก | 1,280 | 1,370 |
| 2,000 | 8 | 16,000 | เบสิก | 1,380 | 1,477 |
| 5,000 | 8 | 40,000 | โปร | 2,080 | 2,226 |
| 10,000 | 30 | 300,000 | โปร | 17,680 | 18,918 |

- จุดคุ้มทุนระหว่างแผนเบสิกและโปร: 1,280 + 0.1 × (ข้อความ − 15,000) = 1,780 → **20,000 ข้อความ/เดือน** ถ้าเกินกว่านี้แผนโปรถูกกว่า (คำนวณจากราคาในหัวข้อ 1.3)
- แผนฟรีส่งเกิน 300 ข้อความไม่ได้ → ข้อความที่เกินโควตา *ไม่ถูกส่ง* (ไม่ใช่ถูกคิดเงินเพิ่ม) ระบบต้องแสดงโควตาคงเหลือก่อนส่ง

### 3.5 AI API — ต้นทุนต่อ 1,000 captions

สูตร: ต่อ 1,000 captions = 1,000 × (1,500 × ราคา input + 400 × ราคา output) / 1,000,000 = **1.5 × input + 0.4 × output** (USD) · อ้างอิงราคาหัวข้อ 1.2

| Model | USD / 1,000 captions | THB / 1,000 captions (35) | หมายเหตุ |
| --- | --- | --- | --- |
| OpenAI gpt-6-luna | $0.350 | 12.3 |  |
| Anthropic Claude Haiku 5.5 | $0.350 | 12.3 | tokenizer ใหม่อาจใช้ token มากขึ้น ~30% |
| OpenAI gpt-4o-mini | $0.465 | 16.3 |  |
| Google Gemini 3.1 Flash-Lite | $0.975 | 34.1 |  |
| Google Gemini 3.5 Flash-Lite | $1.450 | 50.8 |  |
| Google Gemini 3.8 Flash (ถึง 2026-12-31) | $2.625 | 91.9 |  |
| Google Gemini 3.8 Flash (ตั้งแต่ 2027-01-01) | $5.250 | 183.8 | ขึ้นราคา |
| OpenAI gpt-5.4-mini | $2.925 | 102.4 |  |
| OpenAI gpt-6.1-terra | $3.500 | 122.5 |  |
| Anthropic Claude Haiku 4.5 | $3.500 | 122.5 |  |
| OpenAI gpt-6.2-sol | $7.000 | 245.0 |  |
| Anthropic Claude Sonnet 5.5 | $7.000 | 245.0 | tokenizer ใหม่อาจใช้ token มากขึ้น ~30% |
| Anthropic Claude Opus 5.5 | $14.000 | 490.0 | tokenizer ใหม่อาจใช้ token มากขึ้น ~30% |

**AI ต่อเดือนตามสถานการณ์** (3 ระดับราคาเพื่อแสดงช่วง: ประหยัด $0.35/1,000 = gpt-6-luna หรือ Haiku 5.5 · กลาง $3.50/1,000 = gpt-6.1-terra หรือ Haiku 4.5 · สูง $7.00/1,000 = gpt-6.2-sol หรือ Sonnet 5.5)

| ระดับ | S1 (450 ครั้ง) | S2 (2,250 ครั้ง) | S3 (15,000 ครั้ง) |
| --- | --- | --- | --- |
| ประหยัด | $0.16 (6 ฿) | $0.79 (28 ฿) | $5.25 (184 ฿) |
| **กลาง (ค่าหลักในยอดรวม)** | $1.57 (55 ฿) | $7.88 (276 ฿) | $52.50 (1,838 ฿) |
| สูง | $3.15 (110 ฿) | $15.75 (551 ฿) | $105.00 (3,675 ฿) |

- ไม่รวม: การสร้างรูป (image generation), reel script ยาว, analyze performance, embedding · Local LLM (§4) ไม่มีค่า API แต่ใช้ทรัพยากร VPS
- Gemini free tier: ข้อมูลอาจถูกใช้ปรับปรุงผลิตภัณฑ์ (*Used to improve our products: Yes*) → ไม่เหมาะกับข้อมูลลูกค้า SaaS — https://ai.google.dev/gemini-api/docs/pricing

### 3.6 อีเมล

| ตัวเลือก | S1 | S2 | S3 | Source |
| --- | --- | --- | --- | --- |
| Amazon SES Essentials ($0.16/1,000, ค่าเริ่มต้นของบัญชี SES ใหม่ตั้งแต่ 2026-07-21) | $0.16 | $0.80 | $8.00 | https://aws.amazon.com/ses/pricing/ |
| Amazon SES à la carte ($0.10/1,000) | $0.10 | $0.50 | $5.00 | https://aws.amazon.com/ses/pricing/ |
| SMTP เดิมของเจ้าของ (ถ้ามี) | 0 | 0 | 0 | ผู้ให้บริการ/ราคา **UNVERIFIED** |

- Dev ใช้ Mailpit (มีใน `make dev-up`) ไม่มีค่าใช้จ่าย · ข้อกำหนด SES sandbox/production access: **UNVERIFIED** (ไม่ได้ตรวจในวันนี้)

### 3.7 Monitoring

- Prometheus + Grafana + OpenTelemetry self-hosted: **0 THB** (ใช้ทรัพยากร VPS)
- Sentry **Developer (Free)**: 1 user, 5,000 errors/เดือน และ *ไม่อนุญาตให้ใช้เกิน* → พอสำหรับ S1/S2 · S3 ที่มีหลายคนต้องใช้ **Team $29/เดือน** (1,015 THB) — https://sentry.io/pricing/
- **(ข้อเสนอ)** ตั้ง sample rate ของ tracing และ filter error ซ้ำ เพื่อไม่ให้ชนเพดาน 5,000 errors

### 3.8 Domain และ Cloudflare

- ใช้ subdomain `social.example.com` บนโดเมนเดิม: **0 THB ส่วนเพิ่ม** (ค่าต่ออายุโดเมนเดิมไม่นับ)
- Cloudflare **Free $0/เดือน** (DNS, DDoS, CDN, Universal SSL) — https://www.cloudflare.com/plans/ · Pro $20–25/เดือนไม่จำเป็นในตอนนี้

### 3.9 Backup (pg_dump ไป S3)

| รายการ | S1 | S2 | S3 | สูตร |
| --- | --- | --- | --- | --- |
| ขนาด backup ที่เก็บ | 6 GB | 30 GB | 180 GB | dump/วัน × 30 วัน |
| S3 Standard Singapore | $0.15 | $0.75 | $4.50 | GB × $0.025 |
| S3 Standard-IA Singapore (ทางเลือก) | $0.08 | $0.41 | $2.48 | GB × $0.0138 + $0.01/GB เมื่อกู้คืน (ระยะเวลาขั้นต่ำ **UNVERIFIED**) |

- PUT ของ backup (30 ครั้ง/เดือน) น้อยมาก · การทดสอบกู้คืนดาวน์โหลดจาก S3 = data transfer out $0.120/GB · backup ควรอยู่คนละ bucket/prefix และเข้ารหัส (§14 Backup and Recovery)

## 4. ตารางสรุปรายสถานการณ์

หน่วย: **USD / THB ต่อเดือน** (THB คำนวณที่ 35 THB/USD) · ค่าหลัก = S3 Singapore ไม่ใช้ free tier DTO, AI ระดับกลาง, SES Essentials · ❓ = ไม่รวมเพราะราคา UNVERIFIED · LINE OA แยกเพราะขึ้นกับจำนวนเพื่อน

### 4.1 S1 — เจ้าของปัจจุบัน (2 แบรนด์, ~10 บัญชี, ~300 โพสต์/เดือน, ~30 โพสต์ X มีลิงก์)

| รายการ | ค่าใช้จ่าย/เดือน | ที่มา/หมายเหตุ |
| --- | --- | --- |
| VPS | ~0 (ใช้เครื่องเดิม) | ราคา VPS ปัจจุบัน UNVERIFIED · สเปกแนะนำ 4 vCPU/8 GB |
| PostgreSQL + Redis (self-hosted) | 0 | open-source บน VPS |
| AWS S3 Singapore (storage + requests + DTO) | $1.91 / 67 ฿ | 38.2 GB สะสม · 7.9 GB DTO · https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonS3/current/ap-southeast-1/index.json , https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AWSDataTransfer/current/ap-southeast-1/index.json |
| Backup pg_dump → S3 | $0.15 / 5 ฿ | 6 GB × $0.025 |
| X API (โพสต์มีลิงก์ + reads) | $7.05 / 247 ฿ | 30 × $0.200 + reads · https://docs.x.com/x-api/getting-started/pricing |
| Meta / YouTube / Bluesky / Mastodon API | 0 | ฟรี (ดูหัวข้อ 1.3) |
| TikTok / LinkedIn / Pinterest / GBP API | ❓ | UNVERIFIED |
| LINE OA | ดูหัวข้อ 3.4 (0–1,780+ ฿) | ตามจำนวนเพื่อน × broadcast · ไม่รวมในยอด |
| AI captions (ระดับกลาง) | $1.57 / 55 ฿ | 450 ครั้ง × $3.50/1,000 (ช่วง $0.16–$3.15) |
| อีเมล (SES Essentials) | $0.16 / 6 ฿ | 1,000 อีเมล · https://aws.amazon.com/ses/pricing/ |
| Monitoring (Prometheus/Grafana + Sentry) | 0 (Sentry Developer free) | https://sentry.io/pricing/ |
| Domain + Cloudflare Free | 0 | https://www.cloudflare.com/plans/ |
| **รวม (ค่าหลัก, ไม่รวม LINE และ ❓)** | **$10.84 / 379 ฿** | ช่วง THB ที่อัตรา 33–36: **358–390 ฿** |
| ช่วงประมาณการ ต่ำ – สูง | $7.37 – $12.42 / **258 – 435 ฿** | ต่ำ = ใช้ free 100 GB DTO ได้, AI ประหยัด, SES à la carte, ไม่นับ X reads และ Sentry Team · สูง = AI ระดับสูง |
| ถ้าเปลี่ยน storage เป็น Cloudflare R2 | $9.47 / 332 ฿ | ต่างจากค่าหลัก $1.37 · https://developers.cloudflare.com/r2/pricing/ |
| ถ้าใช้ S3 Bangkok (`ap-southeast-7`) | $10.65 / 373 ฿ | https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonS3/current/ap-southeast-7/index.json |

### 4.2 S2 — เติบโต (5 แบรนด์, ~1,500 โพสต์/เดือน)

| รายการ | ค่าใช้จ่าย/เดือน | ที่มา/หมายเหตุ |
| --- | --- | --- |
| VPS | ~0 (ใช้เครื่องเดิม) | ราคา VPS ปัจจุบัน UNVERIFIED · สเปกแนะนำ 4 vCPU/8 GB |
| PostgreSQL + Redis (self-hosted) | 0 | open-source บน VPS |
| AWS S3 Singapore (storage + requests + DTO) | $9.53 / 334 ฿ | 190.8 GB สะสม · 39.5 GB DTO · https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonS3/current/ap-southeast-1/index.json , https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AWSDataTransfer/current/ap-southeast-1/index.json |
| Backup pg_dump → S3 | $0.75 / 26 ฿ | 30 GB × $0.025 |
| X API (โพสต์มีลิงก์ + reads) | $35.25 / 1,234 ฿ | 150 × $0.200 + reads · https://docs.x.com/x-api/getting-started/pricing |
| Meta / YouTube / Bluesky / Mastodon API | 0 | ฟรี (ดูหัวข้อ 1.3) |
| TikTok / LinkedIn / Pinterest / GBP API | ❓ | UNVERIFIED |
| LINE OA | ดูหัวข้อ 3.4 (0–1,780+ ฿) | ตามจำนวนเพื่อน × broadcast · ไม่รวมในยอด |
| AI captions (ระดับกลาง) | $7.88 / 276 ฿ | 2,250 ครั้ง × $3.50/1,000 (ช่วง $0.79–$15.75) |
| อีเมล (SES Essentials) | $0.80 / 28 ฿ | 5,000 อีเมล · https://aws.amazon.com/ses/pricing/ |
| Monitoring (Prometheus/Grafana + Sentry) | 0 (Sentry Developer free) | https://sentry.io/pricing/ |
| Domain + Cloudflare Free | 0 | https://www.cloudflare.com/plans/ |
| **รวม (ค่าหลัก, ไม่รวม LINE และ ❓)** | **$54.21 / 1,897 ฿** | ช่วง THB ที่อัตรา 33–36: **1,789–1,951 ฿** |
| ช่วงประมาณการ ต่ำ – สูง | $36.83 – $62.08 / **1,289 – 2,173 ฿** | ต่ำ = ใช้ free 100 GB DTO ได้, AI ประหยัด, SES à la carte, ไม่นับ X reads และ Sentry Team · สูง = AI ระดับสูง |
| ถ้าเปลี่ยน storage เป็น Cloudflare R2 | $48.02 / 1,681 ฿ | ต่างจากค่าหลัก $6.18 · https://developers.cloudflare.com/r2/pricing/ |
| ถ้าใช้ S3 Bangkok (`ap-southeast-7`) | $53.25 / 1,864 ฿ | https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonS3/current/ap-southeast-7/index.json |

### 4.3 S3 — SaaS ขนาดเล็ก (20 workspaces, ~10,000 โพสต์/เดือน)

| รายการ | ค่าใช้จ่าย/เดือน | ที่มา/หมายเหตุ |
| --- | --- | --- |
| VPS | ~0 (ใช้เครื่องเดิม) · **อาจต้องขยาย: UNVERIFIED** | ราคา VPS ปัจจุบัน UNVERIFIED · สเปกแนะนำ 4 vCPU/8 GB |
| PostgreSQL + Redis (self-hosted) | 0 | open-source บน VPS |
| AWS S3 Singapore (storage + requests + DTO) | $62.72 / 2,195 ฿ | 1271.5 GB สะสม · 256.6 GB DTO · https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonS3/current/ap-southeast-1/index.json , https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AWSDataTransfer/current/ap-southeast-1/index.json |
| Backup pg_dump → S3 | $4.50 / 158 ฿ | 180 GB × $0.025 |
| X API (โพสต์มีลิงก์ + reads) | $235.00 / 8,225 ฿ | 1000 × $0.200 + reads · https://docs.x.com/x-api/getting-started/pricing |
| Meta / YouTube / Bluesky / Mastodon API | 0 | ฟรี (ดูหัวข้อ 1.3) |
| TikTok / LinkedIn / Pinterest / GBP API | ❓ | UNVERIFIED |
| LINE OA | ดูหัวข้อ 3.4 (0–1,780+ ฿) | ตามจำนวนเพื่อน × broadcast · ไม่รวมในยอด |
| AI captions (ระดับกลาง) | $52.50 / 1,838 ฿ | 15,000 ครั้ง × $3.50/1,000 (ช่วง $5.25–$105.00) |
| อีเมล (SES Essentials) | $8.00 / 280 ฿ | 50,000 อีเมล · https://aws.amazon.com/ses/pricing/ |
| Monitoring (Prometheus/Grafana + Sentry) | $29.00 / 1,015 ฿ (Sentry Team) | https://sentry.io/pricing/ |
| Domain + Cloudflare Free | 0 | https://www.cloudflare.com/plans/ |
| **รวม (ค่าหลัก, ไม่รวม LINE และ ❓)** | **$391.72 / 13,710 ฿** | ช่วง THB ที่อัตรา 33–36: **12,927–14,102 ฿** |
| ช่วงประมาณการ ต่ำ – สูง | $265.47 – $444.22 / **9,292 – 15,548 ฿** | ต่ำ = ใช้ free 100 GB DTO ได้, AI ประหยัด, SES à la carte, ไม่นับ X reads และ Sentry Team · สูง = AI ระดับสูง |
| ถ้าเปลี่ยน storage เป็น Cloudflare R2 | $352.35 / 12,332 ฿ | ต่างจากค่าหลัก $39.38 · https://developers.cloudflare.com/r2/pricing/ |
| ถ้าใช้ S3 Bangkok (`ap-southeast-7`) | $385.45 / 13,491 ฿ | https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonS3/current/ap-southeast-7/index.json |

### 4.4 เปรียบเทียบ 3 สถานการณ์

| รายการ (USD/เดือน) | S1 | S2 | S3 |
| --- | --- | --- | --- |
| Storage S3 Singapore | $1.91 | $9.53 | $62.72 |
| Backup | $0.15 | $0.75 | $4.50 |
| X API | $7.05 | $35.25 | $235.00 |
| AI (กลาง) | $1.57 | $7.88 | $52.50 |
| Email | $0.16 | $0.80 | $8.00 |
| Sentry | $0.00 | $0.00 | $29.00 |
| **รวม USD** | **$10.84** | **$54.21** | **$391.72** |
| **รวม THB (35)** | **379 ฿** | **1,897 ฿** | **13,710 ฿** |
| ช่วง THB (อัตรา 33–36) | 358–390 ฿ | 1,789–1,951 ฿ | 12,927–14,102 ฿ |
| ช่วงต่ำ–สูง (THB, 35) | 258–435 ฿ | 1,289–2,173 ฿ | 9,292–15,548 ฿ |
| สัดส่วน X ในยอดรวม | 65% | 65% | 60% |
| + LINE OA (ถ้าใช้แผนเสียเงิน) | +0 ถึง +1,280 ฿ ขึ้นไป | ตามจำนวนเพื่อน | ตามจำนวนเพื่อนของลูกค้า |
| + ChatGPT Business สำหรับ MCP (ถ้าต้องใช้) | +630–780 ฿/seat | +630–780 ฿/seat | ลูกค้าจ่ายเอง |

**อ่านผล:** S1 มีค่าใช้จ่ายส่วนเพิ่มราว **379 บาท/เดือน** (ช่วง 258–435 บาท) และ **ราว 60–65% มาจาก X** · ถ้าเจ้าของเลือก LINE OA แผนเบสิก ค่า LINE (1,280 บาท + VAT) จะสูงกว่าค่าใช้จ่ายอื่นทั้งหมดรวมกัน · ChatGPT Business (ถ้าจำเป็นสำหรับ MCP) ก็เป็นอีกรายการที่ใหญ่กว่าค่า infrastructure

## 5. ตัวขับต้นทุนหลัก

1. **X API — โพสต์ที่มีลิงก์ $0.200/ครั้ง** (แพงกว่าโพสต์ไม่มีลิงก์ $0.015 ราว 13 เท่า) เป็นรายการใหญ่สุดในทุกสถานการณ์ (60–65% ของยอดที่คำนวณ) · แบรนด์ A โพสต์ข่าว TCAS พร้อมลิงก์บทความเป็นหลัก จึงได้รับผลกระทบโดยตรง · ทางเลือก (ข้อเสนอ): ทดสอบใส่ลิงก์ใน reply แทน (แต่ self-reply ยัง UNVERIFIED และอาจนับเป็น with URL เหมือนกัน — นิยามยัง UNVERIFIED)
2. **LINE OA** — คิดตามจำนวนเพื่อน × จำนวน broadcast ถ้าเพื่อนเกิน ~150 คนและ broadcast หลายครั้งต่อเดือน แผนฟรีจะไม่พอ และแผนเบสิก 1,280 บาท (+VAT) จะเป็นค่าใช้จ่ายรายเดือนที่ใหญ่ที่สุดของ S1
3. **AI model ที่เลือก** — ต่างกันได้ถึง 40 เท่าสำหรับงานเดียวกัน (gpt-6-luna $0.35 เทียบกับ Claude Opus 5.5 $14.00 ต่อ 1,000 captions, หัวข้อ 3.5) · Gemini 3.8 Flash ขึ้นราคาเท่าตัวตั้งแต่ 2027-01-01
4. **Video egress จาก S3** — ทุกครั้งที่ provider ดึงไฟล์หรือ worker ดาวน์โหลดวิดีโอเพื่ออัปโหลด ($0.120/GB หลัง free tier) โตตามจำนวนปลายทาง × ขนาดวิดีโอ · R2 ตัดรายการนี้ออก
5. **Storage สะสม** — ไม่มี retention policy จะโตทุกเดือน (S3 เดือนที่ 12 ≈ 1,272 GB ตามสมมติฐาน)
6. **VPS bandwidth/CPU** (ซ่อนอยู่) — FFmpeg และการอัปโหลด bytes ไปหลายแพลตฟอร์ม อาจบังคับให้ขยาย VPS ใน S3 (ราคา UNVERIFIED)
7. **ค่า social API ที่ยัง UNVERIFIED** (TikTok, LinkedIn, Pinterest, GBP) — ปัจจุบันไม่พบค่าธรรมเนียม แต่ต้องยืนยันใน developer terms ก่อนเปิดใช้ และ Meta ระบุว่าไม่รับประกันว่าจะฟรีตลอดไป

## 6. ฟีเจอร์ควบคุมต้นทุนที่ระบบต้องมี

> สถานะโค้ด (2026-12-22): มีแล้ว — บันทึก `api_usage` และ `ai_usage`, ราคา API ที่แก้ได้ด้วย `API_PRICE_OVERRIDES`, งบ AI พร้อมเตือน 80%, `ALLOW_REAL_PUBLISHING`, Emergency Stop ที่เหลือในตารางเป็นข้อเสนอ สถานะรายข้อดู [REQUIREMENTS_STATUS.md](REQUIREMENTS_STATUS.md) ตัวเลขราคาในเอกสารนี้ตรวจเมื่อ 2026-12-21 ต้องตรวจซ้ำก่อนตัดสินใจ

| ฟีเจอร์ | รายละเอียด (ข้อเสนอ) | อ้างอิง requirement |
| --- | --- | --- |
| ตาราง `api_usage` | บันทึกทุก call ที่มีต้นทุน: `workspace_id`, `brand_id`, `social_account_id`, `provider`, `operation` (เช่น `x.post_create_with_url`, `x.posts_read`, `line.broadcast`), `units`, `unit_cost_usd`, `cost_usd`, `cost_thb`, `fx_rate`, `price_version`, `occurred_at` · เขียนใน transaction เดียวกับ publishing attempt | §13 `api_usage`, §6.10 API Usage/API Cost |
| ตาราง `ai_usage` | `provider`, `model`, `input_tokens`, `output_tokens`, `cached_tokens`, `cost_usd`, `brand_id`, `feature` (generate_caption, rewrite …), `user_id`/`agent_id` | §7 AI Cost Tracking, §13 `ai_usage` |
| ตารางราคา versioned | เก็บราคาต่อหน่วยพร้อม `effective_from` และ URL แหล่งที่มา (เช่น X $0.200, R2 $0.0185 ตั้งแต่ 2027-01-01, Gemini ขึ้นราคา 2027-01-01) แทนการ hard-code · แก้ได้โดยไม่ต้อง deploy | §19 ข้อ 13–14 |
| Monthly AI Budget ต่อแบรนด์ | ตรวจงบก่อนเรียก AI ทุกครั้ง (pre-check จาก token ประมาณ) · ถึง 80% แจ้งเตือน · ถึง 100% บล็อกหรือ fallback ไป model ถูกกว่า/local LLM ตาม policy · Automation condition `Budget Remaining` | §7 Monthly AI Budget, §11 Budget Remaining |
| X cost tracking + guard | Composer แสดงค่าใช้จ่ายโดยประมาณต่อโพสต์ (มี/ไม่มีลิงก์) · งบ X รายเดือนต่อ workspace/แบรนด์ · ถึงงบแล้วหยุดคิวเฉพาะ X (สถานะ `PAUSED` พร้อมเหตุผล) · จัดการ error `CreditsDepletedProblem`/`SpendCapReachedProblem` เป็น non-retryable · แนะนำตั้ง spending limit ใน X Developer Console ด้วย | SOCIAL_API_MATRIX หัวข้อ 3.4 |
| LINE quota guard | ก่อน broadcast: อ่าน `GET /v2/bot/message/quota` + `/quota/consumption` แสดง "จะใช้ N ข้อความ (เพื่อน × message) เหลือ M" · บล็อกถ้าเกินโควตา · narrowcast ใช้ `limit.upToRemainingQuota` | SOCIAL_API_MATRIX หัวข้อ 3.10 |
| Quota counters | YouTube 100 uploads/วัน/project, IG publishing limit, TikTok ~15/วัน — ไม่ใช่เงินแต่ทำให้งานล้มเหลวถ้าไม่ตรวจ | §6.4, §6.6 |
| Storage lifecycle + metrics | retention ของ rendition ชั่วคราว/ไฟล์ที่ไม่ได้ใช้, Duplicate Detection, เก็บขนาดไฟล์และจำนวน GET ใน metrics · แสดงขนาด storage ต่อแบรนด์ | §6.8, §13 Data Retention Policy |
| Alerts | Prometheus/Grafana alert: ค่าใช้จ่ายรายวันเกิน threshold, งบใกล้หมด (80/100%), X credit ต่ำ, LINE โควตาต่ำ, disk/CPU ของ VPS · แจ้งผ่าน `notifications` + อีเมล · ตั้ง AWS Budgets alert (ใช้บริการ AWS Budgets: ราคา **UNVERIFIED** ต้องตรวจก่อนเปิด) | §12 Dashboard: API Usage และค่าใช้จ่าย |
| Dashboard / MCP | หน้า Analytics → API Cost แยกตาม provider/แบรนด์/วัน, Export CSV · MCP tool `get_api_costs` อ่านจาก `api_usage` + `ai_usage` | §6.10, §10 `get_api_costs` |
| Dry run / estimate | ปุ่ม dry run และ MCP `dry_run` แสดงต้นทุนโดยประมาณก่อนสั่ง publish จริง | §10 Dry Run |
| Kill switch | Emergency Stop ระดับ provider (เช่น หยุด X ทั้งหมดเมื่อค่าใช้จ่ายผิดปกติ) | §6.6 Emergency Stop |

## 7. บริการเสียเงินที่ต้องได้รับอนุมัติจากเจ้าของก่อนเปิดใช้ (กฎข้อ 16)

MASTER_PROMPT §19 ข้อ 16: *ห้ามเปิดใช้บริการเสียเงินโดยไม่ได้รับอนุญาต* — รายการต่อไปนี้ **ห้าม agent เปิดใช้เอง** ต้องได้รับอนุมัติเป็นลายลักษณ์อักษรจากเจ้าของก่อน (บันทึกเป็น ADR ใน [ARCHITECTURE.md](ARCHITECTURE.md#architecture-decision-records))

| # | บริการ | ค่าใช้จ่ายที่อาจเกิด | สิ่งที่ต้องขออนุมัติ |
| --- | --- | --- | --- |
| 1 | **X API credits** (pay-per-use) | $0.015–$0.200 ต่อโพสต์ + reads (S1 ≈ $7.05/เดือน) | การซื้อเครดิต, วงเงิน spending limit, การเปิด auto-recharge, การทดสอบ live ที่เสียเงิน |
| 2 | **LINE OA แผนเบสิก/โปร** | 1,280 / 1,780 บาท + VAT 7% ต่อเดือนต่อ OA + ข้อความเพิ่ม | การอัปเกรดแผน และจำนวน broadcast ต่อเดือน |
| 3 | **AI API (OpenAI / Anthropic / Gemini paid tier)** | ตาม token (หัวข้อ 3.5) | การสร้าง API key ที่ผูกบัตร, model ที่ใช้, Monthly AI Budget ต่อแบรนด์ |
| 4 | **Cloudflare R2** (subscription ใหม่) | $0.0185/GB-เดือน หลัง free 10 GB + ค่า egress ครั้งเดียวตอนย้ายออกจาก S3 | การเปิด R2 และการย้ายข้อมูล |
| 5 | **AWS S3 ส่วนเพิ่ม** (bucket ใหม่/prefix backup, lifecycle, Bangkok region) | ตามหัวข้อ 3.3/3.9 | การสร้าง bucket/region ใหม่, การเปิด replication หรือ storage class อื่น |
| 6 | **Amazon SES** (หรือ SMTP provider เสียเงิน) | $0.10–$0.16 ต่อ 1,000 อีเมล · แผน Pro $105/เดือน, Enterprise $500/เดือน | การเปิด SES production, การเลือกแผน (ห้ามอัปเกรดเป็น Pro/Enterprise โดยไม่อนุมัติ) |
| 7 | **Sentry Team** | $29/เดือน + ส่วนเกิน | การอัปเกรดจาก Developer (free) |
| 8 | **Cloudflare Pro** หรือ add-on | $20–25/เดือน | การอัปเกรดจาก Free |
| 9 | **VPS อัปเกรด/เครื่องเพิ่ม** | UNVERIFIED | การขยายสเปกหรือเพิ่มเครื่อง |
| 10 | **ChatGPT Business** (ถ้าต้องใช้สำหรับ custom MCP) | 630–780 บาท/seat/เดือน (Standard) | การสมัครแผน (งานวิจัย MCP: Plus/Pro ใช้ custom MCP ได้หรือไม่ยัง UNVERIFIED) |
| 11 | **Google Cloud billing** (ถ้าระบบขอให้เปิดตอน enable GBP/YouTube API) | UNVERIFIED | การผูก billing account |
| 12 | **TikTok / LinkedIn / Pinterest** paid terms (ถ้ามี) | UNVERIFIED | ยอมรับ developer terms ที่มีค่าใช้จ่าย |
| 13 | **AWS Budgets / CloudWatch / บริการ AWS อื่น** ที่ไม่ใช่ S3 | UNVERIFIED | การเปิดใช้ |
| 14 | **บริการ Meta ที่อาจมีค่าใช้จ่ายในอนาคต** | ปัจจุบันฟรี (Terms 11.f ไม่รับประกัน) | ถ้า Meta ประกาศราคา ต้องขออนุมัติใหม่ |

ในโค้ด การเผยแพร่จริงถูกปิดด้วย `ALLOW_REAL_PUBLISHING=false` และโหมด `validate_only` ต่อบัญชี ส่วน AI ใช้ได้เมื่อมีคนใส่ API key และตั้งงบเอง

## 8. รายการ UNVERIFIED และสิ่งที่ต้องอัปเดต

| # | รายการ | ต้องทำอะไร |
| --- | --- | --- |
| 1 | อัตราแลกเปลี่ยน USD→THB (ใช้ 35, ช่วง 33–36) | ดึงอัตราอ้างอิงจาก ธปท. หรือใบแจ้งหนี้จริง แล้วอัปเดตทุกเดือน (เก็บ `fx_rate` ใน `api_usage`) |
| 2 | ผู้ให้บริการ/ราคา/โควตา bandwidth ของ VPS ปัจจุบัน | เจ้าของยืนยัน |
| 3 | Region และขนาดปัจจุบันของ bucket `dream-social-media` | ตรวจใน AWS Console (กระทบค่าย้ายไป R2) |
| 4 | Free 100 GB DTO ของ AWS ถูกใช้ไปกับบริการอื่นแล้วหรือยัง | ดู AWS Billing |
| 5 | ราคา TikTok / LinkedIn / Pinterest / GBP API | อ่าน developer terms ของแต่ละแพลตฟอร์ม |
| 6 | นิยาม X "Post: Create (with URL)" และราคา analytics/media upload | ทดสอบ 1 โพสต์แล้วดู usage ใน X Developer Console (ต้องได้รับอนุมัติ เพราะเสียเงิน) |
| 7 | จำนวนเพื่อนจริงของ LINE OA แต่ละแบรนด์ และความถี่ broadcast | เจ้าของยืนยัน |
| 8 | จำนวน token จริงของ caption ภาษาไทย | วัดจาก `ai_usage` หลังเปิดใช้ |
| 9 | VAT/ภาษีบริการดิจิทัลต่างประเทศบนบริการ USD | ตรวจจากใบแจ้งหนี้ |
| 10 | ระยะเวลาจัดเก็บขั้นต่ำของ S3 Standard-IA, ราคา AWS Budgets, เงื่อนไข SES production access | ตรวจหน้า AWS ที่เกี่ยวข้องก่อนใช้ |
| 11 | สิทธิ์ AWS Free Tier credits ($200) ของบัญชีเดิม | ดู AWS Billing |
| 12 | ChatGPT Plus/Pro ใช้ custom MCP แบบ write ได้หรือไม่ | ตาม [research/mcp.md](research/mcp.md) ข้อ U1 |

---

*ตัวเลขทั้งหมดเป็นประมาณการจากสมมติฐานในหัวข้อ 2 และราคาที่ตรวจวันที่ 2026-12-21 · ราคาของผู้ให้บริการเปลี่ยนได้ (X ระบุ "Prices are subject to change", R2 และ Gemini ประกาศขึ้นราคาตั้งแต่ 2027-01-01) ต้องตรวจใหม่ก่อนตัดสินใจงบประมาณทุกครั้ง*
