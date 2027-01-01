# Dream Social — web (`apps/web`)

Next.js 16 App Router dashboard สำหรับ Dream Social ระบบจัดการโซเชียลมีเดียแบบ open, self-hosted คุยกับ Go API ผ่าน `/api/v1` เท่านั้น

## คำสั่ง

```bash
npm ci
npm run dev        # http://localhost:3000 (proxy /api/* → API_ORIGIN, ค่าเริ่มต้น http://localhost:8080)
npm run lint       # ESLint flat config (next core-web-vitals + typescript), max-warnings 0
npm run typecheck  # next typegen && tsc --noEmit
npm test           # vitest (api client, i18n parity, datetime, permissions, schemas)
npm run i18n:check # ทุกภาษามีคีย์ครบและ placeholder ตรงกัน
npm run build      # production build (output: standalone)
```

## หน้าที่ใช้งานได้

- **เนื้อหา**: แดชบอร์ด (พร้อมขั้นตอนเริ่มต้นสี่ขั้น), เขียนโพสต์ (เทมเพลตและชุดแฮชแท็ก), ปฏิทิน (ลากเลื่อนเวลา + มุมมองรายการ), คิว (หยุด/หยุดฉุกเฉิน/เลือกว่าจะทำอย่างไรกับโพสต์ที่เลยเวลา), แบบร่าง (ตั้งเวลาหลายโพสต์), รออนุมัติ, เผยแพร่แล้ว (ลบโพสต์บนแพลตฟอร์มได้เมื่อรองรับ), ล้มเหลว, คลังสื่อ, แคมเปญและเทมเพลต
- **ข้อมูลเชิงลึก**: สถิติ, ผู้ช่วย AI, ระบบอัตโนมัติ
- **Workspace**: บัญชีโซเชียล (Mock, OAuth, LINE/Bluesky/Mastodon, กฎรายบัญชี), แบรนด์ (กฎ, เวลาโพสต์ประจำ, ชุดแฮชแท็ก), ทีม, การเชื่อมต่อ (บทความ และ Event webhooks), API & MCP, กิจกรรม, ตั้งค่า
- **ผู้ดูแลการติดตั้ง** (super admin): ตั้งค่า → ตั้งค่าเซิร์ฟเวอร์; เมื่อเปิด `PLANS_ENABLED` มีแท็บแพ็กเกจและแพ็กเกจ (ผู้ดูแล) กับแถบเตือนการชำระเงิน

เมนูซ่อนรายการที่ผู้ใช้ไม่มีสิทธิ์อ่าน หน้าและเมนูจะยังไม่แสดงจนกว่าจะรู้สิทธิ์ของผู้ใช้ (`accessState` ใน `lib/permissions.ts`)

## ภาษาและการเริ่มใช้งาน

ข้อความทั้งหมดอยู่ใน `i18n/messages/<code>.json` (อังกฤษเป็นต้นฉบับ ไทยแปลพร้อมกัน ภาษาอื่นดู [docs/TRANSLATING.md](../../docs/TRANSLATING.md)) ครั้งแรกที่เข้าเว็บเลือกภาษาตาม `Accept-Language` และจำไว้ใน cookie `ds_locale`; หลังเข้าสู่ระบบใช้ค่าในโปรไฟล์ ชื่อผลิตภัณฑ์เขียนเป็น `{app}` เสมอ (white label, [docs/WHITE_LABEL.md](../../docs/WHITE_LABEL.md)) ข้อความจากเซิร์ฟเวอร์ส่งเป็นรหัสแล้วแปลที่หน้าเว็บ

## ความปลอดภัยของหน้าเว็บ

