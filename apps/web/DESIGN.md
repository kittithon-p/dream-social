# DESIGN.md — Dream Social web

แหล่งความจริงเดียวของระบบออกแบบ (CSS tokens ใน `app/globals.css` และ components เป็นภาพสะท้อนของไฟล์นี้)

## 1. Discovery

- **Artifact**: SaaS application / operations dashboard (publishing desk plus settings)
- **ผู้ใช้**: คนหรือทีมเล็กที่ดูแลโซเชียลของธุรกิจ ครีเอเตอร์ หรือองค์กร ติดตั้งใช้เอง ใช้งานทุกวัน (ภาษาไทยและอังกฤษ)
- **Primary job**: ตั้งค่าแบรนด์ ทีม และสิทธิ์ให้ถูกต้อง แล้ววางแผนและเผยแพร่โพสต์อย่างมีระเบียบ
- **Brand adjectives**: ไว้ใจได้ (trustworthy), เป็นระเบียบ (orderly), สงบ (calm), แม่นยำ (precise), อบอุ่นแบบไทย (warm-Thai)
- **Aesthetic essence**: “navy editorial desk”

## 2. Aesthetic commitment

Editorial operations desk: navy rail (#1B2138) แบบหนังสือพิมพ์/โต๊ะบรรณาธิการ + พื้นที่ทำงานสีอ่อน (#F8FAFC) ความหนาแน่นปานกลาง
เน้นตาราง ตัวเลข tabular และ hairline borders ไม่ใช้ gradient, glow, glassmorphism หรือ emoji

**Signature move**: แถบนำทาง navy ถาวร กับภาพตัดกระดาษยามค่ำชุดเดียวที่เห็นตอนเข้าสู่ระบบและในหน้าว่าง ความซื่อสัตย์เป็นส่วนหนึ่งของแบรนด์: ไม่มีข้อมูลปลอม และบัญชีทดสอบติดป้ายเสมอ

## 3. Typography

- Body + UI: **IBM Plex Sans Thai** (ไทย + ละติน) ต่อด้วย IBM Plex Sans (ละตินที่ละเอียดกว่า)
- Mono: **IBM Plex Mono** สำหรับ slug, permission keys, API key prefix, IP, request id
- เหตุผล: Plex เป็น humanist-grotesque ที่ “แม่นยำแต่ไม่เย็นชา” ตรงกับ adjectives และตระกูลเดียวกันครอบคลุมไทย/ละติน/mono
- line-height body 1.7 (ภาษาไทยมีสระบน-ล่างซ้อน), heading 1.35, `text-wrap: balance`
- Scale (ratio 1.2, base 14px UI / 16px mobile input): 12 · 14 · 16 · 20 · 24 · 30
- ตัวเลขในตารางและสถิติใช้ `.tabular` (tabular-nums)

## 4. Color (OKLCH)

| Role | Light | Dark |
|---|---|---|
| background | oklch(0.984 0.003 247.9) = #F8FAFC | oklch(0.165 0.022 272) |
| foreground | oklch(0.254 0.044 271.8) = #1B2138 | oklch(0.94 0.01 268) |
| card | white | oklch(0.205 0.026 272) |
| primary | oklch(0.488 0.195 268.8) = #354FCC | oklch(0.70 0.14 268) (desaturated, lighter) |
| muted-foreground | oklch(0.48 0.03 265) | oklch(0.70 0.025 268) |
| border (decorative) | oklch(0.905 0.01 262) | oklch(0.30 0.028 272) |
| input (control edge) | oklch(0.64 0.02 262) | oklch(0.52 0.03 270) |
| destructive | oklch(0.54 0.2 27) | oklch(0.70 0.16 25) |
| success / warning | oklch(0.50 0.12 155) / oklch(0.52 0.12 65) | oklch(0.75 0.14 155) / oklch(0.80 0.13 75) |
| sidebar | #1B2138 | oklch(0.135 0.02 272) |

Distribution ≈ 60 neutral / 30 navy / 10 primary blue. Primary ใช้กับ action หลัก, focus ring, active state เท่านั้น

### Contrast (คำนวณจาก OKLCH → sRGB, WCAG 2.x)

| Pair | Ratio |
|---|---|
| light fg / bg | 15.2 : 1 |
| light muted-fg / bg | 6.3 : 1 |
| white on primary (button) | 6.7 : 1 |
| primary text on bg | 6.4 : 1 |
| input border vs white (non-text ≥ 3:1) | 3.4 : 1 |
| sidebar fg / sidebar | 11.1 : 1 |
| sidebar muted / sidebar | 5.5 : 1 |
| sidebar active text / sidebar-accent | 7.5 : 1 |
| dark fg / bg | 16.2 : 1 |
| dark muted-fg / card | 6.7 : 1 |
| dark primary text / card | 6.6 : 1 |
| dark primary-fg on primary (button) | 6.9 : 1 |
| dark input border vs card | 3.1 : 1 |
| success/warning/destructive subtle pairs (both themes) | ≥ 5.8 : 1 |

## 5. Tokens

- Spacing base 4px; tight within groups (gap-1.5/2), generous between sections (space-y-6/8/10)
- Radius: 8px (`--radius`) for controls/cards, full for pills/avatars — max 2 values
- Shadow: **none on cards** (defined-edge approach: 1px border). Overlays (dialog, menu) keep one elevation shadow
- Motion: `--duration-fast 120ms`, `--duration-base 180ms`, ease-out; only opacity/transform; `prefers-reduced-motion` collapses all

## 6. Craft decisions

- **Layout**: desktop ≥1024px persistent navy rail (collapsible to icons, persisted); tablet/mobile → left drawer (Radix Dialog sheet). Content max-w-6xl. Forms use a two-column section grid (label column 16rem + fields).
- **Navigation**: 20 items in master-prompt order, grouped Content (1–10) / Insights (11–13) / Workspace (14–20). Items hidden when the user lacks the read permission; nothing is drawn until the permissions are known.
- **Components**: shadcn/ui (new-york) over radix-ui, shadows stripped from controls. Native `<select>` for time zone / role / brand filter (best keyboard + SR behaviour, 400+ zones).
- **States**: every data region has skeleton loading (`role=status`, `aria-busy`), empty (dashed border + copy), error (`role=alert` + request id + retry), success (sonner toasts, aria-live).
- **Forms**: real `<label>`s, hints + errors wired via `aria-describedby`, `aria-invalid`; 422 `details` mapped onto fields; first invalid field focused.
- **Iconography**: lucide 1.x at 16px, 2px stroke, one set only; every meaning has one icon in `lib/icons/map.ts`. Platform logos (Simple Icons) sit beside the platform name. Row actions are icon buttons (`common/icon-button.tsx`) with a tooltip that names them. Brand mark is a crescent over two post lines on a blue tile (`public/art/logo.png`, the same picture as `app/icon.png`).
- **Bulk actions**: a checkbox on each row that allows the action; a bar above the list says how many are chosen, explains the actions and holds them. Each post reports its own result; what failed is listed with the reason.
- **Irreversible actions** on a platform name the platform and account and say that it cannot be undone.
- **Imagery**: one set of generated 3D pictures in `public/art`, all PNG: soft clay shapes in a night scene (indigo sky, puffy crescent, gold stars, toy paper planes; cream, periwinkle, royal blue, mint), the same in light and dark theme. No stock photos, no other style. A new picture is generated with an existing one (`first-post.png`) as the style reference, 1200×675; `tests/art.test.ts` checks format and size.
  - Shown like a small window (`components/common/illustration.tsx`): rounded corners, hairline border in dark mode, at most 360px wide, decorative (empty alt), size reserved before loading, lazy, never mirrored in RTL.
  - Where: auth panel (text sits in the picture's empty lower half; the week grid is the fallback), not-found, error, no-access, and the empty states of whole pages (first post, queue/calendar, media, drafts, approvals, nothing failed, analytics, automation), and onboarding. Small empty spots keep an icon.
  - White label can switch all of them off (`useIllustrations`).
- **Dark mode**: designed, not inverted — near-black navy surfaces, elevation by lightness (bg < card < popover), primary desaturated to 0.70 L with dark text on buttons.
- **Destructive actions**: confirm dialog (AlertDialog), stays open while pending; secrets (API token, recovery codes) require an explicit acknowledgement before dismissal.

## 7. Accessibility gate

- Skip link → `#main-content`; `aria-current=page` on nav; `aria-current=date` in mini calendar
- Visible focus ring (`outline 2px var(--ring)`), never removed without replacement
- Targets ≥ 32px (controls 36px; icon buttons 32–36px)
- Color never the only signal (status badges carry text/icons)
- `<html lang>` follows the active locale
- Manual checks still needed: screen-reader announcement order for toasts, 200% zoom reflow on the brand form

## 8. Slop audit (self-check)

| Tell | Status |
|---|---|
| Inter/Roboto primary | ✅ avoided (IBM Plex Sans Thai) |
| Purple/indigo gradient | ✅ none (brand blue #354FCC solid, no gradients) |
| Icon tile above heading cards | ✅ avoided (stat tiles are text-first) |
| Border + diffuse shadow stacked | ✅ removed from cards/inputs |
| Gradient text / glow / glass | ✅ none |
| Fake metrics | ✅ none — widgets without data say so |

## Changelog

- 2026-12-28 — all pictures, the brand mark and the app icon are 3D PNG files of one set (was: cut-paper WebP and SVG)
- 2026-12-23 — v2: icons and platform logos, illustrations, permission gate, bulk selection, plans and setup screens; focus rings on tab panels and date/time fields
- 2026-12-21 — v1: Phase 1 foundation (tokens, shell, auth, brands, team, API keys, activity, settings)
