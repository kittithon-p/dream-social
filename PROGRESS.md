# PROGRESS — ความคืบหน้าโครงการ Dream Social

อ่านไฟล์นี้ต่อจาก [AGENTS.md](AGENTS.md) ทุกครั้งที่เริ่ม Session ใหม่ · อัปเดตล่าสุด: 2027-01-02 (Asia/Bangkok)

## สถานะปัจจุบัน

| Phase | สถานะ | หมายเหตุ |
|---|---|---|
| Phase 0 — Discovery & Planning | ✅ เสร็จ | เอกสารครบตาม §18 + research จาก Official docs |
| Phase 1 — Foundation | ✅ เสร็จ | Backend + Dashboard ผ่าน build/lint/test + E2E จริง |
| Phase 2 — Core Publishing | ✅ | API, engine, scheduling, แปลงวิดีโอ (ส่วนเสริม) และหน้าเว็บครบ ใช้กับ 🧪 mock provider |
| Phase 3 — Real provider adapters | ✅ โค้ดครบ 12 แพลตฟอร์ม 🧪 | Bluesky ลองกับบัญชีจริงแล้ว (ข้อความ รูป วิดีโอ ตั้งเวลา ลบ สถิติ); อีก 11 แพลตฟอร์มทดสอบกับ stub server เท่านั้น (🔑) |
| Phase 4 — MCP + CMS | ✅ โค้ดครบ 🧪 | MCP 44 tools; Ghost, WordPress, RSS; ยังไม่ได้ลองกับ ChatGPT, Claude หรือ CMS จริง |
| Phase 5 — AI / Automation / TCAS | ✅ โค้ดครบ 🧪 | ทดสอบกับ stub เท่านั้น (🔑 API key); TCAS เป็นส่วนเสริมที่ปิดไว้ |
| Phase 6 — Analytics | ✅ โค้ดครบ 🧪 | การเก็บสถิติปิดไว้เป็นค่าเริ่มต้น; รายงาน 1 ปีของทุกแบรนด์ยังช้า |
| Phase 7 — Production hardening | ✅ โค้ดและเอกสารครบ | แก้ผลตรวจความปลอดภัย, tracing, ลบข้อมูลแฝงในรูปและวิดีโอ, ทดสอบระบบล่ม 15 แบบกับ stack จริง, วัดความเร็วที่ 10,000 โพสต์; ติดตั้งบนเซิร์ฟเวอร์จริงแล้ว |
| Phase 8 — ส่วนเสริมสำหรับเปิดให้คนอื่นใช้ | ✅ โค้ดครบ 🧪 | แพ็กเกจ, เก็บเงิน (Stripe ทดสอบกับ stub เท่านั้น), Public API, เปลี่ยนชื่อและโลโก้, แนะนำผู้ใช้ใหม่; ทุกส่วนปิดไว้เป็นค่าเริ่มต้น ก่อนเก็บเงินจริงต้องลองใน test mode ของ Stripe 1 รอบ |

## ทุกหน้าเปิดมาพร้อมข้อมูล (2027-01-02)

- ✅ ทุกหน้าหลังเข้าสู่ระบบ วาดบนเซิร์ฟเวอร์พร้อมข้อมูล; `scripts/smoke/web-open.js` เปิดทุกหน้าโดยพักคำขออ่านของเบราว์เซอร์ทั้งหมดแล้วผ่านทุกหน้าใน 6 แบบของหน้าจอ (คอมพิวเตอร์ โทรศัพท์ โทรศัพท์จอแคบ ธีมสว่างและมืด) ทั้งใน Chromium และ WebKit ซึ่งเป็นเอนจินของ Safari; เทสต์เบราว์เซอร์ชุดเดิมผ่านครบบนโค้ดรวมชุดนี้
- ⏳ ข้อจำกัด: เดือนในหน้าปฏิทินวางโพสต์ลงช่องหลังวัดขนาดในเบราว์เซอร์; ปฏิทินภาษาอาหรับ รัสเซีย และเวียดนามวาดในเบราว์เซอร์เท่านั้น; ตอนเปิดครั้งแรกที่เบราว์เซอร์ยังไม่มีฟอนต์ ความกว้างของปุ่มและหัวข้ออาจขยับ 1-5px เมื่อฟอนต์มาถึง (`display: swap` เหมือนเดิม); ยังไม่ได้ตรวจใน Firefox