`proxy.ts` ใส่ Content-Security-Policy พร้อม nonce ใหม่ทุกคำขอ (script ต้องมี nonce, ไม่มี `unsafe-inline`; `unsafe-eval` เฉพาะ dev) สื่อที่เก็บใน S3 อยู่คนละ host จึงอนุญาต `https:` ไว้; จำกัดได้ด้วย `CSP_MEDIA_ORIGINS` (คั่นด้วยช่องว่างหรือจุลภาค) และ **ต้องตั้งเมื่อ storage เป็น http** เช่น MinIO ในเครื่อง · path จากภายนอก (`?next=`, ลิงก์แจ้งเตือน) ต้องผ่าน `lib/safe-path.ts`

## Smoke test ในเบราว์เซอร์

ต้องเปิด web + api + worker + scheduler กับฐานข้อมูลสำหรับพัฒนาเท่านั้น (สคริปต์สร้างแบรนด์ บัญชีจำลอง และโพสต์ในฐานข้อมูลนั้น แล้วลบออกเมื่อจบ แม้ขั้นตอนใดจะล้มเหลว)
รันจากโฟลเดอร์ที่ติดตั้ง `playwright`:

```bash
BASE_URL=http://localhost:3000 E2E_EMAIL=admin@dreamsocial.test E2E_PASSWORD=... \
E2E_APPROVER_EMAIL=reviewer@dreamsocial.test node <repo>/scripts/smoke/web-e2e.js
```

`BASE_URL` ต้องตรง origin กับ `APP_URL` ของ API ปล่อย `CHROME_PATH` ว่างไว้ (Playwright จะใช้ headless shell ส่วน Chrome ตัวเต็มบน macOS จะแย่งโฟกัสแป้นพิมพ์) ใส่เฉพาะเมื่อไม่มีเบราว์เซอร์ของ Playwright และให้ชี้ไปที่ headless shell

`scripts/smoke/web-open.js` รับตัวแปรชุดเดียวกัน (ไม่ใช้ `E2E_APPROVER_EMAIL`) อ่านอย่างเดียว (ยกเว้นเมื่อตั้ง `OAUTH_API_URL` เป็น origin ของ API จะลงทะเบียน OAuth client หนึ่งตัวเพื่อตรวจหน้า consent) และตรวจว่าทุกหน้าเปิดมาครบตั้งแต่ภาพแรก: พักคำขอ `GET /api/` ทุกคำขอจากเบราว์เซอร์ไว้ แล้วต้องไม่มีตัวหมุน กล่องเทา ข้อความ "กำลังโหลด" ภาพที่เปลี่ยน หรือ error ใน console (`ONLY=<regex>` ตรวจบางหน้า)

## การเปิดหน้า

หน้าหลังเข้าสู่ระบบอ่านข้อมูลบนเซิร์ฟเวอร์ของเว็บแล้ววาดมาพร้อม HTML (`lib/server/pages.ts` + `components/app/prefetched.tsx`) ใช้ query ชุดเดียวกับเบราว์เซอร์จาก `lib/api/queries.ts` หน้าใหม่ที่อ่านข้อมูลตอนเปิดต้องเพิ่ม query ของหน้านั้นใน `lib/server/pages.ts` ไม่อย่างนั้นจะเห็นตัวโหลด ฝั่งเซิร์ฟเวอร์ส่งได้เฉพาะ `GET` พร้อม cookie `ds_session` ของผู้เปิดหน้า (`lib/api/server.ts`) จึงต้องตั้ง `API_ORIGIN` ให้ process ของเว็บตอนรันด้วย (docker-compose ตั้งไว้แล้ว) ถ้าติดต่อ API ไม่ได้ หน้าจะโหลดข้อมูลจากเบราว์เซอร์แบบเดิม การอ่านทั้งหมดของหนึ่งหน้าใช้เวลารวมได้ 3 วินาที และอ่านเฉพาะคำขอเอกสารกับการย้ายหน้าจริง ไม่อ่านตอน Next ดึงลิงก์ล่วงหน้า การเข้าสู่ระบบและการเปลี่ยนตัวผู้ใช้โหลดเอกสารใหม่เสมอ (`lib/auth-redirect.ts`) workspace แบรนด์ที่เลือก และเมนูที่พับไว้จำใน cookie `ds_workspace` และ `ds_sidebar` (ค่าเดิมใน localStorage ถูกย้ายมาเองครั้งแรก) การย้ายหน้าที่เซิร์ฟเวอร์อ่านนานเกิน 0.4 วินาทีมีแถบบอกที่ขอบบน (`instrumentation-client.ts`, `components/app/navigation-progress.tsx`)

