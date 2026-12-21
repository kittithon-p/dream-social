# Dream Social — web (`apps/web`)

Next.js 16 App Router dashboard สำหรับ Dream Social (social.sunnybooks.com) คุยกับ Go API ผ่าน `/api/v1` เท่านั้น

## คำสั่ง

```bash
npm ci
npm run dev        # http://localhost:3000 (proxy /api/* → API_ORIGIN, ค่าเริ่มต้น http://localhost:8080)
npm run lint       # ESLint flat config (next core-web-vitals + typescript), max-warnings 0
npm run typecheck  # next typegen && tsc --noEmit
npm test           # vitest (api client, i18n parity, datetime, permissions, schemas)
npm run build      # production build (output: standalone)
```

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
| `proxy.ts` | redirect ไป `/login?next=` เมื่อไม่มี cookie `ds_session` |
| `lib/api` | `client.ts` (fetch + CSRF + ApiError), `schemas.ts` (zod), `endpoints.ts`, `hooks.ts`, `query-keys.ts` |
| `lib/i18n` | พจนานุกรม th (หลัก) / en — test บังคับให้ key ตรงกัน |
| `lib/forms/schemas.ts` | zod schemas ของฟอร์มทั้งหมด (สะท้อน validation ของ backend) |
| `lib/stores` | Zustand (workspace id + brand filter, sidebar) persist ใน localStorage |
| `components/ui` | shadcn/ui primitives |
| `DESIGN.md` | ระบบออกแบบ (tokens, contrast, a11y) |

ห้ามใช้ข้อมูลจำลองใน production code — หน้าของ Phase ถัดไปแสดง empty state ที่บอก Phase ตรง ๆ