## หน้าจอไม่กะพริบระหว่างทำงานบนหน้า (2027-01-02)

- ✅ บันทึกอัตโนมัติไม่แสดงอะไร ป้ายรอและกล่องสีเทาแสดงเมื่อรอนาน รายการเดิมอยู่ระหว่างเปลี่ยนตัวกรอง ปฏิทินวาดครั้งเดียว; ทดสอบด้วย unit test และเบราว์เซอร์ headless กับ mock provider (desktop/โทรศัพท์ สว่าง/มืด) ยังไม่ได้ลองบนโทรศัพท์เครื่องจริงหรือกับ screen reader
- บรรทัดตรวจของหน้าเขียนโพสต์อาจยังบอกว่าตรวจแล้วได้นานสุด 1.3 วินาทีหลังแก้ข้อความ (900 มิลลิวินาทีรอพิมพ์ + 400) ปัญหาที่บล็อกแสดงทันทีที่คำตอบมา และการส่ง/ตั้งเวลา/เผยแพร่ใช้ข้อความของเวอร์ชันที่บันทึกแล้วเสมอ

## ช่วงงดและวันหยุดกับโพสต์ที่วางแผนไว้แล้ว (2027-01-01)

- ✅ ตั้งช่วงงดหรือวันหยุดทับโพสต์ที่วางแผนไว้ก่อน โพสต์ยังออกตามเวลาเดิม หน้าเว็บแจ้งหลังบันทึกว่าโพสต์ใดบ้างอยู่ในช่วงที่เพิ่งตั้ง และโพสต์ใหม่ยังตั้งเวลาในช่วงนั้นไม่ได้ (FR-SCH-006, migration 00049); ลองในเบราว์เซอร์แล้วทั้งจอคอมพิวเตอร์และโทรศัพท์ (2027-01-02) คำแปลยังไม่มีเจ้าของภาษาตรวจ
- ⏳ ยังไม่ครอบคลุม: การเปลี่ยนเขตเวลาของแบรนด์ทำให้ช่วงงดขยับโดยไม่แจ้ง และการเตือนที่รออนุมัติของ TCAS และกฎอัตโนมัติยังถูกเลื่อนหรือยกเลิกได้

## โพสต์ที่โปรแกรมส่งด้วย API key (2027-01-01)

- ✅ แบรนด์เลือกได้ว่า “อนุมัติไปเลย” (ค่าเริ่มต้น) หรือ “รอมาให้อนุมัติ” สำหรับโพสต์ที่ API key ที่ไม่ใช่ AI agent ส่ง (`approval_policy.via_api_key`, ADR-023, FR-APR-016, migration 00051); ทดสอบทั้งสองค่าโดยไม่ส่งถึงแพลตฟอร์มจริง และลองในเบราว์เซอร์แล้วทั้งจอคอมพิวเตอร์และโทรศัพท์ (2027-01-02) คำแปลยังไม่มีเจ้าของภาษาตรวจ
- อัปเดตเซิร์ฟเวอร์: ให้ API ขึ้นก่อนหน้าเว็บ และหลังย้อนกลับไปรุ่นเก่าต้องตรวจการตั้งค่านี้ของทุกแบรนด์ ([docs/DEPLOYMENT.th.md](docs/DEPLOYMENT.th.md) หัวข้อ Rollback)

## Instagram ผ่าน Buffer (2027-01-01)

