# SECURITY — ความปลอดภัยของ Dream Social

> ปรับปรุงล่าสุด 2026-12-22 (Asia/Bangkok) · ผู้รับผิดชอบ: Security Engineer (doc-arch)
> ขอบเขต: threat model, การควบคุมตาม MASTER_PROMPT §14, รายละเอียดกลไกที่ทำแล้ว และแบบของกลไกที่ยังไม่ทำ
> เอกสารที่เกี่ยวข้อง: [ARCHITECTURE.md](ARCHITECTURE.md) · [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md) · [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md) · [TEST_PLAN.md](TEST_PLAN.md) · [DEPLOYMENT.md](DEPLOYMENT.md)

| สัญลักษณ์ | ความหมาย |
|---|---|
| ✅ ทำแล้ว | มีโค้ดและ test (เลขบรรทัดที่อ้างอาจเลื่อนไป ให้ค้นจากชื่อ test) |
| 🧪 Mock/Simulated | ใช้ได้เฉพาะกับตัวจำลอง |
| ⏳ Planned (Phase N) | ออกแบบไว้ ยังไม่มีโค้ด |
| 🔑 Waiting | ต้องรอ credential/การอนุมัติ/การตัดสินใจของเจ้าของ |

## สารบัญ

1. [ทรัพย์สินและผู้คุกคาม](#1-ทรัพย์สินและผู้คุกคาม)
2. [Trust boundaries](#2-trust-boundaries)
3. [STRIDE threat model](#3-stride-threat-model)
4. [การควบคุมตาม MASTER_PROMPT §14](#4-การควบคุมตาม-master_prompt-14)
5. [Authentication และ Session](#5-authentication-และ-session)
6. [CSRF และ Origin](#6-csrf-และ-origin)
7. [รหัสผ่าน และ 2FA](#7-รหัสผ่าน-และ-2fa)
8. [API key](#8-api-key)
9. [RBAC และ Brand isolation](#9-rbac-และ-brand-isolation)
10. [Secret management และ Key rotation](#key-rotation)
11. [การเข้ารหัส token ที่เก็บ](#11-การเข้ารหัส-token-ที่เก็บ)
12. [Logging และ redaction](#12-logging-และ-redaction)
13. [SSRF protection](#ssrf-protection)
14. [Webhook signature verification](#webhook-signature-verification)
15. [Upload validation](#upload-validation)
16. [Dependency และ supply chain](#16-dependency-และ-supply-chain)
17. [Backup และ Recovery](#17-backup-และ-recovery)
18. [Incident response checklist](#18-incident-response-checklist)
19. [Vulnerability disclosure](#19-vulnerability-disclosure)
20. [Security test list](#20-security-test-list)
21. [กฎการทดสอบและการโพสต์จริง](#21-กฎการทดสอบและการโพสต์จริง)
22. [ความเสี่ยงที่ยอมรับ](#22-ความเสี่ยงที่ยอมรับ-ตั้งใจไว้-ผู้ติดตั้งควรรู้)
23. [ข้อสังเกตจากการตรวจโค้ด](#23-ข้อสังเกตจากการตรวจโค้ด)

---

## 1. ทรัพย์สินและผู้คุกคาม

| ทรัพย์สิน | ทำไมสำคัญ | ที่เก็บ |
|---|---|---|
| Token ของบัญชีโซเชียล (Page token, refresh token, LINE channel secret) | ใครได้ไปโพสต์ในนามแบรนด์ได้ | `social_credentials` (✅ เข้ารหัส keyring) |
| Session / API key / OAuth token ของ MCP | สวมรอยผู้ใช้หรือ AI agent | `sessions.token_hash`, `api_keys.secret_hash` (✅ SHA-256), `oauth_*` (✅ SHA-256) |
| `ENCRYPTION_KEYS` | ถอดรหัสทุกอย่างที่เข้ารหัสไว้ | env / secret store นอก DB |
| ความถูกต้องของโพสต์ (ข่าวรับสมัคร TCAS) | ข้อมูลผิดทำร้ายนักเรียนและชื่อเสียงแบรนด์ | `posts`, `post_versions`, approval |
| การแยกแบรนด์ (แบรนด์ A ↔ แบรนด์ B) | โพสต์ผิดแบรนด์คือเหตุการณ์ร้ายแรงทางธุรกิจ (§6.2) | `brand_id` + composite FK + RBAC |
| ข้อมูลส่วนบุคคลของทีม (อีเมล, IP, user agent) | PDPA | `users`, `sessions`, `audit_logs` |
| งบประมาณ (X API credits, AI budget, LINE ข้อความตามผู้รับ) | การใช้ผิดทำให้เสียเงินจริง | `api_usage`, `ai_usage` |

| ผู้คุกคาม | ตัวอย่าง |
|---|---|
| ผู้โจมตีภายนอก | credential stuffing, CSRF, XSS, SSRF ผ่าน URL import, ปลอม webhook |
| สมาชิกทีมที่สิทธิ์น้อย | พยายามเห็น/โพสต์แบรนด์อื่น, ยกระดับ role ตัวเอง |
| AI agent / prompt injection | บทความที่มีข้อความสั่งให้ "publish ทันที", agent ที่เรียก tool เกินคำสั่ง (scenario #14) |
| Third-party ที่ถูกเจาะ | dependency ที่มีช่องโหว่, CMS ที่ถูกเจาะส่ง webhook ปลอม |
| ผู้ดูแลระบบผิดพลาด | ตั้ง `COOKIE_SECURE=false` ใน production, เปิดโพสต์จริงใน dev, ทำ key หาย |

---

## 2. Trust boundaries

```mermaid
flowchart LR
    subgraph internet["Internet (untrusted)"]
        browser["Browser"]
        ai["ChatGPT / Claude"]
        cms["Ghost / WordPress / RSS"]
        anyurl["Arbitrary URLs"]
    end
    subgraph edge["Edge"]
        cf["Cloudflare"] --> caddy["Caddy TLS"]
    end
    subgraph vps["VPS docker network (trusted)"]
        api["api"]
        mcp["mcp-server"]
        worker["worker / media-worker"]
        pg[("PostgreSQL")]
        redis[("Redis")]
    end
    subgraph ext["External services (semi-trusted)"]
        social["Social platform APIs"]
        s3["S3 / R2"]
        llm["AI providers"]
    end
    browser -->|B1| cf
    ai -->|B2| cf
    cms -->|B4 webhooks| cf
    caddy --> api
    caddy --> mcp
    worker -->|B3| social
    worker -->|B5 URL import| anyurl
    browser -->|B6 presigned upload| s3
    worker --> s3
    worker --> llm
    api --> pg
    api --> redis
    worker --> pg
```

| Boundary | จาก → ถึง | สถานะ |
|---|---|---|
| B1 | Browser → API (cookie session) | ✅ |
| B2 | MCP client → MCP server (OAuth bearer) | ✅ |
| B3 | Worker → Social platform APIs | ✅ |
| B4 | Webhook เข้า (CMS → API) | ✅ |
| B5 | URL import / CIMD fetch / outbound webhook (Server → URL ใด ๆ) | ✅ |
| B6 | Upload (Browser → S3 presigned → media-worker) | ✅ |

---
## 3. STRIDE threat model

S = Spoofing, T = Tampering, R = Repudiation, I = Information disclosure, D = Denial of service, E = Elevation of privilege

### B1 Browser → API

| STRIDE | ภัยคุกคาม | การควบคุม | สถานะ |
|---|---|---|---|
| S | credential stuffing / brute force | argon2id, rate limit `login_ip` 30/15 นาที + `login_email` 10/15 นาที, 2FA TOTP, error เหมือนกันสำหรับ user ไม่มีจริง + `BurnPasswordCheck` | ✅ `internal/auth/handlers_auth.go:49-125`, `TestLoginRateLimit` |
| S | ขโมย session cookie | `HttpOnly`, `Secure` (บังคับใน production), `SameSite=Lax`, token สุ่ม 32 bytes เก็บแค่ SHA-256, idle 7 วัน/absolute 30 วัน, หมุน token หลัง MFA, revoke ได้ | ✅ `internal/auth/service.go:106-135`, `TestSessionsDeviceManagement` |
| S | session fixation | session ใหม่ทุกครั้งที่ login และ token ใหม่หลัง MFA (`CompleteSessionMFA`) | ✅ |
| T | CSRF | HMAC CSRF token + `X-CSRF-Token` + Origin check | ✅ `TestCSRFAndOriginProtection` |
| T | mass assignment / ฟิลด์แปลก | `DecodeJSON` ปฏิเสธ unknown fields และ body > 1 MiB, validation ราย field | ✅ `internal/platform/httpx/httpx.go:81`, `TestDecodeJSONRejectsUnknownFieldsAndTrailingData` |
| R | ปฏิเสธว่าไม่ได้ทำ | audit log ใน transaction เดียวกับการเปลี่ยนแปลง พร้อม IP, user agent, request id; login ล้มเหลวบันทึกแบบ best effort | ✅ `internal/audit/audit.go:31` |
| I | IDOR ข้าม workspace/แบรนด์ | `workspace.Resolve` + `CanAccessBrand` + query มี `workspace_id` + ตอบ 404 | ✅ `TestTenantIsolation`, `TestRBACAndBrandScopedMembers` |
| I | error รั่วรายละเอียดภายใน | `WriteError` แปลง error ที่ไม่รู้จักเป็น `internal_error` และ log ฝั่ง server | ✅ `TestWriteErrorHidesInternalErrors` |
| I | account enumeration | login/forgot password ตอบเหมือนกัน (`invalid_credentials`, 202 เสมอ) | ✅ |
| I | secret ค้างใน idempotency store | response ที่มี secret (`MarkSensitive`) ไม่ถูกเก็บ replay ได้ 409 | ✅ `TestIdempotencyNeverStoresSecrets` |
| D | request ใหญ่/ช้า | body limit 1 MiB, `ReadHeaderTimeout` 10s, timeout 30s ต่อ request, `MaxHeaderBytes` 1 MiB | ✅ `internal/app/app.go:104`, `internal/server/server.go:51` |
| E | ยกระดับ role ตัวเอง/ผู้อื่น | `Access.Covers` ห้ามมอบสิทธิ์ที่ไม่มี, แก้/ลบสมาชิกที่สิทธิ์สูงกว่าไม่ได้, last-owner protection, role ระบบแก้ไม่ได้, เปลี่ยน role ตัวเองไม่ได้ | ✅ `TestPrivilegeEscalationBlocked` |
| E | XSS ใน dashboard ทำให้ขโมย CSRF token/ทำ action แทน | API ตอบเฉพาะ JSON + CSP `default-src 'none'` + `nosniff`; web ใช้ React escape อัตโนมัติ, ห้าม `dangerouslySetInnerHTML` กับข้อมูลผู้ใช้/CMS, CSP ของ web (nonce) | ✅ |

### B2 MCP client → MCP server

| STRIDE | ภัยคุกคาม | การควบคุม |
|---|---|---|
| S | token ปลอม/token ของ resource อื่น | ตรวจ signature, `iss`, `aud` = URL ของ `/mcp`, `exp`; ห้าม token passthrough |
| S | client ปลอมตัวเป็น ChatGPT | CIMD ตรวจ `client_id` = URL ของ document, redirect URI exact match, PKCE S256, `iss` ใน response; consent แสดงชื่อ client และ redirect URI |
| T | argument ถูกแก้ระหว่าง dry run กับการยืนยัน | `confirmation_token` ผูก args hash + user + client, อายุ 5 นาที, ใช้ครั้งเดียว |
| R | ไม่รู้ว่า AI ตัวไหนทำ | audit `actor_type=mcp_oauth` + `oauth_client_id` + `client_info` + `jsonrpc_id` |
| I | AI อ่านข้อมูลแบรนด์อื่น | grant ผูก workspace + แบรนด์ที่ consent ∩ RBAC สด; id ทุกตัวตรวจ ownership |
| I | prompt injection ทำให้ AI ส่งข้อมูลออก | เนื้อหาภายนอกคืนเป็นข้อมูลที่ระบุชัด, ไม่ใส่คำสั่งใน description, ไม่มี tool ที่ส่งข้อมูลไป URL ที่ AI กำหนดเองโดยไม่มีการยืนยัน |
| D | AI เรียกถี่จน DB/งบหมด | rate limit ต่อ grant และต่อ tool, AI budget, `publish_post` 10/ชั่วโมง |
| E | AI อนุมัติ/เผยแพร่เอง (scenario #14) | consent ไม่ติ๊ก approve/publish ล่วงหน้า, role ai_agent ไม่มีสิทธิ์, `ai_self_approval_forbidden`, confirmation บังคับสำหรับ publish |

### B3 Worker → Social APIs

| STRIDE | ภัยคุกคาม | การควบคุม |
|---|---|---|
| S | DNS/TLS ปลอมระหว่างทาง | HTTPS + ตรวจ certificate ปกติ (ไม่มี `InsecureSkipVerify`), base URL ของแต่ละ provider เป็นค่าคงที่ในโค้ด (ไม่รับจากผู้ใช้ ยกเว้น Mastodon/Bluesky instance ที่ผ่าน SSRF guard) |
| T | โพสต์ผิดแบรนด์/โพสต์หลังถูกยกเลิก | re-check ownership, สถานะ, การหยุดคิว, version ที่อนุมัติ ทันทีก่อนเรียก provider ภายใต้ lease lock |
| R | โพสต์ซ้ำแล้วไม่รู้ว่าเกิดจากอะไร | `publishing_attempts` write-ahead + `publishing_logs` + request hash |
| I | token รั่วใน log/error | redact header `Authorization`, ไม่ log URL ที่มี `access_token` ใน query (Meta บาง endpoint), error message ผ่าน redaction ก่อนเก็บ |
| D | rate limit/quota ของแพลตฟอร์มหมด, ค่าใช้จ่าย X พุ่ง | อ่าน header usage, `rate_limited_until`, quota guard ก่อน publish, `api_usage` + budget alert |
| E | ใช้ token ของบัญชีหนึ่งกับอีกบัญชี | credential ผูก `social_account_id` และ AAD ผูก id ของบัญชี (ciphertext ย้ายแถวแล้วถอดไม่ได้) |

### B4 Webhook เข้า

| STRIDE | ภัยคุกคาม | การควบคุม |
|---|---|---|
| S | webhook ปลอม | HMAC-SHA256 ด้วย secret ต่อ integration, เปรียบเทียบแบบ constant time |
| T | replay webhook เก่า | timestamp tolerance 5 นาที + dedupe `webhook_deliveries (integration_id, dedupe_key)` |
| R | ไม่รู้ว่า webhook ไหนสร้างโพสต์ | `webhook_deliveries` + `automation_runs` เชื่อมกับโพสต์ที่สร้าง |
| I | webhook body มีข้อมูลที่ไม่ควรเก็บ | เก็บเฉพาะ payload ที่จำเป็น, ลบหลัง 30 วัน |
| D | flood webhook | rate limit ต่อ integration, body ≤ 1 MiB, ตอบ 200 เร็วแล้วทำงานใน worker |
| E | webhook ของแบรนด์ A สร้างโพสต์ในแบรนด์ B | integration ผูกแบรนด์เดียว ไม่เชื่อ brand ใน payload; ดึงบทความจาก CMS ด้วย credential ของ integration นั้นเท่านั้น |

### B5 URL import / outbound fetch

| STRIDE | ภัยคุกคาม | การควบคุม |
|---|---|---|
| S/E | SSRF ไป metadata service (`169.254.169.254`), Redis, PostgreSQL, Docker network | SSRF guard ในหัวข้อ 13 |
| T | DNS rebinding | ตรวจ IP ตอน connect จริง (custom dialer) ไม่ใช่แค่ตอน resolve |
| D | ไฟล์ใหญ่/ช้า/zip bomb | จำกัดขนาด, เวลา, จำนวน redirect, decompression |
| I | ส่ง credential ไปโดเมนอื่นตอน redirect | ไม่ส่ง header auth เมื่อ redirect ข้าม host |

### B6 Uploads

| STRIDE | ภัยคุกคาม | การควบคุม |
|---|---|---|
| S | ไฟล์ปลอมนามสกุล | ตรวจ magic bytes ฝั่ง worker ไม่เชื่อ `Content-Type` จาก client |
| T | อัปโหลดทับไฟล์ของคนอื่น | presigned PUT ผูก object key ที่ server สร้าง (UUID) + `Content-Length`/`Content-Type` ที่เซ็นไว้ อายุ 15 นาที |
| I | EXIF มีตำแหน่ง GPS | ล้าง EXIF/GPS/XMP ก่อนไฟล์ออกจากเครื่อง (วิดีโอดู R7) |
| D | วิดีโอใหญ่มาก / FFmpeg ค้าง | จำกัดขนาดต่อชนิด, timeout และ resource limit ของ media-worker |
| E | ช่องโหว่ของ decoder (ImageTragick, FFmpeg CVE) | ไม่ใช้ ImageMagick, FFmpeg รันใน container แยกที่ไม่มี credential DB, `-protocol_whitelist file,pipe`, อัปเดต image สม่ำเสมอ, Trivy scan |

---

## 4. การควบคุมตาม MASTER_PROMPT §14

| §14 | การควบคุม | สถานะ | หลักฐาน / ไฟล์ |
|---|---|---|---|
| Encrypt Social Access Token at Rest | AES-256-GCM keyring + AAD ต่อแถว ใช้แล้วกับ TOTP secret, OAuth state, e-mail ใน outbox; `social_credentials`, integration, webhook และ AI key ใช้กลไกเดียวกัน | ✅ | `internal/platform/security/keyring.go:16-80`, `TestKeyringRotationAndAAD`, `TestTwoFactorFlow` ตรวจว่า TOTP เก็บเป็น `v1:` ciphertext |
| ใช้ Secret Management | secret มาจาก env (`.env` ที่ไม่ commit, `env_file` ใน compose) ตรวจครบตอน start; production ควรใช้ secret store (เช่น Docker secrets / SOPS) | ✅ env / ⏳ secret store | `internal/config/config.go:79-165`, `.env.example` |
| ห้าม Hardcode Credentials | ไม่มี credential ในโค้ด; compose บังคับ `POSTGRES_PASSWORD`, `REDIS_PASSWORD` ด้วย `${VAR:?}`; test ใช้ key ทดสอบที่สร้างในโค้ดเท่านั้น | ✅ | `docker-compose.yml`, `internal/server/helpers_test.go:45` |
| ห้ามบันทึก Token ลง Log | slog redaction ตามชื่อ key, access log ไม่ log query string, audit metadata redact | ✅ | `internal/platform/logging/logging.go:11-44`, `TestRedactsSensitiveAttributes`, `internal/platform/httpx/middleware.go:117` |
| HTTPS | Cloudflare (Full strict) → Caddy TLS อัตโนมัติ, HSTS ทั้งที่ Caddy และ API (production), config ปฏิเสธ `APP_URL` ที่ไม่ใช่ https ใน production | ✅ | `infrastructure/deployment/Caddyfile`, `config.go:153-163`, `TestLoadRejectsInsecureProduction` |
| Secure Cookies | `HttpOnly` (session), `Secure` (บังคับใน production), `SameSite=Lax`, cookie OAuth state จำกัด path | ✅ | `internal/auth/service.go:106-121`, `internal/auth/google.go:127` |
| CSRF Protection | HMAC(session token) + header + Origin check | ✅ | `internal/auth/service.go:100,148-175`, `TestCSRFAndOriginProtection` |
| XSS Protection | API: JSON เท่านั้น + CSP `default-src 'none'; frame-ancestors 'none'` + `X-Content-Type-Options: nosniff` + `X-Frame-Options: DENY`; web: React escape, CSP แบบ nonce (`apps/web/proxy.ts`) | ✅ | `internal/platform/httpx/middleware.go:152-166` |
| SQL Injection Prevention | ทุก query ผ่าน sqlc (parameterized) ไม่มี string concatenation ของ SQL ยกเว้น `CREATE DATABASE` ใน test helper ที่ใช้ชื่อสุ่มเอง | ✅ | `db/queries/*.sql`, `internal/store/*` |
| SSRF Protection สำหรับ URL Import | guard ตามหัวข้อ 13 | ✅ | `internal/platform/safehttp` |
| Rate Limiting | login, MFA, forgot/reset, reauth, register, invitation, API key (600/นาที/key) แบบ Redis fixed window fail-open (ดู R1) | ✅ | `internal/auth/service.go:47-57`, `TestLoginRateLimit`, `TestRedisLimiter` |
| Webhook Signature Verification | HMAC-SHA256 + timestamp tolerance + dedupe | ✅ | หัวข้อ 14 |
| File Type Validation | magic bytes + ตรวจโครงสร้าง + ล้าง metadata (+ FFmpeg เมื่อเปิด) | ✅ | หัวข้อ 15 |
| Upload Size Limits | JSON body 1 MiB ✅; ไฟล์สื่อจำกัดด้วย `MEDIA_MAX_IMAGE_MB`/`MEDIA_MAX_VIDEO_MB` | ✅ | `httpx.MaxBodyBytes` |
| Tenant Isolation | workspace Resolve + brand access + composite FK + 404 | ✅ | `internal/workspace/middleware.go:38`, `TestTenantIsolation` |
| Least Privilege | 30 permission แยกละเอียด, 9 system role, custom role ที่มอบได้ไม่เกินสิทธิ์ตัวเอง, API key = scopes ∩ ผู้สร้าง, AI agent ห้าม approve/publish, super admin ไม่มีสิทธิ์ tenant, container `read_only` + `no-new-privileges` + distroless nonroot | ✅ | `internal/rbac/*`, `internal/workspace/apikeys.go:41`, `docker-compose.yml`, `Dockerfile` |
| Audit Trail | `audit_logs` ในทุกการเปลี่ยนแปลง + login ล้มเหลว + การรีเซ็ต/2FA, เก็บ 365 วัน | ✅ | `internal/audit/audit.go`, `TestBrandCRUDAndValidation` (ตรวจจำนวน audit) |
| Token Rotation | session หมุนหลัง MFA; reset password revoke ทุก session; เปลี่ยนรหัสผ่าน revoke session อื่น; keyring rotation; social refresh token rotation ภายใต้ lock, OAuth refresh token rotation + reuse detection | ✅ | `TestPasswordResetFlow`, `TestSessionsDeviceManagement` |
| Backup and Recovery | pg_dump รายวัน + key backup แยก, outbox กู้คิวเมื่อ Redis/worker ล่ม | ✅ กู้คิว และสคริปต์ backup / ⏳ ตั้งเวลา-เข้ารหัสเป็นหน้าที่ผู้ติดตั้ง | `scripts/smoke/recovery.sh` (ผ่าน 2026-12-21), [DEPLOYMENT.md](DEPLOYMENT.md) |
| Dependency Scanning | `govulncheck` และ `npm audit --audit-level=high` ใน CI, Dependabot (gomod, npm, actions, docker) | ✅ / ⏳ Trivy | `.github/workflows/ci.yml`, `.github/dependabot.yml` |
| ห้ามใช้ Production Credentials ใน Automated Tests | test DB ต้องเป็น loopback เท่านั้น, test ใช้ key/password สมมติ, `MAIL_DRIVER=memory` ห้ามใน production | ✅ | `internal/testutil/testdb/testdb.go:32`, `config.go:160` |
| ห้ามเผยแพร่โพสต์จริงระหว่าง Dev/Test | Mock provider เป็นค่าเริ่มต้น, `ALLOW_REAL_PUBLISHING=false`, `publish_mode=validate_only` | ✅ | หัวข้อ 21 |

---
## 5. Authentication และ Session

| เรื่อง | ค่า | ที่มา |
|---|---|---|
| วิธี login | e-mail + password, Google OIDC (Authorization Code + PKCE + nonce, state เข้ารหัสใน cookie `ds_oauth` อายุ 10 นาที), invitation link | `internal/auth/handlers_auth.go`, `internal/auth/google.go` ✅ |
| Signup | ปิดโดยค่าเริ่มต้น (`ALLOW_SIGNUP=false`) เข้าระบบได้ด้วยคำเชิญหรือ `api bootstrap` เท่านั้น Google sign-in ไม่สร้างบัญชีใหม่ถ้าไม่เปิด signup; จำกัดโดเมนได้ด้วย `GOOGLE_ALLOWED_DOMAINS` | ✅ |
| Session token | 32 bytes สุ่ม (base64url) ใน cookie `ds_session`; DB เก็บ `sha256(token)` (`sessions.token_hash` unique) | `internal/auth/service.go:124` ✅ |
| อายุ | absolute `SESSION_TTL=720h` (30 วัน), idle `SESSION_IDLE_TTL=168h` (7 วัน) ตรวจตอน resolve; `last_seen_at` อัปเดตทุก 5 นาที; session ที่รอ MFA อายุ 10 นาที | `internal/auth/service.go:184-212` ✅ |
| Revoke | logout, revoke รายเครื่อง, revoke อื่นทั้งหมด, เปลี่ยนรหัสผ่าน (revoke อื่น), reset password (revoke ทั้งหมด), MFA rate limit เกิน (revoke session ที่รอ MFA) | ✅ |
| Device management | `GET /me/sessions` แสดง auth method, user agent, IP, เวลา | ✅ `TestSessionsDeviceManagement` |
| Account security endpoints | ต้องเป็น browser session เท่านั้น (API key ใช้ไม่ได้) และการเปลี่ยนรหัสผ่าน/ปิด 2FA ต้องยืนยันรหัสผ่านซ้ำ (rate limit `reauth` 5/15 นาที) | `RequireSessionUser` ✅ |
| Security notification | e-mail แจ้งเตือนเมื่อเปลี่ยนรหัสผ่าน, reset, เปิด/ปิด 2FA (ผ่าน outbox ที่เข้ารหัส) | `securityNotice` ✅ |
| คำเชิญของสมาชิกที่เสียสิทธิ์ | นำสมาชิกออกหรือ suspend แล้วคำเชิญที่สมาชิกคนนั้นส่งไว้ใน workspace นั้นและยังเปิดอยู่ถูกเพิกถอนใน transaction เดียวกัน (audit `invitation.revoke`, metadata `reason` = `member_removed` / `member_suspended`) และคำเชิญที่กำลังสร้างพร้อมกันก็ไม่รอด (ล็อกแถว membership ของผู้เชิญ) เปิดใช้สมาชิกอีกครั้งไม่คืนคำเชิญ ส่วน `users.status = disabled` ไม่เพิกถอนแถวคำเชิญ (แต่ลิงก์ใช้ไม่ได้ระหว่างนั้น ดูแถวถัดไป) | `internal/workspace/team.go` ✅ `TestRemovingAMemberCancelsTheInvitationsTheySent`, `TestAnInvitationCreatedWhileItsSenderLosesAccessDoesNotSurvive` |
| คำเชิญต้องไม่ให้สิทธิ์เกินผู้ส่งในปัจจุบัน | เปลี่ยน role หรือแบรนด์ของสมาชิก หรือแก้ custom role แล้วคำเชิญที่ผู้ส่งส่งเองไม่ได้อีกแล้ว (role ต้องอยู่ในสิทธิ์ที่ตนมี, แบรนด์ต้องเป็นของตน, ยังมี `members.manage`) ถูกเพิกถอนใน transaction เดียวกัน (audit `invitation.revoke`, `reason` = `member_changed` / `role_changed`) คำเชิญที่ยังให้ได้ยังอยู่ ตอนเปิดลิงก์และตอนรับคำเชิญตรวจผู้ส่งซ้ำอีกครั้ง (ต้องเป็นสมาชิกและบัญชีที่ active) ถ้าไม่ผ่านตอบเหมือนคำเชิญที่ถูกยกเลิก | `internal/workspace/team.go`, `internal/workspace/roles.go`, `internal/auth/invitations.go` ✅ `TestALoweredRoleCancelsTheInvitationsItNoLongerAllows`, `TestAChangedCustomRoleCancelsTheInvitationsItNoLongerAllows`, `TestAnInvitationIsCheckedAgainWhenItIsAccepted`, `TestAnInvitationCreatedWhileItsSenderIsLoweredDoesNotSurvive` |
| บัญชีถูกปิด | `users.status = disabled` → session ใช้ไม่ได้ทันที, API key ของผู้ใช้นั้นใช้ไม่ได้ | ✅ |
| Client IP | อ่าน `X-Forwarded-For` เฉพาะเมื่อ peer อยู่ใน `TRUSTED_PROXIES` (เดินจากขวา) ป้องกันการปลอม IP | `internal/platform/httpx/middleware.go:55` ✅ `TestClientIPFrom` |

---

## 6. CSRF และ Origin

1. ทุก request ที่ไม่ใช่ GET/HEAD/OPTIONS และใช้ cookie: ถ้ามี header `Origin` ต้องเท่ากับ origin ของ `APP_URL` ไม่งั้น 403 `origin_mismatch` (ตรวจก่อนแตะ cookie)
2. ต้องมี `X-CSRF-Token` = `base64url(HMAC-SHA256(key=session token, "dream-social csrf v1"))` เปรียบเทียบแบบ constant time ไม่งั้น 403 `csrf_failed`
3. token อยู่ใน cookie `ds_csrf` (ไม่ HttpOnly เพื่อให้ JS อ่านและ echo) ผูกกับ session และเปลี่ยนเมื่อ session หมุน
4. request ที่ใช้ `Authorization: Bearer` (API key) ไม่ใช้ cookie จึงไม่ต้อง CSRF และถ้าส่ง header นี้ cookie จะถูกเพิกเฉย
5. `SameSite=Lax` เป็นชั้นเสริม ไม่ใช่ชั้นหลัก

ข้อจำกัดที่ยอมรับ: endpoint `GET` ต้องไม่มีผลข้างเคียง (ตรวจใน code review; Google OAuth callback เป็น GET ที่ป้องกันด้วย state ที่เข้ารหัสแทน)

---

## 7. รหัสผ่าน และ 2FA

| เรื่อง | ค่า | สถานะ |
|---|---|---|
| Hash | argon2id `m=19456 KiB, t=2, p=1`, salt 16 bytes, key 32 bytes, PHC string, rehash อัตโนมัติเมื่อพารามิเตอร์ต่ำกว่าปัจจุบัน | ✅ `internal/platform/security/password.go:16-82`, `TestPasswordHashRoundTrip` |
| Policy | 12-128 ตัวอักษร (นับ Unicode rune รองรับภาษาไทย), ห้ามเท่ากับ e-mail; ไม่บังคับ composition ตาม NIST SP 800-63B | ✅ `TestValidatePassword` |
| Breached password check | ตรวจกับรายการรหัสผ่านที่รั่ว (k-anonymity API ของ HIBP หรือรายการ offline) | ⏳ Phase 7 (ต้องตัดสินใจเรื่องการเรียกบริการภายนอก) |
| Timing | ผู้ใช้ไม่มีจริงก็คำนวณ argon2id (`BurnPasswordCheck`) | ✅ |
| Reset | token 32 bytes เก็บ SHA-256, อายุ 1 ชั่วโมง, ใช้ครั้งเดียว, ขอใหม่ = ยกเลิกของเก่า, สำเร็จแล้ว revoke ทุก session + แจ้งเตือน e-mail, forgot ตอบ 202 เสมอ, rate limit 10/ชั่วโมง/IP และ 3/ชั่วโมง/e-mail | ✅ `TestPasswordResetFlow` |
| TOTP | RFC 6238 SHA-1 6 หลัก 30 วินาที, secret 160 bit เข้ารหัสด้วย keyring (AAD `user:<id>:totp`), ยอมรับ ±1 step, **replay guard**: step ต้องมากกว่า `totp_last_step` (UPDATE แบบมีเงื่อนไข) | ✅ `TestTOTPRFC6238Vectors`, `TestVerifyTOTPSkewAndStep`, `TestTwoFactorFlow` |
| Recovery codes | 10 ชุดรูปแบบ `XXXX-XXXX` (ไม่มี 0/O/1/I) hash ด้วย argon2id ใช้ครั้งเดียว | ✅ `TestRecoveryCodes` |
| MFA rate limit | 5 ครั้ง/10 นาทีต่อ session เกินแล้ว revoke session ที่รอ MFA | ✅ |
| บังคับ 2FA | ตัวเลือก policy ระดับ workspace "สมาชิก role owner/admin ต้องเปิด 2FA" | ⏳ Phase 7 (แนะนำให้เจ้าของเปิด 2FA ทันที) |
| Passkeys / WebAuthn | ไม่อยู่ใน scope ตอนนี้ | ⏳ อนาคต |

---

## 8. API key

- รูปแบบ `dsk_<prefix>_<secret>`: prefix 10 ตัวใช้ค้นหา, secret 32 bytes เก็บเป็น SHA-256 (secret มี entropy สูงจึงไม่ต้องใช้ argon2) เปรียบเทียบแบบ constant time ✅ `internal/auth/apikey.go`
- แสดง token ครั้งเดียวตอนสร้าง และ response นั้นไม่ถูกเก็บใน idempotency store ✅ (`TestIdempotencyNeverStoresSecrets`)
- สิทธิ์จริง = `scopes ∩ สิทธิ์ปัจจุบันของผู้สร้าง`; แบรนด์ = `brand_ids ∩ แบรนด์ของผู้สร้าง`; ผู้สร้างถูกปิด/ลบ = key ใช้ไม่ได้ ✅ (`internal/workspace/middleware.go:47-63`)
- ใช้ได้เฉพาะ workspace ของตัวเอง (อื่นได้ 404), ใช้ endpoint ทีม/role/API key/บัญชีไม่ได้ (`session_required`) ✅ `TestAPIKeysAndAIAgentLimits`
- key แบบ AI agent ขอ `posts.approve`, `posts.publish`, `members.manage`, `roles.manage`, `api_keys.manage`, `workspace.delete`, `billing.manage` ไม่ได้ ✅ (`internal/workspace/apikeys.go:41`)
- วันหมดอายุเลือกได้ 1-3650 วัน, revoke มีผลทันที, `last_used_at` อัปเดตไม่เกินนาทีละครั้ง, rate limit 600 ครั้ง/นาที/key ✅
- แนะนำ (⏳ Phase 7): แจ้งเตือน key ที่ไม่ได้ใช้ 90 วัน, บังคับวันหมดอายุสำหรับ key แบบ AI agent

---

## 9. RBAC และ Brand isolation

- `rbac.Access` คำนวณครั้งเดียวต่อ request โดย `workspace.Resolve` และเป็นข้อมูลเดียวที่ handler ใช้ตัดสิน ✅
- สิทธิ์ 30 รายการและ role ระบบ 9 ตัว seed ใน migration และ Go catalog ต้องตรงกัน (`TestCatalogMatchesDatabase`) ✅
- **ห้ามมอบสิทธิ์ที่ไม่มี**: สร้าง/แก้ custom role, เชิญ, เปลี่ยน role สมาชิก, สร้าง API key ต้องผ่าน `Access.Covers` ✅ (`role_escalation`, `scope_escalation`)
- **แก้คนที่มีสิทธิ์มากกว่าไม่ได้**: เปลี่ยน/ลบสมาชิกที่ role มีสิทธิ์เกินผู้ทำ → 403 ✅
- **Last owner**: workspace ต้องมี owner active อย่างน้อย 1 คน; เปลี่ยน role/สถานะตัวเองไม่ได้ ✅
- **Brand-restricted member**: เห็นเฉพาะแบรนด์ที่กำหนด (อื่นได้ 404), สร้างแบรนด์/จัดการทีมไม่ได้, activity log ของแบรนด์อื่นถูกกรอง ✅
- **Super admin**: ไม่มีสิทธิ์เข้าถึงข้อมูล tenant โดยอัตโนมัติ (ARCHITECTURE ADR-012) ✅
- **Publishing ✅**: ตรวจความเป็นเจ้าของแบรนด์ซ้ำทันทีก่อนเรียก provider และ DB มี composite FK กันโพสต์ข้ามแบรนด์ (DATABASE_SCHEMA 5.7)

---

<a id="key-rotation"></a>
## 10. Secret management และ Key rotation

### 10.1 Secret ที่ระบบใช้

| Secret | ที่เก็บ | หมุนอย่างไร |
|---|---|---|
| `ENCRYPTION_KEYS` / `ENCRYPTION_ACTIVE_KEY` | env (`.env` สิทธิ์ 600) + สำเนาใน password manager | ขั้นตอน 10.2 |
| `POSTGRES_PASSWORD`, `DATABASE_URL`, `REDIS_PASSWORD`, `REDIS_URL` | env | เปลี่ยนใน DB/Redis แล้ว restart service (downtime สั้น) |
| `SMTP_PASSWORD`, `GOOGLE_CLIENT_SECRET`, `METRICS_TOKEN` | env | สร้างใหม่ที่ผู้ให้บริการ → อัปเดต env → restart |
| Social app secrets (Meta, X, TikTok, ...) | env | ตามหน้า developer ของแต่ละแพลตฟอร์ม |
| Token ของบัญชีโซเชียล, AI API key, webhook secret, OAuth signing key | DB แบบเข้ารหัส keyring | re-encrypt ตาม 10.2 / หมุนตามแพลตฟอร์ม |
| `BOOTSTRAP_PASSWORD` | env ชั่วคราว | ลบออกจาก `.env` หลังรัน bootstrap |

กติกา: `.env` ไม่ถูก commit (`.gitignore`), ห้ามส่ง secret ทางแชท/อีเมล, production ควรย้ายไป Docker secrets หรือ SOPS + age (ยังไม่มีในชุดติดตั้ง), backup ของ key แยกจาก backup ฐานข้อมูลเสมอ

### 10.2 ขั้นตอนหมุน encryption key (AES-256-GCM keyring)

กลไก: ciphertext รูปแบบ `<keyID>:<base64>` ถอดได้ด้วย key ใดก็ได้ที่ยังอยู่ใน `ENCRYPTION_KEYS` และเข้ารหัสใหม่ด้วย `ENCRYPTION_ACTIVE_KEY` เสมอ (`internal/platform/security/keyring.go`) ✅

1. สร้าง key ใหม่: `openssl rand -base64 32`
2. เพิ่มต่อท้าย ห้ามลบของเดิม: `ENCRYPTION_KEYS=v1:<เดิม>,v2:<ใหม่>` และตั้ง `ENCRYPTION_ACTIVE_KEY=v2`
3. บันทึก key ใหม่ลง password manager **ก่อน** deploy
4. Restart `api`, `worker`, `scheduler` (และ `mcp-server`) พร้อมกัน (config ตรวจว่า active key มีอยู่ใน ring ไม่งั้นไม่ start) ข้อมูลใหม่จะใช้ `v2` ข้อมูลเดิมยังอ่านได้
5. Re-encrypt ข้อมูลเดิม: รันคำสั่ง `docker compose run --rm api keys rotate` (✅) ซึ่งเข้ารหัสใหม่ทุกคอลัมน์ `_enc` และอีเมลใน outbox ที่ยังไม่ส่ง โดยรายงานจำนวนต่อคอลัมน์ (`internal/platform/rotate`, `TestEveryEncryptedColumnIsRotated`)
6. ตรวจว่าไม่มี ciphertext ขึ้นต้น `v1:` เหลือ (query ทุกคอลัมน์ `_enc` และ `outbox_events.payload->>'ciphertext'` ที่ยังไม่ processed)
7. รอให้พ้นรอบ backup ที่ยังอ้าง `v1` (30 วัน) แล้วจึงลบ `v1` ออกจาก `ENCRYPTION_KEYS` และ restart
8. บันทึกเหตุการณ์ใน CHANGELOG/บันทึกการดูแลระบบ (ไม่ใส่ค่า key)

กรณี key รั่ว: ทำขั้นตอน 1-6 ทันที แล้ว **หมุน secret ที่ถูกเข้ารหัสด้วย key นั้นที่ต้นทางด้วย** (ขอ token โซเชียลใหม่ = reconnect, หมุน AI API key, หมุน webhook secret, ให้ผู้ใช้ตั้ง 2FA ใหม่) เพราะผู้ที่ได้ key + backup DB สามารถถอดค่าเก่าได้

---

## 11. การเข้ารหัส token ที่เก็บ

| ข้อมูล | วิธีเก็บ | เหตุผล | สถานะ |
|---|---|---|---|
| รหัสผ่าน, recovery code | argon2id | ไม่ต้องถอดกลับ, entropy ต่ำ | ✅ |
| session token, reset token, invitation token, API key secret, OAuth code/refresh token | SHA-256 | entropy สูง ไม่ต้องถอดกลับ ค้นหาด้วย index ได้ | ✅ |
| TOTP secret, Google OAuth state (cookie), e-mail ใน outbox | AES-256-GCM keyring + AAD (`user:<id>:totp`, `oauth:google`, `outbox:email.send`) | ต้องถอดกลับ | ✅ |
| Social access/refresh token, page token, DPoP key, LINE channel secret | AES-256-GCM keyring + AAD `social_credential:<social_account_id>:<field>` | ต้องถอดกลับเพื่อเรียก API | ✅ `TestEveryEncryptedColumnIsRotated` |
| AI API key, CMS credential, webhook secret, OAuth signing key | keyring + AAD ผูก id แถว | ต้องถอดกลับ | ✅ (OAuth code/token ของ MCP เก็บเป็น hash) |

ข้อกำหนดเพิ่มเติม: ถอดรหัสเฉพาะใน worker ณ ตอนใช้ ไม่ส่ง token กลับไปยัง browser หรือ MCP client ในรูปใด ๆ, struct ที่ถือ token ใช้ชนิดที่ `String()`/`MarshalJSON` คืน `[REDACTED]`, และ disconnect บัญชีลบ ciphertext ทันที

---

## 12. Logging และ redaction

- logger: `log/slog` JSON พร้อม `service` และ `request_id` ✅
- **Redaction ตามชื่อ key**: attribute ที่ชื่อมีคำ `password`, `secret`, `token`, `authorization`, `cookie`, `api_key`, `apikey`, `recovery_code`, `otp`, `credential` (ไม่สนตัวพิมพ์) ถูกแทนด้วย `[REDACTED]` รวมถึงใน group ✅ `internal/platform/logging/logging.go:11`, `TestRedactsSensitiveAttributes`
- audit metadata ใช้รายการเดียวกัน ✅ `internal/audit/audit.go:33-37`
- access log ไม่บันทึก query string (อาจมี reset token/OAuth code) ✅
- error 500 ไม่ส่งรายละเอียดให้ client ✅
- ข้อจำกัด: redaction ตามชื่อ key ไม่จับ secret ที่อยู่ใน **value** ของ key ปกติ (เช่น error message ของ HTTP client ที่มี URL พร้อม `access_token=`) adapter จึงต้องไม่ใส่ URL ที่มี token ใน error; ยังไม่มี test ที่ scan log ของ integration test หา pattern token (`EAA`, `ya29.`, `dsk_`, `Bearer `)
- PII: บันทึก e-mail ใน audit ของการ login ล้มเหลวและการเชิญ (จำเป็นต่อการตรวจสอบ) เก็บตาม retention 365 วัน; ไม่ log เนื้อหาโพสต์ทั้งหมดในระดับ info

---
<a id="ssrf-protection"></a>
## 13. SSRF protection ✅

ทุกที่ที่ server ดึง URL ที่ผู้ใช้หรือบุคคลที่สามกำหนด ใช้ `internal/platform/safehttp` (link preview, URL import/RSS/CMS, CIMD ของ OAuth client, webhook ขาออก)

| กติกา | ค่า |
|---|---|
| ปลายทาง | ปฏิเสธ loopback, private, link-local, CGNAT, multicast, unspecified, ช่วง documentation/benchmark และ metadata ทั้ง IPv4/IPv6 รวมรูป IPv4-mapped, NAT64, 6to4 (`IsBlockedIP`) |
| DNS rebinding | ตรวจซ้ำตอน connect กับ IP ที่ใช้จริง (`TestDNSRebindingBlockedAtDial`) |
| Port | 80/443 (ยกเว้นผู้เรียกในโค้ดอนุญาต) ไม่รับ userinfo ใน URL |
| Redirect | สูงสุด 3 ครั้ง ตรวจใหม่ทุกครั้ง; credential ของ CMS ไม่ตาม redirect (`TestCMSCredentialsNeverFollowRedirects`) |
| ค่าเริ่มต้น | connect 5s, ทั้ง request 10s, body 2 MiB (ผู้เรียกกำหนดต่างได้) |
| ข้อยกเว้น | AI provider ภายในเครือข่าย เฉพาะ host ที่ผู้ติดตั้งระบุใน `AI_ALLOWED_PRIVATE_HOSTS` |

---

<a id="webhook-signature-verification"></a>
## 14. Webhook ✅

### 14.1 ขาเข้า (CMS → API) — `internal/integrations/webhook.go`, `verify.go`

- อ่าน raw body (จำกัดขนาด) แล้วตรวจ HMAC-SHA256 แบบ constant time, ตรวจอายุ timestamp, และ dedupe การส่งซ้ำ; endpoint มี rate limit (`TestInboundWebhookIsPublicAndRateLimited`)
- secret ต่อ integration/automation เก็บเข้ารหัสด้วย keyring แสดงครั้งเดียว และรองรับ 2 ค่าระหว่างหมุน
- ไม่เชื่อเนื้อหาใน body: ใช้ id ไปดึงข้อมูลจริงจาก CMS ด้วย credential ของ integration (`TestGhostWebhookFetchesFromCMS`)
- Ghost: header `X-Ghost-Signature` รูปแบบ `sha256=<hex>, t=<ms>` (ยืนยันจาก source code ของ Ghost ไม่ใช่เอกสารทางการ; webhook ที่ไม่มี secret ไม่รับ)
- แหล่งอื่น: `X-DS-Signature: t=<unix seconds>,v1=HMAC-SHA256(secret, t + "." + body)`

### 14.2 ขาออก (Event webhooks) — `internal/events`

ลงนาม `X-DS-Signature` แบบเดียวกัน, ส่งผ่าน SSRF guard, เก็บบันทึกการส่ง, หมุน secret ได้โดยลงนามทั้งค่าเก่าและใหม่ 24 ชั่วโมง และปิดตัวเองเมื่อส่งไม่สำเร็จต่อเนื่องหรือผู้สร้างหมดสิทธิ์

---

<a id="upload-validation"></a>
## 15. Upload validation ✅

| ขั้น | รายละเอียด |
|---|---|
| 1. ขอ upload | ตรวจ `media.manage`, แบรนด์, ชนิดใน allowlist และขนาด แล้วออก URL อัปโหลดที่ server กำหนด key เอง |
| 2. ตรวจชนิดจริง | magic bytes (`internal/media/detect.go`) ไม่เชื่อชื่อไฟล์หรือ `Content-Type`; ไม่ตรงกับที่ประกาศ = ปฏิเสธ/กักไว้ (`TestDetectMIME`, `TestMediaUploadProcessDuplicateAndQuarantine`) |
| 3. รูปภาพ | จำกัดจำนวน pixel และหน่วยความจำก่อน decode; ล้าง metadata ส่วนบุคคล (EXIF/GPS/XMP) ก่อนไฟล์ออกจากเครื่อง (`internal/media/README.md`) |
| 4. วิดีโอ | อ่านโครงสร้าง MP4/MOV; ล้างกล่อง metadata และ track ที่ไม่ใช่ภาพ/เสียง; ถ้าเปิด `VIDEO_TRANSCODING` จะแปลงด้วย FFmpeg (argument array ไม่ผ่าน shell, จำกัด protocol, เวลา และทรัพยากร) |
| 5. SVG / HTML / PDF | ไม่รับ |
| 6. ไวรัส | ไม่มีการสแกน (ยังไม่ได้ตัดสินใจ) |

| ชนิด | MIME ที่รับ | ขนาดสูงสุดเริ่มต้น |
|---|---|---|
| รูป | `image/jpeg`, `image/png`, `image/webp` | 20 MiB |
| GIF | `image/gif` | 15 MiB (ตามข้อจำกัด X ใน research) |
| วิดีโอ | `video/mp4`, `video/quicktime` | 1 GiB (ข้อจำกัดของแต่ละแพลตฟอร์มตรวจเพิ่มด้วย `validate_media`) |
| JSON body ของ API | `application/json` | 1 MiB ✅ |

---

## 16. Dependency และ supply chain

| การควบคุม | รายละเอียด | สถานะ |
|---|---|---|
| `govulncheck` | รันใน CI ทุก push/PR (`go run golang.org/x/vuln/cmd/govulncheck@latest ./...`) และ `make vuln` | ✅ `.github/workflows/ci.yml` |
| `npm audit` | `npm audit --audit-level=high --omit=dev` ใน CI ของ web | ✅ |
| Dependabot | gomod, npm (`/apps/web`), github-actions, docker รายสัปดาห์ | ✅ `.github/dependabot.yml` |
| golangci-lint + gosec | lint ใน CI รวม `gosec`, `bodyclose`, `noctx`, `errorlint`, `rowserrcheck`, `sqlclosecheck` | ✅ `.golangci.yml` |
| sqlc diff | generated code ตรงกับ query | ✅ CI |
| Lockfile | `go.sum`, `apps/web/package-lock.json`; CI ใช้ `npm ci` | ✅ |
| Image | `golang:1.27-alpine` build → `gcr.io/distroless/static-debian12:nonroot`, container `read_only`, `no-new-privileges` | ✅ `Dockerfile`, `docker-compose.yml` |
| Trivy image scan | scan image ที่ build ใน CI (fail ที่ HIGH/CRITICAL ที่มี fix) และ scan config (`trivy config`) | ⏳ Phase 7 |
| Pin GitHub Actions | pin ด้วย commit SHA แทน tag | ⏳ Phase 7 (ตอนนี้ใช้ tag `@v5`, `@v6`, `@v9`) |
| SBOM | สร้าง SBOM (Syft/Trivy) แนบกับ release | ⏳ Phase 7 |

---

## 17. Backup และ Recovery

- PostgreSQL: `pg_dump -Fc` รายวัน + ก่อน deploy เก็บใน S3 bucket แยก (SSE, versioning) 30 วัน; ทดสอบ restore รายเดือน รายละเอียดใน [DEPLOYMENT.md](DEPLOYMENT.md) และ [DATABASE_SCHEMA.md หัวข้อ 10](DATABASE_SCHEMA.md#10-backup-และ-restore) — มี `scripts/ops/backup.sh`; การตั้งเวลารัน การเข้ารหัสไฟล์ และการซ้อมกู้เป็นหน้าที่ผู้ติดตั้ง (ดู R6)
- `ENCRYPTION_KEYS` และ `.env`: เก็บใน password manager แยกจาก backup DB เสมอ (backup ที่ไม่มี key = ข้อมูลที่เข้ารหัสกู้ไม่ได้; backup ที่มี key อยู่ด้วยกัน = รั่วทั้งชุดถ้า bucket รั่ว)
- Redis ไม่ต้อง backup: งานกู้จาก outbox ได้ ✅ (`TestRelaySurvivesRedisOutage`, `TestRequeueLostTasksAndIdempotentProcessing`, `scripts/smoke/recovery.sh`)
- หลังกู้คืน: ระบบหยุดการเผยแพร่ทั้งหมดไว้ก่อน (`TestRestorePausesAllPublishing`) ให้ตรวจงานที่ค้างก่อนปล่อยคิว และหมุน session ถ้าสงสัยว่า backup รั่ว

---

## 18. Incident response checklist

**ประเมินและควบคุม (ชั่วโมงแรก)**

- [ ] บันทึกเวลาเริ่ม (Asia/Bangkok และ UTC), ผู้รายงาน, อาการ
- [ ] ถ้าเกี่ยวกับการโพสต์: **Emergency Stop** (หน้า Queue หรือ `POST /queue/pause` แบบ emergency; ถ้าเข้า UI ไม่ได้ให้ `docker compose stop worker scheduler`) ✅
- [ ] ถ้าสงสัยบัญชีถูกเจาะ: ปิดบัญชีผู้ใช้ (`status=disabled`), revoke session ทั้งหมด, revoke API key/OAuth grant ที่เกี่ยวข้อง
- [ ] ถ้าสงสัย secret รั่ว: หมุนตามหัวข้อ 10 (DB password, Redis, SMTP, Google secret, `ENCRYPTION_KEYS`) และ reconnect บัญชีโซเชียล (ยกเลิกสิทธิ์แอปในหน้า Meta/X/Google ของบัญชีนั้น)
- [ ] ถ้าโพสต์ผิดแบรนด์/ข้อมูลผิด: ลบหรือแก้บนแพลตฟอร์มด้วยมือ (LINE broadcast ลบไม่ได้: ส่งข้อความแก้ไข) และหยุด automation ที่เกี่ยวข้อง

**เก็บหลักฐาน**

- [ ] export `audit_logs` ช่วงเวลาที่เกี่ยวข้อง (`GET /api/v1/workspaces/{id}/audit-logs`), log ของ container (`docker compose logs --since`), Caddy access log
- [ ] snapshot ฐานข้อมูล (`pg_dump`) ก่อนแก้ข้อมูล
- [ ] ห้ามลบ log ระหว่างสอบสวน (เลื่อน retention ถ้าจำเป็น)

**กู้คืนและสื่อสาร**

- [ ] แก้ต้นเหตุ, deploy, ตรวจ `/readyz`, เริ่ม worker/scheduler ใหม่, ตรวจ outbox/publishing ที่ค้าง (reconcile ก่อนส่งใหม่)
- [ ] แจ้งเจ้าของ/สมาชิกทีมที่ได้รับผล; ถ้าข้อมูลส่วนบุคคลรั่ว ประเมินหน้าที่แจ้งตาม PDPA (สำนักงานคณะกรรมการคุ้มครองข้อมูลส่วนบุคคลภายใน 72 ชั่วโมงเมื่อมีความเสี่ยง) ⏳ ให้เจ้าของยืนยันขั้นตอนทางกฎหมาย
- [ ] เขียน post-mortem (สาเหตุ, ไทม์ไลน์, การแก้, สิ่งที่ป้องกันในอนาคต) และเพิ่ม test ที่จับปัญหานี้

---

## 19. Vulnerability disclosure

- ช่องทางรายงาน: [แจ้งแบบส่วนตัวบน GitHub](https://github.com/kittithon-p/dream-social/security/advisories/new) เห็นเฉพาะผู้ดูแลโปรเจกต์ (เปิดใช้แล้ว)
- แนะนำให้เพิ่ม `/.well-known/security.txt` (RFC 9116) ที่ web พร้อม `Contact`, `Expires`, `Preferred-Languages: th, en` ⏳ Phase 7
- นโยบาย: ตอบรับภายใน 3 วันทำการ, ไม่ดำเนินคดีกับผู้รายงานโดยสุจริตที่ไม่เข้าถึงข้อมูลเกินจำเป็น, ห้ามทดสอบโดยโพสต์ลงบัญชีโซเชียลจริงของแบรนด์

---
## 20. Security test list

| # | Test | ระดับ | สถานะ |
|---|---|---|---|
| S1 | login ผิด/ไม่มีผู้ใช้ได้ error เดียวกัน, rate limit 429 + `Retry-After`, audit login_failed | API integration | ✅ `TestLoginSessionLogout`, `TestLoginRateLimit` |
| S2 | session token ไม่ถูกเก็บแบบ plaintext; logout ใช้ไม่ได้ทันที | API integration | ✅ `TestLoginSessionLogout` |
| S3 | CSRF ขาด/ผิด → 403 `csrf_failed`; Origin ต่างประเทศ → 403 `origin_mismatch` | API integration | ✅ `TestCSRFAndOriginProtection` |
| S4 | 2FA: code ผิด, replay step เดิม, recovery code ใช้ซ้ำ, TOTP secret เข้ารหัส | API integration + unit | ✅ `TestTwoFactorFlow`, `TestVerifyTOTPSkewAndStep`, `TestTOTPRFC6238Vectors` |
| S5 | reset password: token ใช้ครั้งเดียว, revoke ทุก session, forgot ไม่บอกว่ามีบัญชี | API integration | ✅ `TestPasswordResetFlow` |
| S6 | เปลี่ยนรหัสผ่าน revoke session อื่น, revoke-others | API integration | ✅ `TestSessionsDeviceManagement` |
| S7 | tenant isolation (404 ข้าม workspace, id ของ workspace อื่นใต้ workspace ตัวเอง) | API integration | ✅ `TestTenantIsolation` |
| S8 | brand-restricted member เห็นเฉพาะแบรนด์ตัวเอง, viewer เขียนไม่ได้ | API integration | ✅ `TestRBACAndBrandScopedMembers` |
| S9 | privilege escalation: เชิญ role สูงกว่า, ลบ owner, ลด role ตัวเอง, แก้ system role | API integration | ✅ `TestPrivilegeEscalationBlocked`, `TestCoversPreventsEscalation` |
| S10 | API key: AI agent ขอ approve ไม่ได้, scope จำกัด, ข้าม workspace ไม่ได้, ใช้ endpoint บัญชี/ทีมไม่ได้, revoke ทันที, secret เก็บเป็น hash | API integration | ✅ `TestAPIKeysAndAIAgentLimits`, `TestAIAgentCannotApproveOrPublish` |
| S11 | สมาชิกที่ถูก suspend เข้าไม่ได้ทันที | API integration | ✅ `TestSuspendedMemberLosesAccess` |
| S12 | idempotency ไม่เก็บ secret (API key token) และไม่ replay | API integration | ✅ `TestIdempotencyNeverStoresSecrets` |
| S13 | log redaction ของ password/token/Authorization | unit | ✅ `TestRedactsSensitiveAttributes` |
| S14 | error 500 ไม่รั่วรายละเอียด | unit | ✅ `TestWriteErrorHidesInternalErrors` |
| S15 | X-Forwarded-For ปลอมไม่ได้เมื่อ peer ไม่ trusted | unit | ✅ `TestClientIPFrom` |
| S16 | production config ปฏิเสธ cookie ไม่ secure / http / mail memory; keyring ผิดรูปแบบ | unit | ✅ `TestLoadRejectsInsecureProduction`, `TestLoadRejectsBadKeyring` |
| S17 | keyring: ciphertext ย้ายแถว (AAD ต่าง) / ถูกแก้ → ถอดไม่ได้, rotation อ่าน key เก่าได้ | unit | ✅ `TestKeyringRotationAndAAD` |
| S18 | JSON strict (unknown field, trailing data, empty) | unit | ✅ `TestDecodeJSONRejectsUnknownFieldsAndTrailingData` |
| S19 | outbox e-mail ไม่มีอีเมลผู้รับแบบ plaintext ในฐานข้อมูล | API integration | ✅ ตรวจใน helper `lastEmail` ที่ใช้ใน `TestPasswordResetFlow` และการเชิญ |
| S20 | website URL `javascript:` ถูกปฏิเสธ | API integration | ✅ `TestBrandCRUDAndValidation` |
| S21 | Google OAuth: `SafeRedirect` กัน open redirect (`//evil.com`, `/\evil.com`), state ผิด/หมดอายุ, nonce ไม่ตรง | unit | ✅ `TestSafeRedirectNeverLeavesTheSite` (state/nonce ของ Google ยังไม่มี test เฉพาะ) |
| S22 | SSRF guard (loopback, private, metadata, IPv6, redirect ไป private, DNS rebinding) | unit + integration | ✅ `TestIsBlockedIP`, `TestRedirectToPrivateBlocked`, `TestDNSRebindingBlockedAtDial` |
| S23 | Ghost signature: ถูกต้อง, body เปลี่ยน, timestamp เก่า > 5 นาที, ไม่มี header, ส่งซ้ำ → dedupe | unit | ✅ `TestGhostWebhookFetchesFromCMS` และ test ลายเซ็นใน `internal/integrations` |
| S24 | upload: magic bytes ไม่ตรงนามสกุล, ไฟล์ใหญ่เกิน, รูป 100 MP, SVG ถูกปฏิเสธ, EXIF ถูกตัด | integration | ✅ `TestDetectMIME`, `TestMediaUploadProcessDuplicateAndQuarantine` |
| S25 | Mock provider เลือกไม่ได้เมื่อ `APP_ENV=production`; real provider ไม่โพสต์เมื่อ `ALLOW_REAL_PUBLISHING=false` | unit | ✅ `TestRegistryRejectsMockWhenNotAllowed`, `TestRealPublishingDisabledGuard` |
| S26 | โพสต์ข้ามแบรนด์: DB ปฏิเสธ `post_targets` ที่บัญชีต่างแบรนด์ (composite FK) และ worker re-check | integration | ✅ `TestScenario10CrossBrand` |
| S27 | MCP: aud ผิด, scope step-up, AI self-approval, confirmation token mismatch/expired/reuse, refresh token reuse | integration | ✅ `TestAudienceMismatchRejected`, `TestConfirmationStaleAfterEdit`, `TestRefreshRotationAndReuse`, `TestCodeReuseRevokesFamily` |
| S28 | social token ไม่ปรากฏใน log/audit/publishing_logs (scan pattern) | integration | 🧪 `TestCredentialNeverPrintsSecrets` (ยังไม่มีการ scan log ทั้งระบบ) |
| S29 | govulncheck / npm audit / Trivy ไม่มี HIGH/CRITICAL ที่แก้ได้ | CI | ✅ govulncheck, npm audit / ⏳ Trivy |
| S30 | Security headers ของ API (`nosniff`, request id) | API integration | ✅ `TestHealthAndOpenAPI` (ตรวจ `X-Content-Type-Options` และ `X-Request-ID`) |

---

## 21. กฎการทดสอบและการโพสต์จริง

1. **ห้ามใช้ production credential ใน automated test** ✅ บังคับด้วย `testdb.New` (ยอมเฉพาะ loopback), key/password ใน test เป็นค่าสมมติ, `MAIL_DRIVER=memory` สำหรับ test และถูกปฏิเสธใน production
2. **ห้ามโพสต์จริงระหว่าง development และ testing โดยไม่ได้รับอนุญาต** (MASTER_PROMPT §14, กฎข้อ 18):
   - ✅ Mock provider เปิดโดยค่าเริ่มต้นเมื่อไม่ใช่ production (production ปฏิเสธ) และ automated test ใช้ mock หรือ stub ภายในเครื่องเท่านั้น
   - ✅ `ALLOW_REAL_PUBLISHING=false` เป็นค่าเริ่มต้นทุก environment real adapter ตอบ `real_publishing_disabled` ก่อนเรียกเครือข่าย ต้องตั้ง `true` แยกต่อ environment อย่างตั้งใจ
   - ✅ แต่ละบัญชีที่เชื่อมต่อเริ่มที่ `publish_mode=validate_only` (ทำได้แค่ตรวจ token/validate/สร้าง container แบบไม่ publish) การเปลี่ยนเป็น `live` ต้องทำโดย คนที่มีสิทธิ์ `social_accounts.manage` (ไม่ใช่ API key) พร้อม `confirm_live=true` และบันทึก audit
   - คำแนะนำ "test mode" ต่อแพลตฟอร์ม (จาก research 2026-12-21): Facebook ใช้ unpublished post หรือ Page ทดสอบ; Instagram/Threads ไม่มี sandbox ให้สร้าง container แล้วไม่เรียก publish (container หมดอายุใน 24 ชม.) หรือ Threads ghost post; X ไม่มี sandbox (ทุกโพสต์คิดเงิน) ใช้บัญชีทดสอบที่ protected; TikTok แอปที่ยังไม่ผ่าน audit โพสต์ได้แค่ `SELF_ONLY`; YouTube ตั้ง `privacyStatus=private` เสมอ (ค่าเริ่มต้นคือ public); LinkedIn ไม่มี sandbox แบบ private; Pinterest ใช้ sandbox API; LINE ใช้ `validate` endpoint และ OA ทดสอบที่มีเพื่อนเฉพาะทีม; Mastodon ใช้ `visibility=private`/`direct`; Bluesky ทุกโพสต์เป็นสาธารณะ ใช้บัญชีทดสอบแยก
   - ก่อนโพสต์จริงครั้งแรกต่อแพลตฟอร์ม ต้องได้รับอนุญาตจากเจ้าของเป็นลายลักษณ์อักษร (บันทึกใน PROGRESS.md) และใช้บัญชีทดสอบก่อนบัญชีแบรนด์
3. ห้ามเปิดบริการที่เสียเงิน (X API credits, AI API) ใน test อัตโนมัติ; test ของ AI ใช้ fake provider ที่คืนข้อความคงที่
4. `scripts/smoke/recovery.sh` ปฏิเสธการรันเมื่อ `DATABASE_URL` ไม่ใช่ local และ flush Redis ของ container ที่ระบุเท่านั้น ✅

---

## 22. ความเสี่ยงที่ยอมรับ (ตั้งใจไว้ ผู้ติดตั้งควรรู้)

| # | ความเสี่ยง | ผลกระทบ | สิ่งที่ช่วยลด / สิ่งที่ผู้ติดตั้งทำได้ |
|---|---|---|---|
| R1 | Rate limit ต้องพึ่ง Redis: ถ้า Redis ล่มจะ **ปล่อยผ่าน** (fail-open, ADR-020) | ช่วงนั้นไม่มีการจำกัดการเดารหัสผ่านและการเรียก API | alert เมื่อ Redis ล่ม (`infrastructure/monitoring/alerts.yml`), 2FA |
| R2 | `confirmation_token` ของ MCP พิสูจน์ว่ามีการ preview (dry run) เท่านั้น **ไม่ได้พิสูจน์ว่าคนเห็นชอบ** | agent ที่มีสิทธิ์ publish สามารถ dry run แล้วยืนยันเองได้ | ค่าเริ่มต้นไม่ให้ AI มี `posts.approve`/`posts.publish`; ให้สิทธิ์ publish เฉพาะ client ที่ไว้ใจ และใช้ approval โดยคน |
| R3 | ข้อความจากภายนอก (บทความ, RSS, ชีต, เว็บ) ชักจูง AI ได้ (prompt injection) การห่อเป็น "ข้อมูล" และไม่ใส่คำสั่งใน tool ลดความเสี่ยงแต่ไม่กำจัด | ร่างผิด หรือ agent เรียก tool เกินเจตนา | สิทธิ์จำกัดตามข้อ R2, ตรวจก่อนอนุมัติ, audit |
| R4 | การติดตั้งที่ใช้แอปแพลตฟอร์มร่วมกันและเปิด `ALLOW_SIGNUP=true` ให้คนแปลกหน้าเชื่อมบัญชีผ่านแอปของผู้ติดตั้ง | การใช้ผิดของคนหนึ่งอาจทำให้แอปถูกจำกัดหรือปิดสำหรับทุกคน; โควตา/ค่าใช้จ่ายใช้ร่วมกัน | ค่าเริ่มต้นปิดสมัคร; ถ้าเปิดให้ใช้ plans จำกัดโควตา และดูข้อกำหนดของแต่ละแพลตฟอร์ม |
| R5 | ลิงก์ไฟล์สื่อแบบเซ็นลายเซ็น (`MEDIA_URL_TTL` ค่าเริ่มต้น 6 ชั่วโมง) ใครได้ลิงก์ไปก็เปิดได้จนหมดอายุ | รูป/วิดีโอที่ยังไม่เผยแพร่อาจถูกเห็น | ลด TTL (ต้องนานพอให้แพลตฟอร์มดึงไฟล์ได้), อย่าส่งต่อลิงก์ |
| R6 | ไฟล์ backup ฐานข้อมูล (`scripts/ops/backup.sh`) **ไม่ได้เข้ารหัสที่ตัวไฟล์** (ตอนอัปโหลด S3 ใช้ SSE เท่านั้น) | ใครได้ไฟล์ไปเห็นข้อมูลทั้งหมด ยกเว้นคอลัมน์ที่เข้ารหัส keyring | เก็บในที่จำกัดสิทธิ์ เข้ารหัสดิสก์หรือครอบด้วย age/gpg และเก็บ `ENCRYPTION_KEYS` แยก |
| R7 | ข้อมูลตำแหน่งในวิดีโอเมื่อไม่แปลงไฟล์ (`VIDEO_TRANSCODING=false`): ระบบล้าง metadata และ track ที่ไม่ใช่ภาพ/เสียง (MP4/MOV) โดยไม่เข้ารหัสใหม่ แต่ข้อมูลที่ฝังอยู่ในตัว stream ภาพ/เสียงเองไม่ถูกล้าง (`internal/media/README.md`) | ตำแหน่งถ่ายอาจติดไปกับไฟล์ที่เผยแพร่ | ปิดการบันทึกตำแหน่งในกล้อง หรือเปิด `VIDEO_TRANSCODING` |

---

## 23. ข้อสังเกตจากการตรวจโค้ด

| # | เรื่อง | สถานะ (2026-12-22) |
|---|---|---|
| F1 | IP ของผู้ใช้เมื่ออยู่หลัง Cloudflare | ✅ Caddyfile ตั้ง `trusted_proxies` และ `client_ip_headers` แล้ว (ต้องทดสอบหลัง deploy จริง) |
| F2 | Rate limiter fail-open | ยอมรับ ดู R1 |
| F3 | `METRICS_TOKEN` ว่าง = `/metrics` เปิดในเครือข่ายภายใน (Caddy บล็อกจากภายนอก) | ยังเปิดอยู่ ความเสี่ยงต่ำ |
| F4 | `SafeRedirect` ไม่มี test | ✅ `TestSafeRedirectNeverLeavesTheSite` |
| F5 | การลบสมาชิกไม่ตรวจขอบเขตแบรนด์ | ✅ ตรวจ `!a.AllBrands` แล้ว (`internal/workspace/team.go`) |