## Environment

| Name | Used at | Default | Notes |
|---|---|---|---|
| `API_ORIGIN` | build + runtime + `next dev` | `http://localhost:8080` | ปลายทางของ rewrite `/api/:path*` (ถูก serialize ตอน build) และที่ที่เซิร์ฟเวอร์ของเว็บอ่านข้อมูลตอนเปิดหน้า (อ่านตอนรัน) |

Cookie `ds_session` (HttpOnly) + `ds_csrf` ต้องเป็น `Path=/`; local dev ต้องตั้ง `COOKIE_SECURE=false` ที่ API

## โครงสร้าง

| Path | หน้าที่ |
|---|---|
| `app/(auth)` | login, login/mfa, forgot-password, reset-password, invite, register |
| `app/(app)` | หน้าหลังเข้าสู่ระบบ (auth guard ใน `components/app/app-shell.tsx`) |
| `app/oauth/consent` | หน้าอนุญาตแอป/AI Agent (MCP OAuth) — production ต้อง route `/oauth/consent` มาที่เว็บ ส่วน `/oauth/authorize|token|register` ไปที่ API |
| `components/<feature>` | composer, posts, calendar, queue, approvals, media, campaigns, templates, schedule, social, brands, integrations, billing, settings, onboarding, dashboard, oauth |
| `public/art` | ภาพประกอบ (ดู DESIGN.md) |
| `lib/icons` | ไอคอนของทุกความหมายอยู่ที่ `map.ts` ที่เดียว โลโก้แพลตฟอร์มอยู่ที่ `platform-logos.ts` |
| `lib/composer` | ตรรกะของตัวเขียนโพสต์ (นับตัวอักษร, payload, ตั้งเวลา, diff) |
| `lib/pages` | ฟังก์ชันล้วนของแต่ละหน้า (มี test ใน `tests/`) |
| `proxy.ts` | redirect ไป `/login?next=` เมื่อไม่มี cookie `ds_session` |
| `lib/api` | `client.ts` (fetch + CSRF + ApiError), `schemas.ts` (zod), `endpoints.ts`, `hooks.ts`, `query-keys.ts` |
| `lib/i18n`, `i18n/` | ตัวโหลดข้อความและพจนานุกรมทุกภาษา — test บังคับให้ key และ placeholder ตรงกัน |
| `lib/branding` | ชื่อ สี โลโก้ และการเปิด/ปิดภาพประกอบของการติดตั้ง |
| `lib/forms/schemas.ts` | zod schemas ของฟอร์มทั้งหมด (สะท้อน validation ของ backend) |
| `lib/stores` | Zustand (workspace id + brand filter, sidebar) persist ใน localStorage |
| `components/ui` | shadcn/ui primitives |
| `DESIGN.md` | ระบบออกแบบ (tokens, contrast, a11y) |

ห้ามใช้ข้อมูลจำลองใน production code — ส่วนที่ยังไม่มีข้อมูลแสดง empty state ตามจริง

ปีที่แสดงในภาษาไทยเป็น พ.ศ. ทั้งในหน้าและในช่องวันที่ (ผ่าน `lib/datetime.ts` และ `components/ui/date-field.tsx`); ค่าที่เก็บและที่ส่ง API เป็น ค.ศ. เสมอ

Secret ที่ผู้ใช้กรอก (LINE channel secret, Bluesky app password) อยู่ใน state ของฟอร์มเท่านั้น ห้ามใส่ URL, query cache, storage หรือ log