- 🧪 ช่องทาง `buffer_ig` ครบทั้งเซิร์ฟเวอร์และหน้าเว็บ (ADR-024, migration 00052) ทดสอบกับ fake server เท่านั้น รวมถึงการเชื่อม เลือกช่องทาง และแจ้งผลในเบราว์เซอร์ทั้งจอคอมพิวเตอร์และโทรศัพท์ (2027-01-02)
- ✅ ตามที่เจ้าของตัดสิน: ไม่มี first comment (ปฏิเสธก่อนเผยแพร่); โปรไฟล์ Instagram ส่วนตัวแสดงตอนเชื่อมแต่เลือกไม่ได้ และ server ปฏิเสธทั้งตอนเชื่อมและตอนเผยแพร่
- 🔑 ยังไม่ได้ลองกับบัญชี Buffer จริง

## จุดค้างใน TASKS.md (2026-12-29)

- ✅ A-21, A-24, A-25, A-26, A-28, A-29, A-30 แก้ครบ (รายละเอียดใน [TASKS.md](TASKS.md) และ [CHANGELOG.md](CHANGELOG.md)); ไม่มี migration ใหม่ · Codex ตรวจจนผ่าน (VERDICT: PASS ที่ `f632a18`)
- อัปเดตเซิร์ฟเวอร์: สร้างทั้ง API และหน้าเว็บใหม่ และให้ API ขึ้นก่อนหน้าเว็บ; การเชื่อมต่อบัญชีที่เริ่มค้างไว้ต้องเริ่มใหม่
- 🔑 ตัวเลือกของ TikTok ทดสอบกับ stub เท่านั้น ยังไม่ได้ลองกับบัญชีและแอปจริง

## ภาพ 3D ทั้งชุด (2026-12-28)

- ✅ ภาพประกอบ 13 ภาพ โลโก้ และไอคอนแท็บ เป็นภาพ 3D ชุดเดียวกันที่เจนผ่าน Codex ไฟล์ PNG ทั้งหมด (`apps/web/public/art`, `apps/web/app/icon.png`); `apps/web/tests/art.test.ts` ตรวจชนิดและขนาดไฟล์

## เผยแพร่โดยไม่ต้องขออนุมัติ และวันที่ตามภาษา (2026-12-28)

- ✅ ผู้ที่มี `posts.publish` ในแบรนด์นั้นเผยแพร่ได้เลย คนอื่นทำตามนโยบายอนุมัติเหมือนเดิม (ADR-022, migration 00048); ทดสอบทั้งเซิร์ฟเวอร์และหน้าเว็บ โดยไม่ส่งถึงแพลตฟอร์มจริง
- ✅ วันที่ เวลา และช่องเลือกวันที่ ตามภาษาที่เลือกครบ 14 ภาษา (`apps/web/lib/i18n/date-styles.ts` เป็นที่เดียวที่กำหนดรูปแบบ)
- ✅ ภาษาไทยแสดง พ.ศ. ทุกจุด รวมช่องเลือกวันที่ เดือน และปี; ค่าที่เก็บและ API ยังเป็น ค.ศ.

## ตรวจขั้นตอนใช้งานทั้งระบบ (2026-12-27)

เดินทุกขั้นตอนของหน้าเว็บในเบราว์เซอร์จริงทั้งจอคอมพิวเตอร์ (1440×900) และมือถือ (390×844) กับระบบจำลอง แล้วแก้จุดที่ติดขัด (รายการใน [CHANGELOG.md](CHANGELOG.md)) ที่เหลือจากรอบนั้นแก้แล้วในหัวข้อ "จุดค้างใน TASKS.md" · Codex ตรวจจนผ่าน (VERDICT: PASS ที่ `3989a62`)

- 🧪 หยุดโพสต์ซ้ำและเดินคิวต่อ: ตรวจเฉพาะหน้าจอ คำตอบของเซิร์ฟเวอร์เป็นของจำลอง
- ⏳ ไม่ได้ลองในเบราว์เซอร์: เชื่อมต่อบัญชีเดิมใหม่จนจบกับแพลตฟอร์มจริง

## ผลการทดสอบจริง Phase 2 (2026-12-22)

