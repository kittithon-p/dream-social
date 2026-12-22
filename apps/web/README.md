# Dream Social — web (`apps/web`)

Next.js 16 App Router dashboard สำหรับ Dream Social ระบบจัดการโซเชียลมีเดียแบบ open, self-hosted คุยกับ Go API ผ่าน `/api/v1` เท่านั้น

## คำสั่ง

```bash
npm ci
npm run dev        # http://localhost:3000 (proxy /api/* → API_ORIGIN, ค่าเริ่มต้น http://localhost:8080)
npm run lint       # ESLint flat config (next core-web-vitals + typescript), max-warnings 0
npm run typecheck  # next typegen && tsc --noEmit
npm test           # vitest (api client, i18n parity, datetime, permissions, schemas)
npm run build      # production build (output: standalone)
```

## หน้าที่ใช้งานได้ (Phase 2)

สร้างโพสต์, ปฏิทิน (ลากเลื่อนเวลา + มุมมองรายการ), คิว (หยุด/หยุดฉุกเฉิน), แบบร่าง, รออนุมัติ, เผยแพร่แล้ว, ล้มเหลว,
คลังสื่อ, แคมเปญ, บัญชีโซเชียล (Mock, OAuth, LINE/Bluesky/Mastodon), แดชบอร์ด, การแจ้งเตือน, แอปที่เชื่อมต่อ

เมนูที่เหลือแสดง placeholder บอก Phase ตรง ๆ (`CURRENT_PHASE` ใน `lib/navigation.ts`)

## ภาษาและการเริ่มใช้งาน

ครั้งแรกที่เข้าเว็บ ภาษาเลือกตาม `Accept-Language` ของเบราว์เซอร์ (ไทย/อังกฤษ) และจำตัวเลือกไว้ใน cookie `ds_locale`; หลังเข้าสู่ระบบใช้ค่าในโปรไฟล์ Workspace ใหม่ที่ยังไม่มีแบรนด์จะเห็นขั้นตอน สร้างแบรนด์ → เชื่อมต่อบัญชี → เขียนโพสต์แรก

ข้อความที่เซิร์ฟเวอร์สร้างยังเป็นภาษาไทย (เช่น ข้อความ error บางรหัส เหตุผลจากกฎของแพลตฟอร์ม การแจ้งเตือน)

## ความปลอดภัยของหน้าเว็บ

`proxy.ts` ใส่ Content-Security-Policy พร้อม nonce ใหม่ทุกคำขอ (script ต้องมี nonce, ไม่มี `unsafe-inline`; `unsafe-eval` เฉพาะ dev) สื่อที่เก็บใน S3 อยู่คนละ host จึงอนุญาต `https:` ไว้; จำกัดได้ด้วย `CSP_MEDIA_ORIGINS` (คั่นด้วยช่องว่างหรือจุลภาค) และ **ต้องตั้งเมื่อ storage เป็น http** เช่น MinIO ในเครื่อง · path จากภายนอก (`?next=`, ลิงก์แจ้งเตือน) ต้องผ่าน `lib/safe-path.ts`

## Smoke test ในเบราว์เซอร์

ต้องเปิด web + api + worker + scheduler กับฐานข้อมูลสำหรับพัฒนาเท่านั้น (สคริปต์สร้างแบรนด์ บัญชีจำลอง และโพสต์ในฐานข้อมูลนั้น แล้วลบออกเมื่อจบ แม้ขั้นตอนใดจะล้มเหลว)
รันจากโฟลเดอร์ที่ติดตั้ง `playwright`:

```bash
BASE_URL=http://localhost:3000 E2E_EMAIL=admin@dreamsocial.test E2E_PASSWORD=... \
E2E_APPROVER_EMAIL=reviewer@dreamsocial.test node <repo>/scripts/smoke/web-e2e.js
```

`BASE_URL` ต้องตรง origin กับ `APP_URL` ของ API, ใส่ `CHROME_PATH` ได้ถ้าไม่มีเบราว์เซอร์ของ Playwright

## Environment

| Name | Used at | Default | Notes |
|---|---|---|---|
| `API_ORIGIN` | build + `next dev` | `http://localhost:8080` | ปลายทางของ rewrite `/api/:path*` (ถูก serialize ตอน build) |

Cookie `ds_session` (HttpOnly) + `ds_csrf` ต้องเป็น `Path=/`; local dev ต้องตั้ง `COOKIE_SECURE=false` ที่ API

## โครงสร้าง

| Path | หน้าที่ |
|---|---|
| `app/(auth)` | login, login/mfa, forgot-password, reset-password, invite, register |
| `app/(app)` | หน้าหลังเข้าสู่ระบบ (auth guard ใน `components/app/app-shell.tsx`) |
| `app/oauth/consent` | หน้าอนุญาตแอป/AI Agent (MCP OAuth) — production ต้อง route `/oauth/consent` มาที่เว็บ ส่วน `/oauth/authorize|token|register` ไปที่ API |
| `components/<feature>` | composer, posts, calendar, queue, approvals, media, campaigns, social, dashboard, oauth |
| `lib/composer` | ตรรกะของตัวเขียนโพสต์ (นับตัวอักษร, payload, ตั้งเวลา, diff) |
| `lib/pages` | ฟังก์ชันล้วนของแต่ละหน้า (มี test ใน `tests/`) |
| `proxy.ts` | redirect ไป `/login?next=` เมื่อไม่มี cookie `ds_session` |
| `lib/api` | `client.ts` (fetch + CSRF + ApiError), `schemas.ts` (zod), `endpoints.ts`, `hooks.ts`, `query-keys.ts` |
| `lib/i18n` | พจนานุกรม th (หลัก) / en — test บังคับให้ key ตรงกัน |
| `lib/forms/schemas.ts` | zod schemas ของฟอร์มทั้งหมด (สะท้อน validation ของ backend) |
| `lib/stores` | Zustand (workspace id + brand filter, sidebar) persist ใน localStorage |
| `components/ui` | shadcn/ui primitives |
| `DESIGN.md` | ระบบออกแบบ (tokens, contrast, a11y) |

ห้ามใช้ข้อมูลจำลองใน production code — หน้าของ Phase ถัดไปแสดง empty state ที่บอก Phase ตรง ๆ

ปีที่แสดงในภาษาไทยเป็น พ.ศ. (ผ่าน `lib/datetime.ts`); ช่องกรอกวันที่และค่าที่ส่ง API เป็น ค.ศ. เสมอ

Secret ที่ผู้ใช้กรอก (LINE channel secret, Bluesky app password) อยู่ใน state ของฟอร์มเท่านั้น ห้ามใส่ URL, query cache, storage หรือ log
