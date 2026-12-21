# SECURITY — ความปลอดภัยของ Dream Social

> ปรับปรุงล่าสุด 2026-12-21 (Asia/Bangkok) · ผู้รับผิดชอบ: Security Engineer (doc-arch)
> ขอบเขต: threat model, การควบคุมตาม MASTER_PROMPT §14, รายละเอียดกลไกที่ทำแล้ว และแบบของกลไกที่ยังไม่ทำ
> เอกสารที่เกี่ยวข้อง: [ARCHITECTURE.md](ARCHITECTURE.md) · [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md) · [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md) · [TEST_PLAN.md](TEST_PLAN.md) · [DEPLOYMENT.md](DEPLOYMENT.md)

| สัญลักษณ์ | ความหมาย |
|---|---|
| ✅ Implemented (Phase 1) | มีโค้ดและ test (อ้างอิงไฟล์:บรรทัด ณ 2026-12-21) |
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
22. [ข้อสังเกตจากการตรวจโค้ด (2026-12-21)](#22-ข้อสังเกตจากการตรวจโค้ด-2026-12-21)

---

## 1. ทรัพย์สินและผู้คุกคาม

| ทรัพย์สิน | ทำไมสำคัญ | ที่เก็บ |
|---|---|---|
| Token ของบัญชีโซเชียล (Page token, refresh token, LINE channel secret) | ใครได้ไปโพสต์ในนามแบรนด์ได้ | `social_credentials` (⏳ เข้ารหัส keyring) |
| Session / API key / OAuth token ของ MCP | สวมรอยผู้ใช้หรือ AI agent | `sessions.token_hash`, `api_keys.secret_hash` (✅ SHA-256), `oauth_*` (⏳) |
| `ENCRYPTION_KEYS` | ถอดรหัสทุกอย่างที่เข้ารหัสไว้ | env / secret store นอก DB |
| ความถูกต้องของโพสต์ (ข่าวรับสมัคร TCAS) | ข้อมูลผิดทำร้ายนักเรียนและชื่อเสียงแบรนด์ | `posts`, `post_versions`, approval |
| การแยกแบรนด์ (SunnyBooks ↔ Green4Living) | โพสต์ผิดแบรนด์คือเหตุการณ์ร้ายแรงทางธุรกิจ (§6.2) | `brand_id` + composite FK + RBAC |
| ข้อมูลส่วนบุคคลของทีม (อีเมล, IP, user agent) | PDPA | `users`, `sessions`, `audit_logs` |
| งบประมาณ (X API credits, AI budget, LINE ข้อความตามผู้รับ) | การใช้ผิดทำให้เสียเงินจริง | `api_usage`, `ai_usage` (⏳) |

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
| B2 | MCP client → MCP server (OAuth bearer) | ⏳ Phase 4 |
| B3 | Worker → Social platform APIs | ⏳ Phase 2 (mock) / 3 |
| B4 | Webhook เข้า (CMS → API) | ⏳ Phase 4 |
| B5 | URL import / CIMD fetch / outbound webhook (Server → URL ใด ๆ) | ⏳ Phase 2/4 |
| B6 | Upload (Browser → S3 presigned → media-worker) | ⏳ Phase 2 |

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
| E | XSS ใน dashboard ทำให้ขโมย CSRF token/ทำ action แทน | API ตอบเฉพาะ JSON + CSP `default-src 'none'` + `nosniff`; web ใช้ React escape อัตโนมัติ, ห้าม `dangerouslySetInnerHTML` กับข้อมูลผู้ใช้/CMS, CSP ของ web (nonce) | ✅ API headers / ⏳ CSP ของ web (ทีม web) |

### B2 MCP client → MCP server (⏳ Phase 4)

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

### B3 Worker → Social APIs (⏳ Phase 2/3)

| STRIDE | ภัยคุกคาม | การควบคุม |
|---|---|---|
| S | DNS/TLS ปลอมระหว่างทาง | HTTPS + ตรวจ certificate ปกติ (ไม่มี `InsecureSkipVerify`), base URL ของแต่ละ provider เป็นค่าคงที่ในโค้ด (ไม่รับจากผู้ใช้ ยกเว้น Mastodon/Bluesky instance ที่ผ่าน SSRF guard) |
| T | โพสต์ผิดแบรนด์/โพสต์หลังถูกยกเลิก | re-check ownership, สถานะ, การหยุดคิว, version ที่อนุมัติ ทันทีก่อนเรียก provider ภายใต้ lease lock |
| R | โพสต์ซ้ำแล้วไม่รู้ว่าเกิดจากอะไร | `publishing_attempts` write-ahead + `publishing_logs` + request hash |
| I | token รั่วใน log/error | redact header `Authorization`, ไม่ log URL ที่มี `access_token` ใน query (Meta บาง endpoint), error message ผ่าน redaction ก่อนเก็บ |
| D | rate limit/quota ของแพลตฟอร์มหมด, ค่าใช้จ่าย X พุ่ง | อ่าน header usage, `rate_limited_until`, quota guard ก่อน publish, `api_usage` + budget alert |
| E | ใช้ token ของบัญชีหนึ่งกับอีกบัญชี | credential ผูก `social_account_id` และ AAD ผูก id ของบัญชี (ciphertext ย้ายแถวแล้วถอดไม่ได้) |

### B4 Webhook เข้า (⏳ Phase 4)

| STRIDE | ภัยคุกคาม | การควบคุม |
|---|---|---|
| S | webhook ปลอม | HMAC-SHA256 ด้วย secret ต่อ integration, เปรียบเทียบแบบ constant time |
| T | replay webhook เก่า | timestamp tolerance 5 นาที + dedupe `webhook_deliveries (integration_id, dedupe_key)` |
| R | ไม่รู้ว่า webhook ไหนสร้างโพสต์ | `webhook_deliveries` + `automation_runs` เชื่อมกับโพสต์ที่สร้าง |
| I | webhook body มีข้อมูลที่ไม่ควรเก็บ | เก็บเฉพาะ payload ที่จำเป็น, ลบหลัง 30 วัน |
| D | flood webhook | rate limit ต่อ integration, body ≤ 1 MiB, ตอบ 200 เร็วแล้วทำงานใน worker |
| E | webhook ของแบรนด์ A สร้างโพสต์ในแบรนด์ B | integration ผูกแบรนด์เดียว ไม่เชื่อ brand ใน payload; ดึงบทความจาก CMS ด้วย credential ของ integration นั้นเท่านั้น |

### B5 URL import / outbound fetch (⏳ Phase 2/4)

| STRIDE | ภัยคุกคาม | การควบคุม |
|---|---|---|
| S/E | SSRF ไป metadata service (`169.254.169.254`), Redis, PostgreSQL, Docker network | SSRF guard ในหัวข้อ 13 |
| T | DNS rebinding | ตรวจ IP ตอน connect จริง (custom dialer) ไม่ใช่แค่ตอน resolve |
| D | ไฟล์ใหญ่/ช้า/zip bomb | จำกัดขนาด, เวลา, จำนวน redirect, decompression |
| I | ส่ง credential ไปโดเมนอื่นตอน redirect | ไม่ส่ง header auth เมื่อ redirect ข้าม host |

### B6 Uploads (⏳ Phase 2)

| STRIDE | ภัยคุกคาม | การควบคุม |
|---|---|---|
| S | ไฟล์ปลอมนามสกุล | ตรวจ magic bytes ฝั่ง worker ไม่เชื่อ `Content-Type` จาก client |
| T | อัปโหลดทับไฟล์ของคนอื่น | presigned PUT ผูก object key ที่ server สร้าง (UUID) + `Content-Length`/`Content-Type` ที่เซ็นไว้ อายุ 15 นาที |
| I | EXIF มีตำแหน่ง GPS | re-encode รูปและตัด metadata |
| D | วิดีโอใหญ่มาก / FFmpeg ค้าง | จำกัดขนาดต่อชนิด, timeout และ resource limit ของ media-worker |
| E | ช่องโหว่ของ decoder (ImageTragick, FFmpeg CVE) | ไม่ใช้ ImageMagick, FFmpeg รันใน container แยกที่ไม่มี credential DB, `-protocol_whitelist file,pipe`, อัปเดต image สม่ำเสมอ, Trivy scan |

---

## 4. การควบคุมตาม MASTER_PROMPT §14

| §14 | การควบคุม | สถานะ | หลักฐาน / ไฟล์ |
|---|---|---|---|
| Encrypt Social Access Token at Rest | AES-256-GCM keyring + AAD ต่อแถว ใช้แล้วกับ TOTP secret, OAuth state, e-mail ใน outbox; `social_credentials` ใช้กลไกเดียวกัน | ✅ กลไก / ⏳ ตาราง Phase 2-3 | `internal/platform/security/keyring.go:16-80`, `TestKeyringRotationAndAAD`, `TestTwoFactorFlow` ตรวจว่า TOTP เก็บเป็น `v1:` ciphertext |
| ใช้ Secret Management | secret มาจาก env (`.env` ที่ไม่ commit, `env_file` ใน compose) ตรวจครบตอน start; production ควรใช้ secret store (เช่น Docker secrets / SOPS) | ✅ env / ⏳ secret store Phase 7 | `internal/config/config.go:79-165`, `.env.example` |
| ห้าม Hardcode Credentials | ไม่มี credential ในโค้ด; compose บังคับ `POSTGRES_PASSWORD`, `REDIS_PASSWORD` ด้วย `${VAR:?}`; test ใช้ key ทดสอบที่สร้างในโค้ดเท่านั้น | ✅ | `docker-compose.yml`, `internal/server/helpers_test.go:45` |
| ห้ามบันทึก Token ลง Log | slog redaction ตามชื่อ key, access log ไม่ log query string, audit metadata redact | ✅ | `internal/platform/logging/logging.go:11-44`, `TestRedactsSensitiveAttributes`, `internal/platform/httpx/middleware.go:117` |
| HTTPS | Cloudflare (Full strict) → Caddy TLS อัตโนมัติ, HSTS ทั้งที่ Caddy และ API (production), config ปฏิเสธ `APP_URL` ที่ไม่ใช่ https ใน production | ✅ | `infrastructure/deployment/Caddyfile`, `config.go:153-163`, `TestLoadRejectsInsecureProduction` |
| Secure Cookies | `HttpOnly` (session), `Secure` (บังคับใน production), `SameSite=Lax`, cookie OAuth state จำกัด path | ✅ | `internal/auth/service.go:106-121`, `internal/auth/google.go:127` |
| CSRF Protection | HMAC(session token) + header + Origin check | ✅ | `internal/auth/service.go:100,148-175`, `TestCSRFAndOriginProtection` |
| XSS Protection | API: JSON เท่านั้น + CSP `default-src 'none'; frame-ancestors 'none'` + `X-Content-Type-Options: nosniff` + `X-Frame-Options: DENY`; web: React escape, CSP | ✅ API / ⏳ web CSP | `internal/platform/httpx/middleware.go:152-166` |
| SQL Injection Prevention | ทุก query ผ่าน sqlc (parameterized) ไม่มี string concatenation ของ SQL ยกเว้น `CREATE DATABASE` ใน test helper ที่ใช้ชื่อสุ่มเอง | ✅ | `db/queries/*.sql`, `internal/store/*` |
| SSRF Protection สำหรับ URL Import | guard ตามหัวข้อ 13 (website URL ตอนนี้แค่บันทึก ไม่ถูก fetch) | ⏳ Phase 2/4 | - |
| Rate Limiting | login, MFA, forgot/reset, reauth, register, invitation, API key (600/นาที/key) แบบ Redis fixed window fail-open | ✅ | `internal/auth/service.go:47-57`, `TestLoginRateLimit`, `TestRedisLimiter` |
| Webhook Signature Verification | HMAC-SHA256 + timestamp tolerance + dedupe | ⏳ Phase 4 | หัวข้อ 14 |
| File Type Validation | magic bytes + ffprobe + re-encode | ⏳ Phase 2 | หัวข้อ 15 |
| Upload Size Limits | JSON body 1 MiB ✅; ไฟล์สื่อตามตารางหัวข้อ 15 ⏳ | ✅ / ⏳ | `httpx.MaxBodyBytes` |
| Tenant Isolation | workspace Resolve + brand access + composite FK + 404 | ✅ | `internal/workspace/middleware.go:38`, `TestTenantIsolation` |
| Least Privilege | 30 permission แยกละเอียด, 9 system role, custom role ที่มอบได้ไม่เกินสิทธิ์ตัวเอง, API key = scopes ∩ ผู้สร้าง, AI agent ห้าม approve/publish, super admin ไม่มีสิทธิ์ tenant, container `read_only` + `no-new-privileges` + distroless nonroot | ✅ | `internal/rbac/*`, `internal/workspace/apikeys.go:41`, `docker-compose.yml`, `Dockerfile` |
| Audit Trail | `audit_logs` ในทุกการเปลี่ยนแปลง + login ล้มเหลว + การรีเซ็ต/2FA, เก็บ 365 วัน | ✅ | `internal/audit/audit.go`, `TestBrandCRUDAndValidation` (ตรวจจำนวน audit) |
| Token Rotation | session หมุนหลัง MFA; reset password revoke ทุก session; เปลี่ยนรหัสผ่าน revoke session อื่น; keyring rotation; (⏳) social refresh token rotation ภายใต้ lock, OAuth refresh token rotation + reuse detection | ✅ / ⏳ | `TestPasswordResetFlow`, `TestSessionsDeviceManagement` |
| Backup and Recovery | pg_dump รายวัน + key backup แยก, outbox กู้คิวเมื่อ Redis/worker ล่ม | ✅ กู้คิว / ⏳ backup อัตโนมัติ Phase 7 | `scripts/smoke/recovery.sh` (ผ่าน 2026-12-21), [DEPLOYMENT.md](DEPLOYMENT.md) |
| Dependency Scanning | `govulncheck` และ `npm audit --audit-level=high` ใน CI, Dependabot (gomod, npm, actions, docker) | ✅ / ⏳ Trivy | `.github/workflows/ci.yml`, `.github/dependabot.yml` |
| ห้ามใช้ Production Credentials ใน Automated Tests | test DB ต้องเป็น loopback เท่านั้น, test ใช้ key/password สมมติ, `MAIL_DRIVER=memory` ห้ามใน production | ✅ | `internal/testutil/testdb/testdb.go:32`, `config.go:160` |
| ห้ามเผยแพร่โพสต์จริงระหว่าง Dev/Test | Mock provider เป็นค่าเริ่มต้น, `ALLOW_REAL_PUBLISHING=false`, `publish_mode=validate_only` | ⏳ Phase 2/3 (ตอนนี้ยังไม่มีโค้ดโพสต์จริงเลย) | หัวข้อ 21 |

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
- **Publishing (⏳)**: ตรวจความเป็นเจ้าของแบรนด์ซ้ำทันทีก่อนเรียก provider และ DB มี composite FK กันโพสต์ข้ามแบรนด์ (DATABASE_SCHEMA 5.7)

---

<a id="key-rotation"></a>
## 10. Secret management และ Key rotation

### 10.1 Secret ที่ระบบใช้

| Secret | ที่เก็บ | หมุนอย่างไร |
|---|---|---|
| `ENCRYPTION_KEYS` / `ENCRYPTION_ACTIVE_KEY` | env (`.env` สิทธิ์ 600) + สำเนาใน password manager | ขั้นตอน 10.2 |
| `POSTGRES_PASSWORD`, `DATABASE_URL`, `REDIS_PASSWORD`, `REDIS_URL` | env | เปลี่ยนใน DB/Redis แล้ว restart service (downtime สั้น) |
| `SMTP_PASSWORD`, `GOOGLE_CLIENT_SECRET`, `METRICS_TOKEN` | env | สร้างใหม่ที่ผู้ให้บริการ → อัปเดต env → restart |
| Social app secrets (Meta, X, TikTok, ...) | env (Phase 3) | ตามหน้า developer ของแต่ละแพลตฟอร์ม |
| Token ของบัญชีโซเชียล, AI API key, webhook secret, OAuth signing key | DB แบบเข้ารหัส keyring | re-encrypt ตาม 10.2 / หมุนตามแพลตฟอร์ม |
| `BOOTSTRAP_PASSWORD` | env ชั่วคราว | ลบออกจาก `.env` หลังรัน bootstrap |

กติกา: `.env` ไม่ถูก commit (`.gitignore`), ห้ามส่ง secret ทางแชท/อีเมล, production ควรย้ายไป Docker secrets หรือ SOPS + age (⏳ Phase 7), backup ของ key แยกจาก backup ฐานข้อมูลเสมอ

### 10.2 ขั้นตอนหมุน encryption key (AES-256-GCM keyring)

กลไก: ciphertext รูปแบบ `<keyID>:<base64>` ถอดได้ด้วย key ใดก็ได้ที่ยังอยู่ใน `ENCRYPTION_KEYS` และเข้ารหัสใหม่ด้วย `ENCRYPTION_ACTIVE_KEY` เสมอ (`internal/platform/security/keyring.go`) ✅

1. สร้าง key ใหม่: `openssl rand -base64 32`
2. เพิ่มต่อท้าย ห้ามลบของเดิม: `ENCRYPTION_KEYS=v1:<เดิม>,v2:<ใหม่>` และตั้ง `ENCRYPTION_ACTIVE_KEY=v2`
3. บันทึก key ใหม่ลง password manager **ก่อน** deploy
4. Restart `api`, `worker`, `scheduler` (และ `mcp-server`) พร้อมกัน (config ตรวจว่า active key มีอยู่ใน ring ไม่งั้นไม่ start) ข้อมูลใหม่จะใช้ `v2` ข้อมูลเดิมยังอ่านได้
5. Re-encrypt ข้อมูลเดิม: รันคำสั่ง `api keys rotate` (⏳ จะเพิ่มใน Phase 2 พร้อม `social_credentials`) ที่ไล่ทุกคอลัมน์ `_enc` (`users.totp_secret_enc`, `social_credentials.*_enc`, `integrations.*_enc`, `ai_providers.api_key_enc`, `webhooks.secret_enc`) ทีละ batch ใน transaction ใช้ `Keyring.NeedsRotation` เลือกแถว ถอดด้วย AAD เดิมแล้วเข้ารหัสใหม่ ก่อนมีคำสั่งนี้ ข้อมูลที่ต้องหมุนตอนนี้คือ TOTP secret เท่านั้น ซึ่งถูกเข้ารหัสใหม่เองเมื่อผู้ใช้ตั้ง 2FA ใหม่; outbox e-mail และ OAuth state มีอายุสั้นจึงหมดไปเอง
6. ตรวจว่าไม่มี ciphertext ขึ้นต้น `v1:` เหลือ (query ทุกคอลัมน์ `_enc` และ `outbox_events.payload->>'ciphertext'` ที่ยังไม่ processed)
7. รอให้พ้นรอบ backup ที่ยังอ้าง `v1` (30 วัน) แล้วจึงลบ `v1` ออกจาก `ENCRYPTION_KEYS` และ restart
8. บันทึกเหตุการณ์ใน CHANGELOG/บันทึกการดูแลระบบ (ไม่ใส่ค่า key)

กรณี key รั่ว: ทำขั้นตอน 1-6 ทันที แล้ว **หมุน secret ที่ถูกเข้ารหัสด้วย key นั้นที่ต้นทางด้วย** (ขอ token โซเชียลใหม่ = reconnect, หมุน AI API key, หมุน webhook secret, ให้ผู้ใช้ตั้ง 2FA ใหม่) เพราะผู้ที่ได้ key + backup DB สามารถถอดค่าเก่าได้

---

## 11. การเข้ารหัส token ที่เก็บ

| ข้อมูล | วิธีเก็บ | เหตุผล | สถานะ |
|---|---|---|---|
| รหัสผ่าน, recovery code | argon2id | ไม่ต้องถอดกลับ, entropy ต่ำ | ✅ |
| session token, reset token, invitation token, API key secret, (⏳) OAuth code/refresh token | SHA-256 | entropy สูง ไม่ต้องถอดกลับ ค้นหาด้วย index ได้ | ✅ / ⏳ |
| TOTP secret, Google OAuth state (cookie), e-mail ใน outbox | AES-256-GCM keyring + AAD (`user:<id>:totp`, `oauth:google`, `outbox:email.send`) | ต้องถอดกลับ | ✅ |
| Social access/refresh token, page token, DPoP key, LINE channel secret | AES-256-GCM keyring + AAD `social_credential:<social_account_id>:<field>` | ต้องถอดกลับเพื่อเรียก API | ⏳ Phase 2/3 |
| AI API key, CMS credential, webhook secret, OAuth signing key | keyring + AAD ผูก id แถว | ต้องถอดกลับ | ⏳ Phase 4/5 |

ข้อกำหนดเพิ่มเติม: ถอดรหัสเฉพาะใน worker ณ ตอนใช้ ไม่ส่ง token กลับไปยัง browser หรือ MCP client ในรูปใด ๆ, struct ที่ถือ token ใช้ชนิดที่ `String()`/`MarshalJSON` คืน `[REDACTED]` (⏳), และ disconnect บัญชีลบ ciphertext ทันที

---

## 12. Logging และ redaction

- logger: `log/slog` JSON พร้อม `service` และ `request_id` ✅
- **Redaction ตามชื่อ key**: attribute ที่ชื่อมีคำ `password`, `secret`, `token`, `authorization`, `cookie`, `api_key`, `apikey`, `recovery_code`, `otp`, `credential` (ไม่สนตัวพิมพ์) ถูกแทนด้วย `[REDACTED]` รวมถึงใน group ✅ `internal/platform/logging/logging.go:11`, `TestRedactsSensitiveAttributes`
- audit metadata ใช้รายการเดียวกัน ✅ `internal/audit/audit.go:33-37`
- access log ไม่บันทึก query string (อาจมี reset token/OAuth code) ✅
- error 500 ไม่ส่งรายละเอียดให้ client ✅
- ข้อจำกัด: redaction ตามชื่อ key ไม่จับ secret ที่อยู่ใน **value** ของ key ปกติ (เช่น error message ของ HTTP client ที่มี URL พร้อม `access_token=`) ดังนั้น (⏳ Phase 3) HTTP client ของ provider ต้องตัด query string ออกจาก error, และเพิ่ม test ที่ scan log ของ integration test หา pattern token (`EAA`, `ya29.`, `dsk_`, `Bearer `)
- PII: บันทึก e-mail ใน audit ของการ login ล้มเหลวและการเชิญ (จำเป็นต่อการตรวจสอบ) เก็บตาม retention 365 วัน; ไม่ log เนื้อหาโพสต์ทั้งหมดในระดับ info

---
<a id="ssrf-protection"></a>
## 13. SSRF protection (⏳ Phase 2/4)

ใช้กับทุกที่ที่ server ดึง URL ที่ผู้ใช้หรือบุคคลที่สามกำหนด: Manual URL import, `upload_media` แบบ `source_url`, RSS, CIMD document ของ OAuth client, outbound webhook, AI provider แบบ OpenAI-compatible, Mastodon instance / Bluesky PDS, link preview ของ composer

```mermaid
flowchart TD
    in(["URL from user or third party"]) --> parse{"parse: scheme https (http only if allowed),<br/>no userinfo, port 443/80 or allowlist,<br/>length at most 2048"}
    parse -->|bad| rej["reject ssrf_blocked"]
    parse -->|ok| resolve["resolve DNS (all A/AAAA)"]
    resolve --> check{"every IP public?<br/>not private, loopback, link-local,<br/>CGNAT, multicast, reserved,<br/>metadata 169.254.169.254, fd00:ec2::254"}
    check -->|no| rej
    check -->|yes| dial["custom dialer: re-check the IP actually connected<br/>(defeats DNS rebinding)"]
    dial --> fetch["GET with timeouts and size cap"]
    fetch --> redir{"redirect?"}
    redir -->|"yes, count at most 3"| parse
    redir -->|no| done(["body (capped), content-type checked"])
```

| กติกา | ค่า |
|---|---|
| Scheme | `https` เท่านั้น (ยกเว้น RSS/URL import ยอม `http` เพราะเว็บเก่าบางแห่ง แต่ยังผ่าน IP check) |
| IP ที่ห้าม (IPv4) | `0.0.0.0/8`, `10.0.0.0/8`, `100.64.0.0/10`, `127.0.0.0/8`, `169.254.0.0/16`, `172.16.0.0/12`, `192.0.0.0/24`, `192.0.2.0/24`, `192.168.0.0/16`, `198.18.0.0/15`, `198.51.100.0/24`, `203.0.113.0/24`, `224.0.0.0/4`, `240.0.0.0/4`, `255.255.255.255/32` |
| IP ที่ห้าม (IPv6) | `::/128`, `::1/128`, `::ffff:0:0/96` (ตรวจ IPv4 ที่ map อยู่), `64:ff9b::/96`, `fc00::/7`, `fe80::/10`, `ff00::/8`, `2001:db8::/32`, `fd00:ec2::254` |
| วิธีตรวจใน Go | `net.Dialer.Control` ตรวจ `netip.Addr` ของ socket จริง (`IsPrivate`, `IsLoopback`, `IsLinkLocalUnicast`, `IsMulticast`, `IsUnspecified` + รายการด้านบน) ไม่ใช้ proxy จาก env (`Proxy: nil`) |
| Redirect | สูงสุด 3 ครั้ง ทุกครั้งตรวจ scheme/host/IP ใหม่, ไม่ส่ง header auth/cookie ข้าม host |
| Timeout | connect 5s, TLS 5s, response header 10s, ทั้งหมด 30s (สื่อ 120s) |
| ขนาด | HTML/RSS/JSON ≤ 5 MiB, รูป ≤ 20 MiB, วิดีโอ ≤ 1 GiB (ผ่าน worker เท่านั้น), ตัด decompression ที่เกินขนาด |
| Content-type | ตรวจกับสิ่งที่คาด (HTML/XML/JSON/รูป/วิดีโอ) แล้วตรวจ magic bytes อีกชั้นสำหรับสื่อ |
| ที่รัน | worker (ไม่ใช่ api) และในอนาคตผ่าน egress proxy แยกเครือข่ายที่เข้า `backend` network ไม่ได้ |
| Log | บันทึก host และผล ไม่บันทึก query string |
| ข้อยกเว้น | local LLM (`ai_providers.provider = local`) อนุญาต private IP เฉพาะที่ owner ตั้งใน env `AI_LOCAL_ALLOWLIST` เท่านั้น |

Test ที่ต้องมี: ดูหัวข้อ 20 (SSRF ไป `127.0.0.1`, `169.254.169.254`, `[::1]`, `0x7f000001`, `localhost`, DNS ที่ resolve เป็น private, redirect จาก public ไป private, DNS rebinding ด้วย resolver ปลอม)

---

<a id="webhook-signature-verification"></a>
## 14. Webhook signature verification (⏳ Phase 4)

### 14.1 กติการ่วม

1. อ่าน raw body ก่อน parse JSON (สูงสุด 1 MiB) และคำนวณ HMAC บน byte ตามที่ได้รับ
2. เปรียบเทียบแบบ constant time (`hmac.Equal`)
3. ตรวจ timestamp: ห่างจากเวลาปัจจุบันไม่เกิน 5 นาที (ทั้งอดีตและอนาคต)
4. Dedupe: `INSERT INTO webhook_deliveries (...) ON CONFLICT (integration_id, dedupe_key) DO NOTHING` ถ้าซ้ำตอบ 200 โดยไม่ทำงานซ้ำ (critical scenario #12)
5. ตอบ 2xx ภายใน 2 วินาที แล้วทำงานต่อใน worker ผ่าน outbox
6. secret ต่อ integration สร้างด้วย `security.RandomToken(32)` เก็บเข้ารหัสด้วย keyring แสดงครั้งเดียว; รองรับ 2 secret พร้อมกันระหว่างหมุน
7. ไม่เชื่อข้อมูลใน body: ใช้ id ใน payload เพื่อดึงข้อมูลจริงจาก CMS ด้วย credential ของ integration (ป้องกันกรณีมีคนได้ secret ไปแล้วปลอมเนื้อหา)
8. ลายเซ็นผิด → 401, บันทึก `webhook_deliveries.status = rejected` และนับเพื่อ alert

### 14.2 Ghost

**สถานะของข้อเท็จจริง:** เอกสารทางการของ Ghost ([docs.ghost.org/webhooks](https://docs.ghost.org/webhooks), ตรวจ 2026-12-21) **ไม่ได้อธิบายรูปแบบลายเซ็น** รายละเอียดด้านล่างยืนยันจาก source code ทางการของ Ghost บน GitHub ([`ghost/core/server/services/webhooks/webhook-trigger.js`](https://github.com/TryGhost/Ghost/blob/main/ghost/core/server/services/webhooks/webhook-trigger.js) branch `main`, อ่านเมื่อ 2026-12-21) จึงถือเป็น **verified from source, not from docs** และต้องทดสอบกับ Ghost เวอร์ชันที่ SunnyBooks ใช้จริงก่อนเปิดใช้

- Ghost ส่ง header `X-Ghost-Signature` **เฉพาะเมื่อ webhook มี secret** (ตั้งใน Ghost Admin → Integrations → custom integration)
- รูปแบบ: `sha256=<hex>, t=<timestamp>` โดย `<timestamp>` = `Date.now()` (**มิลลิวินาที**)
- `<hex>` = HMAC-SHA256 ด้วย secret ของ webhook บนข้อความ `rawBody + t` (ต่อสตริงตรง ๆ ไม่มีตัวคั่น)
- ตาม Ghost forum (แหล่งรอง) รูปแบบนี้เปลี่ยนใน Ghost 5.87.1 (กรกฎาคม 2024) ก่อนหน้านั้น HMAC คำนวณจาก body อย่างเดียว ระบบจะรองรับเฉพาะรูปแบบปัจจุบัน และถ้าตรวจไม่ผ่านจะ log เวอร์ชันจาก header `Content-Version` ช่วยวิเคราะห์
- Ghost ตั้ง timeout ของ request 2 วินาที และ payload **ไม่มี delivery id** ทางการ dedupe key จึงเป็น `event + ":" + post.id + ":" + post.updated_at` (สำหรับ `post.deleted` ใช้ `previous` ของ payload)
- ข้อควรระวัง: Ghost(Pro) อาจตั้ง secret ไม่ได้ (Ghost forum, แหล่งรอง, UNVERIFIED) ถ้า webhook ไม่มี secret ระบบจะ**ไม่ยอมรับ** webhook นั้น ให้ใช้ polling ผ่าน Ghost Admin API แทน

```go
// Planned: internal/integrations/ghost/verify.go
func VerifyGhostSignature(header string, rawBody []byte, secret []byte, now time.Time) error {
	var sig, ts string
	for _, part := range strings.Split(header, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "sha256":
			sig = v
		case "t":
			ts = v
		}
	}
	ms, err := strconv.ParseInt(ts, 10, 64)
	if sig == "" || err != nil {
		return ErrBadSignature
	}
	if d := now.Sub(time.UnixMilli(ms)); d > 5*time.Minute || d < -5*time.Minute {
		return ErrStaleSignature
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(rawBody)
	mac.Write([]byte(ts))
	want := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(strings.ToLower(sig))) {
		return ErrBadSignature
	}
	return nil
}
```

### 14.3 แหล่งอื่น

| แหล่ง | การยืนยัน | สถานะข้อเท็จจริง |
|---|---|---|
| WordPress | ไม่มี webhook ในตัว ใช้ polling REST API (`modified_after`) หรือ plugin ที่ส่ง header แบบ generic ด้านล่าง | ⏳ |
| Generic / Custom CMS / Google Apps Script | header `X-DS-Signature: t=<unix seconds>,v1=<hex>` โดย `v1 = HMAC-SHA256(secret, t + "." + rawBody)` และ `X-DS-Delivery: <uuid>` ใช้เป็น dedupe key (รูปแบบนี้เรากำหนดเอง) | ออกแบบเอง ⏳ |
| LINE webhook (ถ้าใช้ในอนาคต) | `x-line-signature` = base64(HMAC-SHA256(channel secret, body)) และ LINE ไม่เปิดเผย IP (ห้ามกรองด้วย IP) ตาม `docs/research/line-gbp-bluesky-mastodon.md` | อ้างอิง research ⏳ |
| TikTok webhook (สถานะโพสต์) | at-least-once, ต้อง dedupe ด้วย `publish_id` ตาม research; รูปแบบลายเซ็นต้องตรวจเอกสาร TikTok ก่อนทำ (**UNVERIFIED** ในเอกสารนี้) | ⏳ |
| Webhook ขาออกของเรา | ลงนามแบบ generic เดียวกัน (`X-DS-Signature`) ให้ปลายทางตรวจได้ | ⏳ |

---

<a id="upload-validation"></a>
## 15. Upload validation (⏳ Phase 2)

| ขั้น | รายละเอียด |
|---|---|
| 1. ขอ upload | API ตรวจ permission `media.manage`, แบรนด์, ชนิดที่ประกาศ (allowlist), ขนาดตามตาราง แล้วออก presigned PUT ที่ผูก `Content-Type` และ `Content-Length` อายุ 15 นาที key สร้างโดย server |
| 2. หลังอัปโหลด | worker `HEAD` object ตรวจขนาดจริงตรงกับที่ประกาศ |
| 3. Magic bytes | อ่าน 512 bytes แรก (`http.DetectContentType` + ตรวจ signature ของ MP4 `ftyp`, WebP `RIFF....WEBP`) ต้องตรงกับชนิดที่ประกาศ ไม่ตรง = `quarantined` |
| 4. รูปภาพ | decode ด้วย Go (`image/jpeg`, `image/png`, `golang.org/x/image/webp`) จำกัดขนาด pixel (≤ 50 MP) ก่อน decode เต็ม (อ่าน config ก่อน) แล้ว **re-encode** เป็น JPEG/PNG ใหม่ (ตัด EXIF/metadata, กัน polyglot) ไม่ใช้ ImageMagick |
| 5. วิดีโอ | `ffprobe -v error -print_format json -show_format -show_streams` ตรวจ container/codec (H.264/H.265 + AAC), ความยาว, ความละเอียด, จำนวน stream; รัน FFmpeg/ffprobe ด้วย argument array ไม่ผ่าน shell, `-protocol_whitelist file,pipe`, timeout, จำกัด CPU/memory ของ container |
| 6. SVG / HTML / PDF | ไม่รับ |
| 7. ชื่อไฟล์ | ไม่ใช้เป็น path; เก็บเป็น metadata หลังตัดอักขระควบคุม; download ใช้ `Content-Disposition: attachment` |
| 8. ไวรัส | (ทางเลือก) ClamAV ใน media-worker สำหรับไฟล์ที่มาจาก URL import | ⏳ Phase 7 ตัดสินใจ |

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

- PostgreSQL: `pg_dump -Fc` รายวัน + ก่อน deploy เก็บใน S3 bucket แยก (SSE, versioning) 30 วัน; ทดสอบ restore รายเดือน รายละเอียดใน [DEPLOYMENT.md](DEPLOYMENT.md) และ [DATABASE_SCHEMA.md หัวข้อ 10](DATABASE_SCHEMA.md#10-backup-และ-restore) ⏳ อัตโนมัติ Phase 7
- `ENCRYPTION_KEYS` และ `.env`: เก็บใน password manager แยกจาก backup DB เสมอ (backup ที่ไม่มี key = ข้อมูลที่เข้ารหัสกู้ไม่ได้; backup ที่มี key อยู่ด้วยกัน = รั่วทั้งชุดถ้า bucket รั่ว)
- Redis ไม่ต้อง backup: งานกู้จาก outbox ได้ ✅ (`TestRelaySurvivesRedisOutage`, `TestRequeueLostTasksAndIdempotentProcessing`, `scripts/smoke/recovery.sh`)
- หลังกู้คืน: reconcile งานเผยแพร่ที่ค้างก่อนส่งใหม่ (⏳) และหมุน session ถ้าสงสัยว่า backup รั่ว

---

## 18. Incident response checklist

**ประเมินและควบคุม (ชั่วโมงแรก)**

- [ ] บันทึกเวลาเริ่ม (Asia/Bangkok และ UTC), ผู้รายงาน, อาการ
- [ ] ถ้าเกี่ยวกับการโพสต์: **Emergency Stop** (pause_queue ระดับ workspace ⏳ / ตอนนี้: หยุด `worker` และ `scheduler` ด้วย `docker compose stop worker scheduler`) ✅ ทำได้ทันที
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

- ช่องทางรายงาน: **`security@sunnybooks.com` (placeholder — เจ้าของต้องสร้างกล่องอีเมลนี้ 🔑)**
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
| S21 | Google OAuth: `SafeRedirect` กัน open redirect (`//evil.com`, `/\evil.com`), state ผิด/หมดอายุ, nonce ไม่ตรง | unit | ⏳ ยังไม่มี test เฉพาะ (มีโค้ดแล้วใน `internal/auth/google.go:104`) |
| S22 | SSRF guard (loopback, private, metadata, IPv6, redirect ไป private, DNS rebinding) | unit + integration | ⏳ Phase 2 |
| S23 | Ghost signature: ถูกต้อง, body เปลี่ยน, timestamp เก่า > 5 นาที, ไม่มี header, ส่งซ้ำ → dedupe | unit | ⏳ Phase 4 |
| S24 | upload: magic bytes ไม่ตรงนามสกุล, ไฟล์ใหญ่เกิน, รูป 100 MP, SVG ถูกปฏิเสธ, EXIF ถูกตัด | integration | ⏳ Phase 2 |
| S25 | Mock provider เลือกไม่ได้เมื่อ `APP_ENV=production`; real provider ไม่โพสต์เมื่อ `ALLOW_REAL_PUBLISHING=false` | unit | ⏳ Phase 2/3 |
| S26 | โพสต์ข้ามแบรนด์: DB ปฏิเสธ `post_targets` ที่บัญชีต่างแบรนด์ (composite FK) และ worker re-check | integration | ⏳ Phase 2 |
| S27 | MCP: aud ผิด, scope step-up, AI self-approval, confirmation token mismatch/expired/reuse, refresh token reuse | integration | ⏳ Phase 4 |
| S28 | social token ไม่ปรากฏใน log/audit/publishing_logs (scan pattern) | integration | ⏳ Phase 3 |
| S29 | govulncheck / npm audit / Trivy ไม่มี HIGH/CRITICAL ที่แก้ได้ | CI | ✅ govulncheck, npm audit / ⏳ Trivy |
| S30 | Security headers ของ API (`nosniff`, request id) | API integration | ✅ `TestHealthAndOpenAPI` (ตรวจ `X-Content-Type-Options` และ `X-Request-ID`) |

---

## 21. กฎการทดสอบและการโพสต์จริง

1. **ห้ามใช้ production credential ใน automated test** ✅ บังคับด้วย `testdb.New` (ยอมเฉพาะ loopback), key/password ใน test เป็นค่าสมมติ, `MAIL_DRIVER=memory` สำหรับ test และถูกปฏิเสธใน production
2. **ห้ามโพสต์จริงระหว่าง development และ testing โดยไม่ได้รับอนุญาต** (MASTER_PROMPT §14, กฎข้อ 18):
   - ⏳ Mock provider เป็นค่าเริ่มต้นของทุก environment ที่ไม่ใช่ production และเป็นตัวเดียวที่ใช้ใน automated test
   - ⏳ `ALLOW_REAL_PUBLISHING=false` เป็นค่าเริ่มต้นทุก environment (ระบุไว้แล้วใน `.env.example` ส่วน Planned) real adapter ตอบ `real_publishing_disabled` ก่อนเรียกเครือข่าย ต้องตั้ง `true` แยกต่อ environment อย่างตั้งใจ
   - ⏳ แต่ละบัญชีที่เชื่อมต่อเริ่มที่ `publish_mode=validate_only` (ทำได้แค่ตรวจ token/validate/สร้าง container แบบไม่ publish) การเปลี่ยนเป็น `live` ต้องทำโดย owner/admin และบันทึก audit
   - คำแนะนำ "test mode" ต่อแพลตฟอร์ม (จาก research 2026-12-21): Facebook ใช้ unpublished post หรือ Page ทดสอบ; Instagram/Threads ไม่มี sandbox ให้สร้าง container แล้วไม่เรียก publish (container หมดอายุใน 24 ชม.) หรือ Threads ghost post; X ไม่มี sandbox (ทุกโพสต์คิดเงิน) ใช้บัญชีทดสอบที่ protected; TikTok แอปที่ยังไม่ผ่าน audit โพสต์ได้แค่ `SELF_ONLY`; YouTube ตั้ง `privacyStatus=private` เสมอ (ค่าเริ่มต้นคือ public); LinkedIn ไม่มี sandbox แบบ private; Pinterest ใช้ sandbox API; LINE ใช้ `validate` endpoint และ OA ทดสอบที่มีเพื่อนเฉพาะทีม; Mastodon ใช้ `visibility=private`/`direct`; Bluesky ทุกโพสต์เป็นสาธารณะ ใช้บัญชีทดสอบแยก
   - ก่อนโพสต์จริงครั้งแรกต่อแพลตฟอร์ม ต้องได้รับอนุญาตจากเจ้าของเป็นลายลักษณ์อักษร (บันทึกใน PROGRESS.md) และใช้บัญชีทดสอบก่อนบัญชีแบรนด์
3. ห้ามเปิดบริการที่เสียเงิน (X API credits, AI API) ใน test อัตโนมัติ; test ของ AI ใช้ fake provider ที่คืนข้อความคงที่
4. `scripts/smoke/recovery.sh` ปฏิเสธการรันเมื่อ `DATABASE_URL` ไม่ใช่ local และ flush Redis ของ container ที่ระบุเท่านั้น ✅

---

## 22. ข้อสังเกตจากการตรวจโค้ด (2026-12-21)

| # | เรื่อง | ไฟล์ | ความเสี่ยง | ข้อเสนอ |
|---|---|---|---|---|
| F1 | Caddyfile ตั้ง `header_up X-Forwarded-For {client_ip}` แต่ไม่ได้ตั้ง `trusted_proxies` ของช่วง IP Cloudflare ถ้า `{client_ip}` ของ Caddy เท่ากับ IP ของ edge Cloudflare (พฤติกรรมเมื่อไม่ตั้ง trusted proxies — ต้องยืนยันกับเอกสาร Caddy) rate limit ต่อ IP และ IP ใน audit/session จะเป็น IP ของ Cloudflare | `infrastructure/deployment/Caddyfile:18-22` | ผู้ใช้หลายคนแชร์ bucket rate limit `login_ip`, audit IP ไม่จริง | ตั้ง `servers { trusted_proxies static <Cloudflare ranges> }` ใน global options หรือส่ง `CF-Connecting-IP` แล้วทดสอบหลัง deploy |
| F2 | Rate limiter fail-open เมื่อ Redis ล่ม (ตั้งใจ, ADR-020) | `internal/auth/service.go:243` | ช่วง Redis ล่มไม่มีการจำกัด brute force | เพิ่ม alert Redis down (Phase 7) และพิจารณา fallback memory limiter ต่อ process |
| F3 | `METRICS_TOKEN` ว่าง = `/metrics` เปิด (Caddy บล็อกจากภายนอกแล้ว) | `internal/platform/metrics/metrics.go:81` | ต่ำ (ภายในเครือข่าย docker) | บังคับให้ตั้งใน production ผ่าน config validation |
| F4 | `SafeRedirect` และ Google callback ยังไม่มี unit test เฉพาะ | `internal/auth/google.go:104` | regression ของ open redirect | เพิ่ม test S21 |
| F5 | `handleRemoveMember` ไม่ตรวจ `!a.AllBrands` เหมือน `handleUpdateMember` (สมาชิกที่ถูกจำกัดแบรนด์แต่มี `members.manage` ลบสมาชิกที่สิทธิ์ไม่สูงกว่าได้) อยู่หลัง `RequireSession` และ `Covers` แล้ว | `internal/workspace/team.go:189-229` เทียบ `:115-117` | ต่ำ, ความไม่สม่ำเสมอของนโยบาย | ตัดสินใจนโยบายแล้วทำให้เหมือนกัน + test |