| ชุดทดสอบ | ผล |
|---|---|
| Go gate ทั้ง repo: gofmt, `go vet`, `golangci-lint` | ✅ 0 issues |
| Go tests (race detector, PostgreSQL จริง) | ✅ 136 test functions ใน 22 packages |
| API contract (`TestOpenAPICoversEveryRoute`) | ✅ 116 operations |
| Critical scenarios §16 ด้วย mock provider | ✅ 1, 2, 3, 4, 5, 6, 8, 9, 10, 11, 13, 15 (7, 12, 14 อยู่ใน Phase 4-5) |
| E2E กับ process จริง (api + worker + scheduler + Postgres + Redis) | ✅ สร้างโพสต์ → ส่งอนุมัติ → อนุมัติ → ตั้งเวลา +10 วินาที → worker เผยแพร่ผ่าน mock → PUBLISHED + notification; publish-now: `retry=1` → PUBLISHED หลัง retry, `fail` → FAILED, `timeout` → reconcile เจอโพสต์ → PUBLISHED (ไม่ซ้ำ); โพสต์ข้ามแบรนด์ → 422; ตั้งเวลาก่อนอนุมัติ → 409; ผิดกฎ 120 นาที → 422 พร้อมข้อความไทย |
| Backup / restore drill (`scripts/ops/restore-drill.sh`) | ✅ จำนวนแถวตรงกันทุกตาราง |

## ผลการทดสอบจริง Phase 1 (2026-12-21)

| ชุดทดสอบ | คำสั่ง | ผล |
|---|---|---|
| Go unit + PostgreSQL integration (race detector) | `make test` | ✅ 55 test functions ใน 15 packages ผ่านทั้งหมด |
| Go lint | `go vet ./...` + `golangci-lint run` (gosec, errorlint, noctx, …) | ✅ 0 issues |
| API contract | `TestOpenAPICoversEveryRoute` | ✅ 53 operations ใน OpenAPI 3.1 ตรงกับ router |
| Migration ย้อนกลับได้ | `TestMigrationsRoundTrip` | ✅ |
| Web lint / typecheck / unit / build | `npm run lint && npm run typecheck && npm test && npm run build` | ✅ 76 tests, build 31 routes (standalone) |
| Docker image (Go) | `docker build .` | ✅ distroless non-root ~78 MB |
| Docker image (web) | `docker build --build-arg API_ORIGIN=http://api:8080 apps/web` | ✅ node:24-alpine standalone non-root (296 MB) |
| Compose config | `docker compose config` | ✅ |
| Smoke: binaries จริง + Postgres + Redis + Mailpit | migrate → bootstrap → login → invite → forgot | ✅ อีเมลภาษาไทยถึง Mailpit ผ่าน outbox → worker |
| Recovery: Redis FLUSHALL ขณะ worker ดับ + worker SIGKILL | `scripts/smoke/recovery.sh` | ✅ PASS ส่งครบ ไม่ซ้ำ (2/2, 3/3) |
| Browser E2E (Chromium) web standalone + API จริง | `scripts/smoke/web-e2e.js` | ✅ redirect→login→brands→สร้างแบรนด์ (ภาษาไทย)→roles→activity→logout, ไม่มี JS error |

## Acceptance criteria Phase 1 ที่ผ่านจริง

นับจาก [TASKS.md](TASKS.md) P1-01 ถึง P1-20: **19/20 ผ่าน (95%)** — P1-10 Google OAuth เขียนโค้ดและผ่าน unit-level แล้วแต่ 🔑 ยังไม่ได้ทดสอบกับ Google จริงเพราะต้องมี `GOOGLE_CLIENT_ID/SECRET`

| กลุ่ม | ผ่าน |
|---|---|
| Authentication (password, session, CSRF, 2FA, reset, devices, rate limit) | 7/7 |
| Google OAuth | 0/1 🔑 |
| Workspace/Brand/Website + tenant & brand isolation | 3/3 |
| RBAC + custom roles + invitations + API keys + audit | 4/4 |
| Infrastructure (repo/CI/Docker, config, DB, Redis, idempotency, outbox/worker/scheduler, observability) | 4/4 |
| Dashboard layout + Phase 1 pages | 1/1 |

## ความคืบหน้าทั้งโครงการ

ดูสถานะรายข้อใน [TASKS.md](TASKS.md) โค้ดของ Phase 0–8 ครบแล้ว ส่วนที่ต่อกับบริการภายนอก (แพลตฟอร์มอื่นนอกจาก Bluesky, AI, CMS, Stripe, ผู้ช่วย MCP) ทดสอบกับของจำลองเท่านั้น ข้อที่ยังทำบางส่วนหรือยังไม่ทำอยู่ใน [docs/REQUIREMENTS_STATUS.md](docs/REQUIREMENTS_STATUS.md)

## แยกสถานะ: เสร็จจริง / จำลอง / รอ Credential

| ประเภท | รายการ |
|---|---|
| ✅ เสร็จและทดสอบแล้ว | Phase 1 ทั้งหมดยกเว้น Google login จริง; โพสต์, อนุมัติ, คลังสื่อ, ตั้งเวลา, คิว, engine เผยแพร่ (กับ mock); หน้าเว็บ; OAuth server และ MCP server (ในเครื่อง) |
| 🧪 จำลอง | Mailpit แทน SMTP จริง; mock provider; adapter ทุกแพลตฟอร์มยกเว้น Bluesky (ลองกับบัญชีจริงแล้ว), ผู้ให้บริการ AI, Ghost/WordPress และการเก็บสถิติทดสอบกับ stub server; S3 ทดสอบกับ SigV4 fake |
| 🔑 รอ Credential/การอนุมัติ | Google OAuth client, SMTP production (Amazon SES), Meta App + App Review, X API credits, TikTok audit, YouTube OAuth verification, LINE OA plan, GBP/LinkedIn API access, AI API keys, S3 credentials |
| ⏳ ยังไม่เริ่ม | สร้างรูปด้วย AI, เทียบและย้อนเวอร์ชันในหน้าเว็บ, OAuth ของ Bluesky, แก้โพสต์ที่เผยแพร่แล้ว และข้ออื่นใน [docs/REQUIREMENTS_STATUS.md](docs/REQUIREMENTS_STATUS.md) |

## Blockers / สิ่งที่ต้องให้เจ้าของตัดสินใจ

1. แพลตฟอร์มที่ต้องมีตอน Launch (แนะนำ FB Pages + IG + Threads ก่อน เพราะฟรีและครอบคลุม) — TikTok อาจไม่ผ่าน audit สำหรับเครื่องมือใช้ภายในทีม
2. ซื้อ X API credits หรือไม่ (pay-per-use: $0.015/โพสต์, $0.20 ถ้ามีลิงก์)
3. แพ็กเกจ LINE OA (คิดตามจำนวนผู้รับต่อข้อความ)
4. ใช้ Meta App ของตัวเองต่อการติดตั้ง (แนะนำ) และเริ่ม Business Verification
5. ผู้ให้บริการอีเมล production (Amazon SES / SMTP เดิม) และ S3 region ของ bucket

## Session log

### 2026-12-21 — Phase 0 + Phase 1

- สร้าง repo `dream-social` ใหม่, บันทึก Requirement ต้นฉบับ, research Official API 13 แพลตฟอร์ม + MCP
- Backend Go (chi, pgx, sqlc, goose, asynq) + Next.js dashboard + เอกสาร §18 ครบ
- Bug ที่พบและแก้ระหว่างทดสอบ: clock skew ระหว่างแอปกับ DB ทำให้ outbox event ถูกหน่วง (ใช้ `now()` ของ DB), timestamp ออกเป็น +07:00 (บังคับ UTC), idempotency store เก็บ API key token (ไม่เก็บ secret อีกต่อไป), ตัวอักษรย่อชื่อภาษาไทยแสดงสระนำ (ใช้ Intl.Segmenter), invitation accept ของผู้ใช้เดิมที่ไม่ได้ login
- Architecture review พบและแก้: สมาชิกที่จำกัดแบรนด์ยังลบสมาชิกได้ (แก้ + test), Caddy ไม่เชื่อ Cloudflare ranges (แก้ + `caddy validate`), `go test ./...` เดินเข้า node_modules (แก้ Makefile/CI), test advisory lock เปราะ (เขียนใหม่ให้ deterministic, รัน 10 รอบผ่าน), เพิ่ม test ที่ขาด 4 ชุด
- ถัดไป: Phase 2 เริ่มที่ P2-01 (migration posts/targets/social_accounts) และ P2-02 (provider interface + mock)

### 2026-12-22 — Phase 2 เสร็จ, Phase 3–4 คืบหน้า

- เปลี่ยนวิธีทำงาน: Sonnet เขียนโค้ด, Opus ให้คำปรึกษาและรีวิว, Haiku ค้นหาและตรวจงานย่อย, lead ตรวจซ้ำและ commit
- เพิ่ม adapter ครบ 12 แพลตฟอร์ม, วิธีเชื่อมบัญชี, OAuth server และหน้าเว็บ Phase 2 ทั้งหมด (HEAD มี 252 Go test functions, OpenAPI 130 operations)
- รีวิวพบและแก้: ส่งซ้ำทันทีเมื่อโพสต์ยังไม่ขึ้นในรายการ, worker ที่เสียงานไปแล้วยังส่งต่อได้, API key ถูกนับเป็นคน, AI อนุมัติงานของ AI ได้, autosave ล้างฟอร์มสร้างโพสต์, เส้นทาง OAuth ใน Caddy ผิด, ช่องโหว่ Go stdlib (อัปเป็น 1.27.5)

### 2026-12-22 (บ่าย–เย็น) — Phase 3–6 โค้ดครบ, เป็นโปรเจกต์กลาง, หลายภาษา

- เจ้าของกำหนดให้ Dream Social เป็นโปรเจกต์ self-hosted สำหรับทุกคน: ค่าเริ่มต้นและตัวอย่างเป็นกลาง, license PolyForm Noncommercial 1.0.0, README อังกฤษและไทย
- เพิ่ม: MCP 44 tools, CMS webhooks, AI, automation, TCAS (ส่วนเสริม), analytics, ระบบ 14 ภาษา (มีข้อความอังกฤษและไทย)
- สถานการณ์สำคัญ §16 มีเทสต์ครบ 15 ข้อ: `TestScenario01`–`15` และข้อ 7 `TestApprovalReapprovalAfterEdit`, ข้อ 12 `TestWebhookIntakeAndReplay`, ข้อ 14 `TestToolScopeAndRoleAreRechecked`
- ข้อผิดพลาดสำคัญที่พบและแก้: กฎการโพสต์ของแบรนด์ไม่ถึง engine, งานใน scheduler แย่ง connection กันจนค้าง, "ส่งซ้ำทั้งหมด" ส่งโพสต์ที่ไม่รู้ผลซ้ำ, รหัสลับ webhook ถูกเก็บใน `idempotency_keys`
- **การ push และ CI:** เจ้าของกำหนดให้ push เมื่อจบแต่ละส่วน; CI เปิดกลับมาแล้วเมื่อ 2026-12-23
- **วิธี commit:** tree นี้มีหลาย agent ใช้ร่วมกัน ให้ประกอบชุดไฟล์ใน worktree แยก รันตรวจครบทั้งเว็บและ Go ที่นั่น แล้วค่อย commit
- เจ้าของตัดสินใจเรื่อง license: ธุรกิจใช้โปรโมตร้านตัวเองได้ แต่ห้ามนำโค้ดไปเปิดบริการแข่ง จึงเปลี่ยนจาก PolyForm Noncommercial เป็น **PolyForm Shield 1.0.0**
