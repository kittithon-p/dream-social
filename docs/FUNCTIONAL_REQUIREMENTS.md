# Functional Requirements — Dream Social

> ในเอกสารนี้ “แบรนด์ A” และ “แบรนด์ B” เป็นชื่อสมมติ Dream Social ใช้ได้กับทุกแบรนด์

> เอกสารความต้องการเชิงฟังก์ชัน · อัปเดต 2026-12-21 (Asia/Bangkok) · ที่มา [MASTER_PROMPT.md](requirements/MASTER_PROMPT.md) §6.1-§12 · เกี่ยวข้อง: [PRD.md](PRD.md), [NON_FUNCTIONAL_REQUIREMENTS.md](NON_FUNCTIONAL_REQUIREMENTS.md), [requirements/USER_FLOWS.md](requirements/USER_FLOWS.md), [TEST_PLAN.md](TEST_PLAN.md), [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md), [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md)

## 1. วิธีอ่านเอกสาร

| หัวข้อ | ความหมาย |
| - | - |
| รหัส | `FR-<MODULE>-NNN` เช่น `FR-SCH-004` รหัสคงที่ ห้ามนำกลับมาใช้ใหม่เมื่อยกเลิก (ให้ทำเครื่องหมาย Deprecated แทน) |
| ที่มา | ข้อความ bullet/ประโยคใน MASTER_PROMPT ที่ requirement นี้ครอบคลุม (ถ้าว่าง = requirement ที่ทีมเพิ่มเพื่อให้ครบวงจร) |
| Priority | **MVP** = ต้องมีก่อน go-live ของ MVP (Phase 1-4 core path ของ แบรนด์ A) · **Should** = สำคัญ ทำต่อทันทีหลัง MVP หรือแทรกใน MVP ถ้ามีเวลา · **Later** = หลัง MVP ตาม roadmap |
| Phase | Phase ใน §17 ที่วางแผนส่งมอบ (`1 / 2` = ส่วนหนึ่งเสร็จใน Phase 1 ที่เหลือ Phase 2) |
| สถานะ | ✅ Implemented (Phase 1) พร้อมชื่อ test ที่พิสูจน์ · 🧪 Mock/Simulated · ⏳ Planned (Phase N) · 🔑 Waiting for credentials/approval — FR ที่ขึ้นต้นด้วย ✅ แต่มี ⏳ ต่อท้ายคือเสร็จบางส่วน |
| Acceptance criteria | รูปแบบ **Given / When / Then** ทุกข้อทดสอบได้ (อัตโนมัติหรือ manual) — TEST_PLAN อ้างรหัส FR เหล่านี้ |

> ⚠️ ข้อเท็จจริงของ API ภายนอก (โควตา ราคา ความสามารถ) อ้างอิงงานวิจัยวันที่ 2026-12-21 ใน `docs/research/` และอาจเปลี่ยน ต้องตรวจซ้ำก่อน implement adapter (กฎข้อ 4 ของ §19)

Test ของ Phase 1 รันด้วย `make test` (integration test ต้องมี PostgreSQL บน loopback ผ่าน `TEST_DATABASE_URL`; ถ้าไม่มีจะ skip) — ชื่อ test ในเอกสารนี้ตรวจแล้วว่ามีอยู่จริงใน repo ณ 2026-12-21

## 2. Traceability Summary

| Module | หัวข้อ | ส่วนใน MASTER_PROMPT | #FR | #MVP | #Should | #Later | #✅ (ครบ + บางส่วน) | #✅ ครบ (ไม่มี ⏳/🔑) |
| - | - | - | -: | -: | -: | -: | -: | -: |
| [AUTH](#fr-auth) | Authentication & Authorization | §6.1 | 24 | 21 | 3 | 0 | 23 | 21 |
| [WS](#fr-ws) | Workspace & Brand Management | §6.2 | 15 | 14 | 1 | 0 | 11 | 6 |
| [SOC](#fr-soc) | Social Media Integration | §6.3 | 36 | 20 | 5 | 11 | 0 | 0 |
| [CMP](#fr-cmp) | Post Composer | §6.4 | 35 | 25 | 9 | 1 | 0 | 0 |
| [CAL](#fr-cal) | Content Calendar | §6.5 | 18 | 13 | 5 | 0 | 1 | 0 |
| [SCH](#fr-sch) | Smart Scheduling Engine | §6.6 | 26 | 18 | 6 | 2 | 3 | 0 |
| [PUB](#fr-pub) | Publishing Engine | §6.7 | 31 | 31 | 0 | 0 | 8 | 1 |
| [MED](#fr-med) | Media Library | §6.8 | 27 | 21 | 5 | 1 | 0 | 0 |
| [APR](#fr-apr) | Approval Workflow | §6.9 | 16 | 10 | 3 | 3 | 2 | 1 |
| [ANL](#fr-anl) | Analytics Dashboard | §6.10 | 25 | 2 | 2 | 21 | 0 | 0 |
| [AI](#fr-ai) | AI Content Management | §7 | 30 | 1 | 22 | 7 | 10 | 0 |
| [CMS](#fr-cms) | CMS Integration | §8 | 24 | 19 | 3 | 2 | 0 | 0 |
| [TCAS](#fr-tcas) | TCAS Automation (โมดูลเสริม) | §9 | 16 | 0 | 16 | 0 | 0 | 0 |
| [MCP](#fr-mcp) | MCP Server for ChatGPT | §10 | 66 | 47 | 4 | 15 | 0 | 0 |
| [AUTO](#fr-auto) | Automation Rule Engine | §11 | 37 | 0 | 0 | 37 | 0 | 0 |
| [NOTI](#fr-noti) | Notifications | §6.9/§11/§12 (ข้ามโมดูล) | 7 | 4 | 2 | 1 | 0 | 0 |
| [UI](#fr-ui) | UI/UX Requirements | §12 | 5 | 5 | 0 | 0 | 0 | 0 |
| [SET](#fr-set) | Settings | §12 เมนู Settings / §15 | 5 | 3 | 0 | 2 | 3 | 0 |
| **รวม** | | | **443** | **254** | **86** | **103** | **61** | **29** |

```mermaid
pie showData
  title FR by priority
  "MVP" : 254
  "Should" : 86
  "Later" : 103
```

หมายเหตุ: "✅ บางส่วน" ส่วนใหญ่คือการ *จัดเก็บค่าตั้งค่า* (เช่น `publishing_rules`, `approval_policy`, `ai_settings`) หรือ *โครงสร้างพื้นฐาน* (outbox, advisory lock) ที่เสร็จใน Phase 1 แต่การ *บังคับใช้* กับโพสต์จริงรอ Phase 2+ · ชื่อตาราง/คอลัมน์ที่ยังไม่ implement อ้างอิง [DATABASE_SCHEMA.md](DATABASE_SCHEMA.md) และรหัส error ของ MCP อ้างอิง [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md) §6

## 3. Phase 1 Test Evidence Index

| Test | ไฟล์ | FR ที่พิสูจน์ |
| - | - | - |
| `TestAIAgentCannotApproveOrPublish` | [internal/rbac/rbac_test.go](../internal/rbac/rbac_test.go) | FR-AUTH-024, FR-APR-015 |
| `TestAPIKeysAndAIAgentLimits` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-AUTH-009, FR-AUTH-024, FR-APR-015 |
| `TestAdvisoryLockGivesMutualExclusion` | [internal/scheduler/scheduler_test.go](../internal/scheduler/scheduler_test.go) | FR-PUB-002 |
| `TestAsynqRoundTrip` | [internal/outbox/outbox_test.go](../internal/outbox/outbox_test.go) | FR-PUB-001 |
| `TestBrandCRUDAndValidation` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-AUTH-010, FR-WS-002, FR-WS-003, FR-WS-006, FR-WS-007, FR-WS-010, FR-WS-011, FR-WS-015, FR-AI-020, FR-AI-021, FR-AI-022, FR-AI-023, FR-AI-024, FR-AI-025, FR-AI-026, FR-AI-027, FR-AI-028, FR-AI-029 |
| `TestBrandIsolation` | [internal/rbac/rbac_test.go](../internal/rbac/rbac_test.go) | FR-AUTH-007, FR-WS-012 |
| `TestCSRFAndOriginProtection` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-AUTH-004 |
| `TestCatalogMatchesDatabase` | [internal/rbac/catalog_db_test.go](../internal/rbac/catalog_db_test.go) | FR-AUTH-016, FR-AUTH-017, FR-AUTH-018, FR-AUTH-019, FR-AUTH-020, FR-AUTH-021, FR-AUTH-022, FR-AUTH-023, FR-AUTH-024 |
| `TestConcurrentRelaysDoNotDoubleDispatch` | [internal/outbox/outbox_test.go](../internal/outbox/outbox_test.go) | FR-PUB-002, FR-PUB-004 |
| `TestCoversPreventsEscalation` | [internal/rbac/rbac_test.go](../internal/rbac/rbac_test.go) | FR-AUTH-008 |
| `TestFailedEventGoesDeadAfterMaxRetries` | [internal/outbox/outbox_test.go](../internal/outbox/outbox_test.go) | FR-PUB-005, FR-PUB-006 |
| `TestHealthAndOpenAPI` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-PUB-013 |
| `TestIdempotencyConcurrent` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-PUB-003 |
| `TestIdempotencyKey` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-WS-002, FR-PUB-003 |
| `TestLoadDefaults` | [internal/config/config_test.go](../internal/config/config_test.go) | FR-AUTH-004 |
| `TestLoginRateLimit` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-AUTH-010, FR-AUTH-013 |
| `TestLoginSessionLogout` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-AUTH-001, FR-AUTH-004, FR-WS-001 |
| `TestMemoryLimiter` | [internal/platform/ratelimit/ratelimit_test.go](../internal/platform/ratelimit/ratelimit_test.go) | FR-AUTH-013 |
| `TestPasswordHashRoundTrip` | [internal/platform/security/security_test.go](../internal/platform/security/security_test.go) | FR-AUTH-001 |
| `TestPasswordResetFlow` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-AUTH-005 |
| `TestPrivilegeEscalationBlocked` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-AUTH-008, FR-AUTH-014, FR-AUTH-016, FR-WS-005 |
| `TestRBACAndBrandScopedMembers` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-AUTH-007, FR-AUTH-014, FR-AUTH-019, FR-AUTH-023, FR-WS-005, FR-WS-012 |
| `TestRecoveryCodes` | [internal/platform/security/security_test.go](../internal/platform/security/security_test.go) | FR-AUTH-003 |
| `TestRedisLimiter` | [internal/platform/ratelimit/ratelimit_test.go](../internal/platform/ratelimit/ratelimit_test.go) | FR-AUTH-013 |
| `TestRelaySurvivesRedisOutage` | [internal/outbox/outbox_test.go](../internal/outbox/outbox_test.go) | FR-PUB-001, FR-PUB-004, FR-PUB-012 |
| `TestRequeueLostTasksAndIdempotentProcessing` | [internal/outbox/outbox_test.go](../internal/outbox/outbox_test.go) | FR-PUB-001, FR-PUB-004, FR-PUB-012 |
| `TestSessionsDeviceManagement` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-AUTH-006, FR-SET-001 |
| `TestSuspendedMemberLosesAccess` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-AUTH-007, FR-WS-005 |
| `TestSystemRolesUseKnownPermissions` | [internal/rbac/rbac_test.go](../internal/rbac/rbac_test.go) | FR-AUTH-016, FR-AUTH-017, FR-AUTH-018, FR-AUTH-020, FR-AUTH-021, FR-AUTH-022 |
| `TestTOTPRFC6238Vectors` | [internal/platform/security/security_test.go](../internal/platform/security/security_test.go) | FR-AUTH-003 |
| `TestTenantIsolation` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-WS-001, FR-WS-012 |
| `TestTwoFactorFlow` | [internal/server/api_test.go](../internal/server/api_test.go) | FR-AUTH-003, FR-SET-001 |
| `TestValidatePassword` | [internal/platform/security/security_test.go](../internal/platform/security/security_test.go) | FR-AUTH-001 |
| `TestVerifyTOTPSkewAndStep` | [internal/platform/security/security_test.go](../internal/platform/security/security_test.go) | FR-AUTH-003 |
| `TestWriteErrorHidesInternalErrors` | [internal/platform/httpx/httpx_test.go](../internal/platform/httpx/httpx_test.go) | FR-UI-003 |

Gap ที่พบระหว่างทำ traceability (ควรเพิ่ม test): การหมดอายุ session แบบ idle/absolute (FR-AUTH-004), Google OIDC flow (FR-AUTH-002), อีเมลแจ้งเตือนความปลอดภัย (FR-AUTH-012), คำสั่ง `api bootstrap` (FR-AUTH-014), super admin ไม่มี implicit access (FR-AUTH-015), การแก้โปรไฟล์/ตั้งค่า workspace (FR-SET-001, FR-SET-002)

## 4. Requirements by Module

<a id="fr-auth"></a>

### 4.1 FR-AUTH — Authentication & Authorization (§6.1)

| Role (§6.1) | key | FR |
| - | - | - |
| Super Admin | `users.is_super_admin` (ไม่ใช่ role ใน workspace) | FR-AUTH-015 |
| Owner, Admin, Manager, Editor, Content Creator, Reviewer, Analyst, Viewer, AI Agent | `owner`, `admin`, `manager`, `editor`, `content_creator`, `reviewer`, `analyst`, `viewer`, `ai_agent` | FR-AUTH-016 ถึง FR-AUTH-024 |
| Custom Role | ต่อ workspace | FR-AUTH-008 |

#### FR-AUTH-001 · Email & Password sign-in

- **ที่มา:** "Email และ Password" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestLoginSessionLogout`, `TestPasswordHashRoundTrip`, `TestValidatePassword`
- **รายละเอียด:** เข้าสู่ระบบด้วยอีเมล (normalize เป็นตัวพิมพ์เล็กและตัดช่องว่าง) และรหัสผ่านที่ hash ด้วย argon2id (m=19MiB, t=2, p=1) ความยาวขั้นต่ำ 12 ตัวอักษร ข้อความผิดพลาดต้องเหมือนกันทั้งกรณีไม่มีบัญชีและรหัสผิด
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ active ที่มีรหัสผ่านถูกต้อง **When** เรียก `POST /api/v1/auth/login` ด้วยอีเมลที่มีตัวพิมพ์ใหญ่และช่องว่างท้าย **Then** ได้ 200 พร้อม cookie `ds_session` และ `GET /api/v1/me` คืนข้อมูลผู้ใช้
  2. **Given** อีเมลไม่มีในระบบ หรือรหัสผ่านผิด **When** เรียก login **Then** ได้ 401 `invalid_credentials` เหมือนกันทั้งสองกรณี (ไม่เปิดเผยว่ามีบัญชี)
  3. **Given** ผู้ใช้ล็อกอินอยู่ **When** เรียก `POST /api/v1/auth/logout` **Then** ได้ 204 และคำขอถัดไปได้ 401 `unauthenticated`

#### FR-AUTH-002 · Google sign-in (OIDC)

- **ที่มา:** "Google OAuth" · **Priority:** Should · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) โค้ด `internal/auth/google.go` · 🔑 ต้องมี `GOOGLE_CLIENT_ID`/`GOOGLE_CLIENT_SECRET` · ยังไม่ได้ทดสอบกับ Google จริง และยังไม่พบ automated test ของ flow นี้ใน repo
- **รายละเอียด:** เข้าสู่ระบบด้วย Google OIDC แบบ PKCE + nonce เก็บ state ใน cookie ที่เข้ารหัส เป็นแบบ invitation-only เว้นแต่ตั้ง `ALLOW_SIGNUP=true` และจำกัดโดเมนได้ด้วย `GOOGLE_ALLOWED_DOMAINS`
- **Acceptance criteria:**
  1. **Given** ตั้งค่า Google client แล้ว และอีเมล Google ตรงกับผู้ใช้ที่ได้รับเชิญ **When** ทำ flow `/api/v1/auth/google/start` → `/api/v1/auth/google/callback` **Then** ได้ session ใหม่ที่ `auth_method = google` และมีแถวใน `oauth_identities`
  2. **Given** `ALLOW_SIGNUP=false` และอีเมลนี้ไม่มีบัญชี **When** callback กลับมา **Then** ระบบปฏิเสธและไม่สร้างผู้ใช้ใหม่
  3. **Given** state หรือ nonce ไม่ตรงกับที่ออกไป **When** callback กลับมา **Then** ระบบปฏิเสธและบันทึก audit

#### FR-AUTH-003 · TOTP two-factor authentication

- **ที่มา:** "Two-Factor Authentication" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestTwoFactorFlow`, `TestTOTPRFC6238Vectors`, `TestVerifyTOTPSkewAndStep`, `TestRecoveryCodes`
- **รายละเอียด:** 2FA แบบ TOTP (RFC 6238) มี replay guard ด้วย step ล่าสุดที่ยอมรับ มี recovery code 10 ชุด (hash ด้วย argon2id ใช้ได้ครั้งเดียว) และ secret เข้ารหัสด้วย keyring
- **Acceptance criteria:**
  1. **Given** ผู้ใช้เปิด 2FA แล้ว **When** ล็อกอินด้วยรหัสผ่านถูกต้อง **Then** ได้ `mfa_required: true` และ `GET /me` ได้ 401 `mfa_required` จนกว่าจะยืนยันโค้ด
  2. **Given** โค้ด TOTP ของ step ที่ใช้ไปแล้ว **When** เรียก `POST /api/v1/auth/mfa/verify` **Then** ได้ 401 `invalid_code`
  3. **Given** recovery code ที่เคยใช้แล้ว **When** ใช้ซ้ำ **Then** ได้ 401 และ secret ในฐานข้อมูลขึ้นต้นด้วย key id (`v1:`) ไม่ใช่ค่าดิบ

#### FR-AUTH-004 · Session management & CSRF

- **ที่มา:** "Session Management" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestLoginSessionLogout`, `TestCSRFAndOriginProtection`, `TestLoadDefaults` (การหมดอายุแบบ idle/absolute ยังไม่มี test เฉพาะ)
- **รายละเอียด:** session token แบบ opaque เก็บเป็น SHA-256 cookie `ds_session` (HttpOnly, SameSite=Lax, Secure) CSRF = HMAC ของ session token ใน cookie `ds_csrf` ที่ต้องส่งกลับใน `X-CSRF-Token` พร้อมตรวจ Origin; idle timeout 7 วัน absolute 30 วัน
- **Acceptance criteria:**
  1. **Given** ล็อกอินสำเร็จ **When** ตรวจตาราง `sessions` **Then** ไม่พบ token ดิบ มีเฉพาะ hash
  2. **Given** คำขอ unsafe ที่ไม่มี `X-CSRF-Token` **When** ส่ง `POST` **Then** ได้ 403 `csrf_failed`
  3. **Given** คำขอที่ `Origin` ไม่ตรงกับ `APP_URL` **When** ส่ง `POST` **Then** ได้ 403 `origin_mismatch`
  4. **Given** session ไม่ถูกใช้เกิน `SESSION_IDLE_TTL` หรืออายุเกิน `SESSION_TTL` **When** เรียก API **Then** ได้ 401 และต้องล็อกอินใหม่

#### FR-AUTH-005 · Password reset

- **ที่มา:** "Password Reset" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestPasswordResetFlow`
- **รายละเอียด:** ขอรีเซ็ตรหัสผ่านทางอีเมล (token ใช้ครั้งเดียว อายุ 1 ชั่วโมง) ตอบ 202 เสมอเพื่อกัน account enumeration และเพิกถอนทุก session เมื่อรีเซ็ตสำเร็จ
- **Acceptance criteria:**
  1. **Given** อีเมลใด ๆ ทั้งที่มีและไม่มีบัญชี **When** เรียก `POST /api/v1/auth/password/forgot` **Then** ได้ 202 และส่งอีเมลภาษาไทยเฉพาะบัญชีที่มีอยู่
  2. **Given** token ที่ถูกต้อง **When** รีเซ็ตด้วยรหัสสั้นกว่า 12 ตัว **Then** ได้ 422 `validation_failed`
  3. **Given** รีเซ็ตสำเร็จแล้ว **When** ใช้ token เดิมอีกครั้ง หรือใช้ session เดิม **Then** ได้ 400 `invalid_token` และ session เดิมทั้งหมดได้ 401

#### FR-AUTH-006 · Device / session list and revoke

- **ที่มา:** "Device Management" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestSessionsDeviceManagement`
- **รายละเอียด:** ผู้ใช้ดูรายการอุปกรณ์ที่ล็อกอิน (user agent, IP, เวลาใช้ล่าสุด) เพิกถอนรายเครื่องหรือทุกเครื่องยกเว้นเครื่องปัจจุบัน และการเปลี่ยนรหัสผ่านเพิกถอน session อื่น
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ล็อกอินจาก 2 อุปกรณ์ **When** เรียก `GET /api/v1/me/sessions` **Then** เห็น 2 รายการ
  2. **Given** อยู่บนอุปกรณ์ A **When** เรียก `POST /api/v1/me/sessions/revoke-others` **Then** ได้ `revoked: 1` อุปกรณ์ B ได้ 401 และอุปกรณ์ A ใช้งานต่อได้
  3. **Given** มี session อื่นอยู่ **When** เปลี่ยนรหัสผ่านด้วย `POST /api/v1/me/password` **Then** session อื่นได้ 401 ยกเว้น session ปัจจุบัน

#### FR-AUTH-007 · Role-based access control

- **ที่มา:** "Role-Based Access Control" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestRBACAndBrandScopedMembers`, `TestBrandIsolation`, `TestSuspendedMemberLosesAccess`
- **รายละเอียด:** คำนวณ `rbac.Access` ทุก request จาก permission ของ role (30 keys) และ brand restriction (`workspace_member_brands`) ข้อมูลนอกสิทธิ์ตอบ 404 เพื่อไม่ให้เดา id ได้
- **Acceptance criteria:**
  1. **Given** สมาชิก role `viewer` **When** สร้างแบรนด์ ดูสมาชิก หรือดู audit log **Then** ได้ 403 `forbidden`
  2. **Given** `editor` ที่ถูกจำกัดให้เห็นเฉพาะ แบรนด์ B **When** เรียกข้อมูลแบรนด์ A **Then** ได้ 404 และรายการแบรนด์มีเฉพาะ แบรนด์ B
  3. **Given** สมาชิกถูก suspend **When** เรียกข้อมูล workspace **Then** ได้ 404 ทันที

#### FR-AUTH-008 · Custom roles & permissions

- **ที่มา:** "สามารถกำหนด Custom Role และ Permission ได้" · **Priority:** Should · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestPrivilegeEscalationBlocked`, `TestCoversPreventsEscalation`
- **รายละเอียด:** สร้าง custom role ต่อ workspace จาก permission catalog โดยไม่มีใครมอบสิทธิ์ที่ตัวเองไม่มีได้ (`role_escalation`) system role แก้ไขไม่ได้ และมี last-owner protection
- **Acceptance criteria:**
  1. **Given** Owner **When** สร้าง role `team_lead` ที่มี `members.manage` **Then** ได้ 201
  2. **Given** สมาชิก `team_lead` **When** เชิญผู้อื่นเป็น `admin` หรือพยายามลบ owner **Then** ได้ 403 `role_escalation`
  3. **Given** system role `viewer` **When** แก้ไขชื่อ **Then** ได้ 403 `system_role`
  4. **Given** มีคำเชิญที่ยังรับได้ให้ custom role **When** ลบ role นั้น **Then** ได้ 409 `role_in_use` (คำเชิญที่รับแล้ว ถูกยกเลิก หรือหมดอายุไม่นับ และถูกลบไปพร้อม role) (`TestARoleAnOpenInvitationGivesCannotBeDeleted`)

#### FR-AUTH-009 · API keys

- **ที่มา:** "API Key Management" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestAPIKeysAndAIAgentLimits`
- **รายละเอียด:** API key รูปแบบ `dsk_<prefix>_<secret>` เก็บเฉพาะ SHA-256 ของ secret สิทธิ์จริง = scopes ∩ สิทธิ์ปัจจุบันของผู้สร้าง แบรนด์ = แบรนด์ของ key ∩ แบรนด์ของผู้สร้าง key จัดการทีม/role/key/ความปลอดภัยบัญชีไม่ได้ (session-only) และ key แบบ AI agent ถือ `posts.approve`, `posts.publish`, `members.manage`, `roles.manage`, `api_keys.manage` ไม่ได้
- **Acceptance criteria:**
  1. **Given** Owner สร้าง key แบบ `is_ai_agent` พร้อม scope `posts.approve` **When** เรียก `POST /api/v1/workspaces/{id}/api-keys` **Then** ได้ 422 `validation_failed`
  2. **Given** key ที่มีเฉพาะ `brands.read` **When** สร้างแบรนด์ / ดูสมาชิก / ตั้ง 2FA / เข้า workspace อื่น **Then** ได้ 403 `forbidden` / 403 `session_required` / 403 `session_required` / 404 ตามลำดับ
  3. **Given** key ถูกเพิกถอน **When** เรียก API ด้วย key นั้น **Then** ได้ 401 `invalid_api_key` ทันที และฐานข้อมูลไม่มี secret ดิบ

#### FR-AUTH-010 · Audit logs

- **ที่มา:** "Audit Logs" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestBrandCRUDAndValidation`, `TestLoginRateLimit`
- **รายละเอียด:** บันทึก actor (user/api_key/system), action, target, IP, user agent, request id ใน transaction เดียวกับการเปลี่ยนข้อมูล ดูได้ผ่าน `GET /audit-logs` (ต้องมี `audit.read`) แบบ cursor และกรองด้วย action prefix เก็บ 365 วันโดยค่าเริ่มต้น (`AUDIT_RETENTION`)
- **Acceptance criteria:**
  1. **Given** สร้าง แก้ไข และลบแบรนด์อย่างละครั้ง **When** เรียก `GET /audit-logs?action=brand.` **Then** ได้ 3 รายการ
  2. **Given** ล็อกอินผิด 10 ครั้ง **When** ตรวจ `audit_logs` **Then** มี `auth.login_failed` 10 แถว
  3. **Given** สมาชิกที่ไม่มี `audit.read` **When** เรียก audit log **Then** ได้ 403

#### FR-AUTH-011 · OAuth 2.1 authorization server for MCP clients

- **ที่มา:** "OAuth 2.0" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ระบบเป็น OAuth 2.1 authorization server ให้ ChatGPT/Claude: authorization code + PKCE `S256`, Client ID Metadata Documents (CIMD) เป็นหลัก, Protected Resource Metadata (RFC 9728), ตรวจ audience (RFC 8707), refresh token แบบ rotation, หน้า consent ให้เลือก scope และหน้าเพิกถอนการเชื่อมต่อ (OAuth ฝั่งเชื่อมบัญชีโซเชียลอยู่ใน FR-SOC-014)
- **Acceptance criteria:**
  1. **Given** ChatGPT เริ่ม authorization พร้อม PKCE **When** ผู้ใช้ consent เลือก `social:read social:draft` **Then** token ที่ออกมี `aud` = canonical MCP resource URL และมีเฉพาะ scope ที่เลือก
  2. **Given** `code_verifier` ไม่ตรง หรือ code ถูกใช้แล้ว **When** แลก token **Then** ได้ `invalid_grant`
  3. **Given** ผู้ใช้เพิกถอนการเชื่อมต่อในหน้า API & MCP **When** client ใช้ access/refresh token เดิม **Then** ได้ 401 ทันทีและมี audit

#### FR-AUTH-012 · Security notification e-mails

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) โค้ด `securityNotice` ใน `internal/auth` · ยังไม่มี test ที่ตรวจอีเมลแจ้งเตือนโดยตรง (gap)
- **รายละเอียด:** ส่งอีเมลแจ้งเตือนความปลอดภัย (ภาษาตาม locale ผู้ใช้) เมื่อเปลี่ยนรหัสผ่าน รีเซ็ตรหัสผ่าน เปิดหรือปิด 2FA ผ่าน outbox ที่เข้ารหัสเนื้อหาอีเมล
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มีอีเมล **When** เปลี่ยนรหัสผ่าน หรือเปิด/ปิด 2FA **Then** มี event `email.send` ใน `outbox_events` ที่ payload เข้ารหัส และอีเมลระบุเหตุการณ์และเวลาตาม timezone ผู้ใช้

#### FR-AUTH-013 · Authentication rate limiting

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestLoginRateLimit`, `TestMemoryLimiter`, `TestRedisLimiter`
- **รายละเอียด:** จำกัดอัตรา login (ต่อ IP และต่ออีเมล), MFA, forgot password, register, invitation และ API key ด้วย Redis fixed window (fail-open เมื่อ Redis ล่ม) ตอบ 429 พร้อม `Retry-After`
- **Acceptance criteria:**
  1. **Given** ล็อกอินผิดครบ 10 ครั้งใน 15 นาทีสำหรับอีเมลเดียว **When** ล็อกอินอีกครั้งแม้รหัสถูก **Then** ได้ 429 `rate_limited` พร้อม header `Retry-After`

#### FR-AUTH-014 · Bootstrap and invitation-only onboarding

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · คำเชิญทดสอบผ่าน helper `invite` ใน `TestRBACAndBrandScopedMembers`, `TestPrivilegeEscalationBlocked` · `api bootstrap` ยังไม่มี automated test (gap)
- **รายละเอียด:** คำสั่ง `api bootstrap` สร้าง owner/super admin, workspace และแบรนด์เริ่มต้น (ปฏิเสธเมื่อมีผู้ใช้อยู่แล้ว) ผู้ใช้ใหม่เข้าระบบผ่านลิงก์เชิญ (อายุ 7 วัน ใช้ครั้งเดียว) โดย signup ปิดเป็นค่าเริ่มต้น
- **Acceptance criteria:**
  1. **Given** ฐานข้อมูลว่าง **When** รัน `api bootstrap` ด้วย `BOOTSTRAP_EMAIL`/`BOOTSTRAP_PASSWORD` **Then** ได้ owner, workspace และแบรนด์ตามที่ระบุใน `BOOTSTRAP_BRANDS` (ว่าง = ไม่สร้างแบรนด์)
  2. **Given** มีผู้ใช้อยู่แล้ว **When** รัน bootstrap ซ้ำ **Then** คำสั่งล้มเหลวด้วย `bootstrap refused`
  3. **Given** ลิงก์เชิญที่ยอมรับไปแล้ว **When** ใช้ลิงก์ซ้ำ **Then** ได้ 404 `not_found`

#### FR-AUTH-015 · Super Admin (instance operator)

- **ที่มา:** "Super Admin" · **Priority:** MVP · **Phase:** 1 / 8
- **สถานะ:** ✅ Implemented (Phase 1) flag + ไม่มี implicit access (ออกแบบผ่าน membership) · ยังไม่มี test เฉพาะสำหรับ super admin · ⏳ Planned (Phase 8) หน้าจัดการ instance
- **รายละเอียด:** ผู้ดูแล instance (`users.is_super_admin`) แยกจาก membership และ **ไม่มีสิทธิ์เข้าถึงข้อมูล tenant โดยอัตโนมัติ** หน้าจัดการ instance (สุขภาพระบบ จำนวน workspace) เป็นงานอนาคต
- **Acceptance criteria:**
  1. **Given** super admin ที่ไม่ได้เป็นสมาชิก workspace B **When** เรียก `GET /api/v1/workspaces/{B}` **Then** ได้ 404
  2. **Given** super admin (Phase 8) **When** เปิดหน้า instance admin **Then** เห็นเฉพาะข้อมูลระดับระบบ ไม่เห็น content ของ tenant

#### FR-AUTH-016 · System role: Owner

- **ที่มา:** "Owner" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestSystemRolesUseKnownPermissions`, `TestPrivilegeEscalationBlocked`, `TestCatalogMatchesDatabase`
- **รายละเอียด:** บทบาทมาตรฐาน `owner`: มีครบ 30 permission รวม `workspace.delete` และ `billing.manage` มี last-owner protection (owner คนสุดท้ายลดสิทธิ์ตัวเองไม่ได้) (การบังคับใช้กับ endpoint ของโพสต์/คิวจะมีผลเมื่อ endpoint เหล่านั้นสร้างใน Phase 2)
- **Acceptance criteria:**
  1. **Given** system role `owner` ที่ seed โดย `00002_rbac_seed.sql` **When** เปรียบเทียบกับ `internal/rbac/catalog.go` **Then** permission ของ role ตรงกับ catalog ทุกตัว (ไม่มีขาดหรือเกิน)
  2. **Given** owner เป็นคนเดียวใน workspace **When** เปลี่ยน role ตัวเองเป็น viewer **Then** ได้ 409 `self_change`

#### FR-AUTH-017 · System role: Admin

- **ที่มา:** "Admin" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestCatalogMatchesDatabase`, `TestSystemRolesUseKnownPermissions`
- **รายละเอียด:** บทบาทมาตรฐาน `admin`: ทุก permission ยกเว้น `workspace.delete` และ `billing.manage` (การบังคับใช้กับ endpoint ของโพสต์/คิวจะมีผลเมื่อ endpoint เหล่านั้นสร้างใน Phase 2)
- **Acceptance criteria:**
  1. **Given** system role `admin` ที่ seed โดย `00002_rbac_seed.sql` **When** เปรียบเทียบกับ `internal/rbac/catalog.go` **Then** permission ของ role ตรงกับ catalog ทุกตัว (ไม่มีขาดหรือเกิน)

#### FR-AUTH-018 · System role: Manager

- **ที่มา:** "Manager" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestCatalogMatchesDatabase`, `TestSystemRolesUseKnownPermissions`
- **รายละเอียด:** บทบาทมาตรฐาน `manager`: จัดการแบรนด์ เว็บไซต์ บัญชีโซเชียล โพสต์ (draft/schedule/approve/publish/delete) คิว สื่อ แคมเปญ automation และดู audit แต่จัดการสมาชิก/role/API key/settings ไม่ได้ (การบังคับใช้กับ endpoint ของโพสต์/คิวจะมีผลเมื่อ endpoint เหล่านั้นสร้างใน Phase 2)
- **Acceptance criteria:**
  1. **Given** system role `manager` ที่ seed โดย `00002_rbac_seed.sql` **When** เปรียบเทียบกับ `internal/rbac/catalog.go` **Then** permission ของ role ตรงกับ catalog ทุกตัว (ไม่มีขาดหรือเกิน)

#### FR-AUTH-019 · System role: Editor

- **ที่มา:** "Editor" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestRBACAndBrandScopedMembers`, `TestCatalogMatchesDatabase`
- **รายละเอียด:** บทบาทมาตรฐาน `editor`: draft, schedule, delete โพสต์ จัดการสื่อและแคมเปญ ใช้ AI แต่ **ไม่มี** `posts.approve` และ `posts.publish` (การบังคับใช้กับ endpoint ของโพสต์/คิวจะมีผลเมื่อ endpoint เหล่านั้นสร้างใน Phase 2)
- **Acceptance criteria:**
  1. **Given** system role `editor` ที่ seed โดย `00002_rbac_seed.sql` **When** เปรียบเทียบกับ `internal/rbac/catalog.go` **Then** permission ของ role ตรงกับ catalog ทุกตัว (ไม่มีขาดหรือเกิน)
  2. **Given** สมาชิก role editor **When** ดู access ของตัวเองใน `GET /workspaces/{id}` **Then** ไม่มี `posts.approve` ในรายการ permission

#### FR-AUTH-020 · System role: Content Creator

- **ที่มา:** "Content Creator" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestCatalogMatchesDatabase`, `TestSystemRolesUseKnownPermissions`
- **รายละเอียด:** บทบาทมาตรฐาน `content_creator`: สร้าง/แก้ draft อัปโหลดสื่อ และใช้ AI เท่านั้น (การบังคับใช้กับ endpoint ของโพสต์/คิวจะมีผลเมื่อ endpoint เหล่านั้นสร้างใน Phase 2)
- **Acceptance criteria:**
  1. **Given** system role `content_creator` ที่ seed โดย `00002_rbac_seed.sql` **When** เปรียบเทียบกับ `internal/rbac/catalog.go` **Then** permission ของ role ตรงกับ catalog ทุกตัว (ไม่มีขาดหรือเกิน)

#### FR-AUTH-021 · System role: Reviewer

- **ที่มา:** "Reviewer" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestCatalogMatchesDatabase`, `TestSystemRolesUseKnownPermissions`
- **รายละเอียด:** บทบาทมาตรฐาน `reviewer`: อ่านข้อมูลและ `posts.approve` (อนุมัติ/ปฏิเสธ) ดู analytics (การบังคับใช้กับ endpoint ของโพสต์/คิวจะมีผลเมื่อ endpoint เหล่านั้นสร้างใน Phase 2)
- **Acceptance criteria:**
  1. **Given** system role `reviewer` ที่ seed โดย `00002_rbac_seed.sql` **When** เปรียบเทียบกับ `internal/rbac/catalog.go` **Then** permission ของ role ตรงกับ catalog ทุกตัว (ไม่มีขาดหรือเกิน)
  2. **Given** reviewer (Phase 2) **When** อนุมัติโพสต์ของแบรนด์ที่ตนเข้าถึงได้ **Then** สำเร็จ แต่สร้างหรือตั้งเวลาโพสต์ไม่ได้ (403)

#### FR-AUTH-022 · System role: Analyst

- **ที่มา:** "Analyst" · **Priority:** Should · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestCatalogMatchesDatabase`, `TestSystemRolesUseKnownPermissions`
- **รายละเอียด:** บทบาทมาตรฐาน `analyst`: อ่านข้อมูลและ `analytics.read` (การบังคับใช้กับ endpoint ของโพสต์/คิวจะมีผลเมื่อ endpoint เหล่านั้นสร้างใน Phase 2)
- **Acceptance criteria:**
  1. **Given** system role `analyst` ที่ seed โดย `00002_rbac_seed.sql` **When** เปรียบเทียบกับ `internal/rbac/catalog.go` **Then** permission ของ role ตรงกับ catalog ทุกตัว (ไม่มีขาดหรือเกิน)

#### FR-AUTH-023 · System role: Viewer

- **ที่มา:** "Viewer" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestRBACAndBrandScopedMembers`, `TestCatalogMatchesDatabase`
- **รายละเอียด:** บทบาทมาตรฐาน `viewer`: อ่านอย่างเดียว (`workspace.read`, `brands.read`, `social_accounts.read`, `posts.read`, `media.read`) (การบังคับใช้กับ endpoint ของโพสต์/คิวจะมีผลเมื่อ endpoint เหล่านั้นสร้างใน Phase 2)
- **Acceptance criteria:**
  1. **Given** system role `viewer` ที่ seed โดย `00002_rbac_seed.sql` **When** เปรียบเทียบกับ `internal/rbac/catalog.go` **Then** permission ของ role ตรงกับ catalog ทุกตัว (ไม่มีขาดหรือเกิน)

#### FR-AUTH-024 · System role: AI Agent

- **ที่มา:** "AI Agent" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestAIAgentCannotApproveOrPublish`, `TestAPIKeysAndAIAgentLimits`, `TestCatalogMatchesDatabase`
- **รายละเอียด:** บทบาทมาตรฐาน `ai_agent`: draft, จัดการสื่อ, ใช้ AI, อ่าน analytics/automation แต่ไม่มี `posts.approve`, `posts.publish`, `posts.delete`, `queue.control`, `members.manage`, `api_keys.manage` (การบังคับใช้กับ endpoint ของโพสต์/คิวจะมีผลเมื่อ endpoint เหล่านั้นสร้างใน Phase 2)
- **Acceptance criteria:**
  1. **Given** system role `ai_agent` ที่ seed โดย `00002_rbac_seed.sql` **When** เปรียบเทียบกับ `internal/rbac/catalog.go` **Then** permission ของ role ตรงกับ catalog ทุกตัว (ไม่มีขาดหรือเกิน)
  2. **Given** Access ของ role ai_agent **When** ตรวจ `posts.approve`, `posts.publish`, `posts.delete`, `queue.control` **Then** ไม่มีทุกตัว

<a id="fr-ws"></a>

### 4.2 FR-WS — Workspace & Brand Management (§6.2)

#### FR-WS-001 · Multiple workspaces

- **ที่มา:** "Multiple Workspaces" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestTenantIsolation`, `TestLoginSessionLogout`
- **รายละเอียด:** ผู้ใช้หนึ่งคนเป็นสมาชิกได้หลาย workspace สร้าง workspace ใหม่ได้ (`POST /api/v1/workspaces`) และสลับ workspace ใน UI ทุกตารางธุรกิจมี `workspace_id`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ A และ B อยู่คนละ workspace **When** B เรียก `GET /api/v1/workspaces/{A}` หรือแก้แบรนด์ของ A **Then** ได้ 404 `not_found` (ไม่ใช่ 403)
  2. **Given** ผู้ใช้ล็อกอินแล้ว **When** เรียก `GET /api/v1/me` **Then** เห็นรายการ workspace ที่เป็นสมาชิกพร้อม `role_key`

#### FR-WS-002 · Multiple brands per workspace

- **ที่มา:** "Multiple Brands" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestBrandCRUDAndValidation`, `TestIdempotencyKey`
- **รายละเอียด:** สร้าง/แก้ไข/archive/soft delete แบรนด์ได้ไม่จำกัดใน workspace slug ไม่ซ้ำภายใน workspace ค่าเริ่มต้น timezone `Asia/Bangkok` ภาษา `th`
- **Acceptance criteria:**
  1. **Given** Owner **When** สร้างแบรนด์ชื่อ แบรนด์ A **Then** ได้ 201 slug `brand-a` timezone `Asia/Bangkok`
  2. **Given** มีแบรนด์ slug เดียวกันอยู่แล้ว **When** สร้างซ้ำ **Then** ได้ 422 `validation_failed`
  3. **Given** แบรนด์ถูกลบ **When** เรียก `GET` แบรนด์นั้น **Then** ได้ 404

#### FR-WS-003 · Multiple websites per brand

- **ที่มา:** "Multiple Websites" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestBrandCRUDAndValidation`
- **รายละเอียด:** แบรนด์มีหลายเว็บไซต์ แต่ละเว็บระบุ `cms_type` (`none`, `ghost`, `wordpress`, `custom`, `rss`) URL ต้องเป็น http(s) เท่านั้น
- **Acceptance criteria:**
  1. **Given** แบรนด์ A **When** เพิ่มเว็บไซต์ `https://example.com` cms_type `ghost` **Then** ได้ 201
  2. **Given** URL เป็น `javascript:alert(1)` **When** เพิ่มเว็บไซต์ **Then** ได้ 422 `validation_failed`

#### FR-WS-004 · Multiple social accounts per brand

- **ที่มา:** "Multiple Social Accounts" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** แบรนด์เชื่อมได้หลายบัญชีต่อแพลตฟอร์ม (เช่น หลาย Facebook Page) บัญชีหนึ่งผูกกับแบรนด์เดียวใน workspace (composite FK `(brand_id, workspace_id)`)
- **Acceptance criteria:**
  1. **Given** บัญชี Facebook Page ที่เชื่อมกับ แบรนด์ A แล้ว **When** พยายามผูกบัญชีเดียวกันกับ แบรนด์ B ใน workspace เดียวกัน **Then** ระบบปฏิเสธพร้อมเหตุผล เว้นแต่ผู้ดูแลยืนยันการย้ายแบรนด์ (และบันทึก audit)
  2. **Given** แบรนด์มี IG 2 บัญชี **When** เปิด composer **Then** เลือกได้ทีละบัญชีหรือทั้งสองบัญชี

#### FR-WS-005 · Team management

- **ที่มา:** "Team Management" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestRBACAndBrandScopedMembers`, `TestPrivilegeEscalationBlocked`, `TestSuspendedMemberLosesAccess`, `TestRemovingAMemberCancelsTheInvitationsTheySent`, `TestSuspendingAMemberCancelsTheInvitationsTheySent`, `TestALoweredRoleCancelsTheInvitationsItNoLongerAllows`, `TestBrandsTakenAwayCancelTheInvitationsForThem`, `TestAChangedCustomRoleCancelsTheInvitationsItNoLongerAllows`, `TestAnInvitationIsCheckedAgainWhenItIsAccepted`
- **รายละเอียด:** เชิญสมาชิกทางอีเมล (กำหนด role และ brand restriction) ยกเลิกคำเชิญ เปลี่ยน role, suspend, นำออก ทั้งหมดอยู่ภายใต้ `members.manage` และกฎ role escalation การนำออกหรือ suspend สมาชิกจะยกเลิกคำเชิญที่สมาชิกคนนั้นส่งไว้ใน workspace นั้นและยังไม่มีคนรับด้วย (เปิดใช้สมาชิกอีกครั้งไม่คืนคำเชิญ) คำเชิญที่ยังเปิดอยู่ต้องไม่ให้สิทธิ์เกินที่ผู้ส่งให้ได้ในปัจจุบัน: การลด role หรือแบรนด์ของผู้ส่ง และการแก้ custom role ยกเลิกคำเชิญที่ผู้ส่งส่งเองไม่ได้อีกแล้ว และตอนรับคำเชิญตรวจซ้ำอีกครั้ง
- **Acceptance criteria:**
  1. **Given** Owner เชิญ editor@example.com เป็น editor จำกัดแบรนด์ B **When** ผู้รับเปิดลิงก์และตั้งรหัสผ่าน **Then** เข้าระบบได้และเห็นเฉพาะ แบรนด์ B
  2. **Given** สมาชิกถูก suspend **When** สมาชิกเรียก API ของ workspace **Then** ได้ 404
  3. **Given** สมาชิกส่งคำเชิญไว้และยังไม่มีคนรับ **When** สมาชิกถูกนำออกหรือ suspend **Then** ลิงก์ในคำเชิญนั้นใช้ไม่ได้เหมือนคำเชิญที่ถูกยกเลิก
  4. **Given** admin ส่งคำเชิญตำแหน่ง admin และ viewer ไว้ **When** admin ถูกลดเป็น role ที่ยังเชิญ viewer ได้แต่เชิญ admin ไม่ได้ **Then** เฉพาะคำเชิญตำแหน่ง admin ถูกยกเลิก

#### FR-WS-006 · Brand-specific settings

- **ที่มา:** "Brand-specific Settings" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestBrandCRUDAndValidation`
- **รายละเอียด:** แต่ละแบรนด์มีชื่อ slug สี (`#RRGGBB`) คำอธิบาย timezone ภาษาเริ่มต้น และสถานะ `active`/`archived` ของตัวเอง
- **Acceptance criteria:**
  1. **Given** Owner **When** สร้างแบรนด์ด้วยสี `blue` **Then** ได้ 422
  2. **Given** แบรนด์มี timezone `Asia/Bangkok` **When** แสดงเวลาที่ตั้งไว้ของโพสต์แบรนด์นั้น (Phase 2) **Then** แปลงตาม timezone ของแบรนด์/ผู้ใช้ตาม FR-CAL-017

#### FR-WS-007 · Brand-specific AI instructions

- **ที่มา:** "Brand-specific AI Instructions" · **Priority:** MVP · **Phase:** 1 / 5
- **สถานะ:** ✅ Implemented (Phase 1) การจัดเก็บและ validate · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 5) การนำไปใช้กับ AI
- **รายละเอียด:** เก็บ `ai_settings` ต่อแบรนด์ (system prompt, tone, audience, forbidden words, hashtag/CTA/logo rules, content guidelines, model, งบ USD/เดือน) รายละเอียดการใช้งานดู FR-AI-020..FR-AI-029
- **Acceptance criteria:**
  1. **Given** Owner **When** PATCH แบรนด์ด้วย `ai_settings.tone_of_voice = เป็นกันเอง` และ forbidden words **Then** ได้ 200 และค่าที่อ่านกลับตรงกัน
  2. **Given** `monthly_budget_thb` ติดลบหรือเกิน 10,000,000 **When** บันทึก **Then** ได้ 422

#### FR-WS-008 · Brand guidelines

- **ที่มา:** "Brand Guidelines" · **Priority:** MVP · **Phase:** 1 / 2
- **สถานะ:** ✅ Implemented (Phase 1) field ใน brand API (ยังไม่มี assertion เฉพาะใน test) · ⏳ Planned (Phase 2) แสดงใน composer
- **รายละเอียด:** เก็บแนวทางแบรนด์แบบข้อความยาว (`brands.guidelines` ≤ 8,000 ตัวอักษร) แสดงใน composer และส่งให้ AI เป็นบริบท
- **Acceptance criteria:**
  1. **Given** แบรนด์มี guidelines **When** Content Creator เปิด composer ของแบรนด์นั้น **Then** เห็นแผง guidelines ของแบรนด์ที่เลือก ไม่ใช่ของแบรนด์อื่น

#### FR-WS-009 · Brand assets (brand kit)

- **ที่มา:** "Brand Assets" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** แบรนด์มีชุด asset เช่น โลโก้หลายแบบ สี ฟอนต์ ลายน้ำ เก็บใน media library ของแบรนด์และติดแท็ก `brand_asset` ใช้ใน composer และงานสร้างโปสเตอร์
- **Acceptance criteria:**
  1. **Given** แบรนด์ A มีโลโก้ใน brand assets **When** ผู้ใช้ที่จำกัดเฉพาะ แบรนด์ B ค้นหาสื่อ **Then** ไม่เห็นโลโก้ แบรนด์ A
  2. **Given** ผู้ใช้เลือกโลโก้จาก brand assets **When** แทรกในโพสต์ **Then** บันทึก usage history ของ asset

#### FR-WS-010 · Brand-specific publishing rules

- **ที่มา:** "Brand-specific Publishing Rules" · **Priority:** MVP · **Phase:** 1 / 2
- **สถานะ:** ✅ Implemented (Phase 1) การจัดเก็บ/validate (0-10080 นาที, limit 0-1000) · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 2) การบังคับใช้
- **รายละเอียด:** เก็บ `publishing_rules` ต่อแบรนด์ (`min_interval_minutes`, `daily_post_limit`, `reels_min_lead_minutes`, `duplicate_check`, `block_expired_content`) ค่าเริ่มต้นตามกฎค่าเริ่มต้น และจะถูกบังคับใช้โดย scheduling engine
- **Acceptance criteria:**
  1. **Given** Owner **When** ตั้ง `min_interval_minutes = 20000` **Then** ได้ 422
  2. **Given** แบรนด์ตั้ง `min_interval_minutes = 120` (Phase 2) **When** ตั้งเวลาโพสต์ห่างจากโพสต์ก่อนหน้าบนบัญชีเดียวกัน 60 นาที **Then** ระบบปฏิเสธพร้อมบอกเวลาที่เร็วที่สุดที่อนุญาต

#### FR-WS-011 · Brand-specific approval workflow

- **ที่มา:** "Brand-specific Approval Workflow" · **Priority:** MVP · **Phase:** 1 / 2
- **สถานะ:** ✅ Implemented (Phase 1) การจัดเก็บ/validate · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 2) การบังคับใช้
- **รายละเอียด:** เก็บ `approval_policy` ต่อแบรนด์: `mode` (`manual`, `automatic`, `risk_based`), `levels` (0-5, ต้อง ≥ 1 ถ้าไม่ใช่ automatic), `allow_ai_self_approval` (ค่าเริ่มต้น false), `via_api_key` (`approve` ค่าเริ่มต้น หรือ `wait`, FR-APR-016) workflow ใช้ policy ของแบรนด์ของโพสต์
- **Acceptance criteria:**
  1. **Given** Owner **When** ตั้ง `approval_policy.mode = yolo` **Then** ได้ 422
  2. **Given** แบรนด์ mode `manual` levels 1 (Phase 2) **When** Content Creator กดตั้งเวลาโดยยังไม่อนุมัติ **Then** ระบบบังคับให้ส่งอนุมัติก่อน

#### FR-WS-012 · Tenant and brand data isolation

- **ที่มา:** "ทุกข้อมูลต้องแยกตาม Workspace และ Brand" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestTenantIsolation`, `TestRBACAndBrandScopedMembers`, `TestBrandIsolation`
- **รายละเอียด:** ทุก query ต้องกรองด้วย `workspace_id` และตรวจ `Access.CanAccessBrand` ข้อมูลนอกสิทธิ์ตอบ 404 composite FK บังคับว่า brand/member/website อยู่ใน workspace เดียวกัน
- **Acceptance criteria:**
  1. **Given** brand id ของ workspace A **When** ผู้ใช้ B เรียกผ่าน path ของ workspace B **Then** ได้ 404 และรายการแบรนด์ของ B ว่าง
  2. **Given** สมาชิกที่จำกัดแบรนด์ **When** เรียกเว็บไซต์ของแบรนด์ที่ไม่ได้รับสิทธิ์ **Then** ได้ 404

#### FR-WS-013 · No cross-brand publishing

- **ที่มา:** "ห้ามนำ Content ของ แบรนด์ B ไปเผยแพร่ใน Social Media ของ แบรนด์ A" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** post target ต้องเป็นบัญชีโซเชียลของแบรนด์เดียวกับโพสต์ (บังคับทั้งใน service และ composite FK `(brand_id, workspace_id)`) สื่อที่แนบต้องอยู่ใน media library ของแบรนด์เดียวกัน
- **Acceptance criteria:**
  1. **Given** โพสต์ของ แบรนด์ B **When** เพิ่ม target เป็น Facebook Page ของ แบรนด์ A ผ่าน API หรือ MCP **Then** ได้ 422 `validation_failed` (ระบุว่าบัญชีไม่ใช่ของแบรนด์เดียวกัน) และไม่มีแถวใน `post_targets` (composite FK กันอีกชั้น)
  2. **Given** สื่อของ แบรนด์ A **When** แนบในโพสต์ แบรนด์ B **Then** ได้ 422

#### FR-WS-014 · Brand ownership check before queueing and before publishing

- **ที่มา:** "ต้องตรวจสอบ Brand Ownership ที่ Backend ก่อนสร้างคิวและก่อนส่งโพสต์จริงทุกครั้ง" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ตรวจซ้ำ 2 จุด: (1) ตอนสร้าง publishing job/เข้าคิว (2) ใน worker ทันทีก่อนเรียก API ของแพลตฟอร์ม ว่า post, version, target account, credential และ media อยู่ในแบรนด์และ workspace เดียวกัน และบัญชียังเป็นของแบรนด์นั้น
- **Acceptance criteria:**
  1. **Given** job อยู่ในคิวแล้ว แต่บัญชีปลายทางถูกย้ายไปแบรนด์อื่นก่อนถึงเวลา **When** worker หยิบ job **Then** worker ไม่เรียก provider, target เป็น `FAILED` เหตุผล `brand_ownership_mismatch` และมี audit + แจ้งเตือน
  2. **Given** ข้อมูลถูกต้องทุกจุด **When** worker หยิบ job **Then** บันทึกผลการตรวจใน `publishing_logs` ก่อนเรียก provider

#### FR-WS-015 · Add brands, websites and accounts without code changes

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** MVP · **Phase:** 1 / 3
- **สถานะ:** ✅ Implemented (Phase 1) แบรนด์/เว็บไซต์ · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 3) บัญชีโซเชียล
- **รายละเอียด:** การเพิ่มแบรนด์ เว็บไซต์ และบัญชีโซเชียลทำผ่าน UI/API ทั้งหมด ไม่มีชื่อแบรนด์ hard-code ในโค้ด (ยกเว้นค่าเริ่มต้นของคำสั่ง bootstrap ที่เปลี่ยนได้ด้วย `BOOTSTRAP_BRANDS`)
- **Acceptance criteria:**
  1. **Given** ระบบที่ deploy แล้ว **When** Owner เพิ่มแบรนด์ที่สามผ่าน Dashboard **Then** ใช้งานได้ทันทีโดยไม่ต้อง deploy ใหม่

<a id="fr-soc"></a>

### 4.3 FR-SOC — Social Media Integration (§6.3)

#### FR-SOC-001 · Facebook Pages provider adapter

- **ที่มา:** "Facebook Pages" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑 Meta app (Standard Access) ของเจ้าของ
- **รายละเอียด:** adapter ผ่าน Graph API (v27.0 ณ 2026-12-21): Facebook Login → Page access token (`GET /me/accounts`), รองรับ text/link, photo, multi-photo, video (resumable upload), Reels (จำกัด 30 โพสต์ API/24 ชม.), Stories, first comment, แก้ไขโพสต์ที่แอปสร้าง, insights และ native scheduling (`published=false` + `scheduled_publish_time`) ผู้เชื่อมต้องมี task `CREATE_CONTENT` บน Page
- **Acceptance criteria:**
  1. **Given** Meta app ของเจ้าของและผู้ใช้มี role บนแอป **When** เชื่อม Facebook Page ของ แบรนด์ A **Then** บัญชีแสดงสถานะ `connected` พร้อมชื่อเพจ, scopes ที่ได้ และวันหมดอายุ token
  2. **Given** เจ้าของอนุญาตให้ทดสอบบนเพจทดสอบ **When** เผยแพร่โพสต์รูปเดียวพร้อม first comment **Then** เก็บ provider post id และ URL ใน post target และ comment ถูกสร้างหลังโพสต์สำเร็จ
  3. **Given** โควตา Reels 30/24 ชม. เต็ม **When** ตั้งเวลา Reel เพิ่ม **Then** ระบบเตือนก่อนตั้งเวลาและไม่ส่งจนกว่าโควตาว่าง

#### FR-SOC-002 · Instagram Business/Creator provider adapter

- **ที่มา:** "Instagram Business / Creator" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑 Meta app + IG Business/Creator ที่ผูก business portfolio
- **รายละเอียด:** adapter ผ่าน Instagram Platform (แนะนำ Instagram API with Unified Login): สร้าง media container → poll จน `FINISHED` → `media_publish`; รองรับ image, carousel, Reels, Stories, first comment; อ่าน `content_publishing_limit` ตอน runtime (เอกสารขัดกัน 50/100 ต่อ 24 ชม. และ 400 containers/24 ชม.); แก้ caption ไม่ได้; สื่อต้องอยู่บน URL สาธารณะ
- **Acceptance criteria:**
  1. **Given** บัญชี IG ที่เชื่อมแล้ว **When** ตั้งเวลา carousel 3 รูป **Then** ระบบตรวจ spec รูป (สัดส่วน/ขนาด) ก่อนตั้งเวลา และสร้าง signed URL ตอน dispatch
  2. **Given** โควตาที่อ่านจาก `content_publishing_limit` เหลือ 0 **When** ถึงเวลาเผยแพร่ **Then** target กลับไปรอ (ไม่ FAILED) พร้อมเหตุผล `provider_quota` และ retry หลังรอบโควตา
  3. **Given** ผู้ใช้แก้ caption ของโพสต์ IG ที่เผยแพร่แล้ว **When** กดแก้ไข **Then** UI ปิดปุ่มพร้อมเหตุผล `Instagram API ไม่รองรับการแก้ caption`

#### FR-SOC-003 · Threads provider adapter

- **ที่มา:** "Threads" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑 Meta app (Threads use case)
- **รายละเอียด:** adapter ผ่าน Threads API v1.0 (`graph.threads.com`): text, image, video, carousel ผ่าน container + `threads_publish` (เรียกซ้ำด้วย `creation_id` เดิมได้อย่างปลอดภัย) จำกัด 250 posts/24 ชม.; ไม่มี edit, ไม่มี native scheduling, ไม่มี stories, ไม่มี binary upload (ต้องใช้ URL สาธารณะ); ลบได้
- **Acceptance criteria:**
  1. **Given** timeout หลังเรียก `threads_publish` **When** worker retry **Then** ใช้ `creation_id` เดิมและได้ post id เดิม ไม่เกิดโพสต์ซ้ำ
  2. **Given** ผู้ใช้เลือก Stories สำหรับ Threads **When** เปิด composer **Then** ตัวเลือก Stories ถูกปิดพร้อมเหตุผล

#### FR-SOC-004 · X (Twitter) provider adapter

- **ที่มา:** "X (Twitter)" · **Priority:** Later · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑 ต้องได้รับอนุมัติซื้อเครดิตจากเจ้าของ
- **รายละเอียด:** adapter ผ่าน X API v2: OAuth 2.0 PKCE (ห้ามใช้ OAuth 1.0a ที่จะ retire 2027-03-31), media upload v2, `Idempotency-Key`; คิดเงินแบบ pay-per-use ($0.015/โพสต์, $0.20/โพสต์ที่มี URL ณ 2026-12-21); reply ของ self-serve ถูกจำกัด (กระทบ first comment/thread)
- **Acceptance criteria:**
  1. **Given** โพสต์ X ที่มีลิงก์ **When** ผู้ใช้กดตั้งเวลา **Then** composer แสดงค่าใช้จ่ายโดยประมาณ (USD และ THB) ก่อนยืนยัน
  2. **Given** งบ X ต่อเดือนของแบรนด์ถึงเพดาน **When** ถึงเวลาเผยแพร่ **Then** ไม่ส่ง target เป็น `PAUSED` เหตุผล `budget_exceeded` และแจ้งเตือน

#### FR-SOC-005 · TikTok provider adapter

- **ที่มา:** "TikTok" · **Priority:** Later · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑 TikTok app review/audit (อาจไม่ผ่าน)
- **รายละเอียด:** adapter ผ่าน TikTok Content Posting API: ค่าเริ่มต้นเป็นโหมด draft upload (`video.upload`) หรือ Direct Post แบบ `SELF_ONLY`; การโพสต์สาธารณะต้องผ่าน app review + Content Posting API audit (guideline ระบุว่าเครื่องมือภายในทีมไม่เป็นที่ยอมรับ); ไม่มี delete/edit/comment API และไม่มี text-only; UX ต้องทำตาม content sharing guidelines (privacy dropdown ไม่มีค่า default ฯลฯ)
- **Acceptance criteria:**
  1. **Given** แอป TikTok ยังไม่ผ่าน audit **When** ผู้ใช้เลือก TikTok เป็นปลายทาง **Then** UI แสดงว่าโพสต์จะเป็น draft/ส่วนตัวเท่านั้น และไม่มีตัวเลือก public
  2. **Given** โพสต์ TikTok ที่เผยแพร่แล้ว **When** ผู้ใช้กดลบ **Then** ปุ่มถูกปิดพร้อมเหตุผล `TikTok API ไม่รองรับการลบ`

#### FR-SOC-006 · YouTube provider adapter

- **ที่มา:** "YouTube" · **Priority:** Later · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑 Google Cloud project + OAuth verification
- **รายละเอียด:** adapter ผ่าน YouTube Data API v3: `videos.insert` (bucket แยก 100 uploads/วัน/โปรเจกต์ ใช้ร่วมทุกช่อง), `status.publishAt` (native scheduling), thumbnail, first comment (`commentThreads.insert` 50 units); ต้องตั้ง `privacyStatus` ชัดเจนเสมอ (ค่าเริ่มต้นของ API คือ public); Google OAuth verification สำหรับ sensitive scopes
- **Acceptance criteria:**
  1. **Given** โควตา upload ของโปรเจกต์ใช้ไป 100/100 วันนี้ **When** ตั้งเวลาวิดีโอเพิ่มสำหรับวันนี้ **Then** ระบบเตือนและเสนอเวลาหลังรีเซ็ตโควตา (เที่ยงคืน Pacific Time)
  2. **Given** สภาพแวดล้อม development/test **When** อัปโหลดวิดีโอทดสอบ **Then** `privacyStatus = private` เสมอ

#### FR-SOC-007 · YouTube Shorts provider adapter

- **ที่มา:** "YouTube Shorts" · **Priority:** Later · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑 เหมือน YouTube
- **รายละเอียด:** Shorts ใช้ `videos.insert` เดียวกับ YouTube ไม่มี flag แยกใน API วิดีโอแนวตั้ง/สี่เหลี่ยมความยาว ≤ 3 นาทีจะถูกจัดเป็น Shorts โดย YouTube ระบบต้อง validate สัดส่วนและความยาวก่อนติดป้าย Shorts
- **Acceptance criteria:**
  1. **Given** วิดีโอ 1080×1920 ยาว 50 วินาที **When** เลือกปลายทาง YouTube Shorts **Then** ผ่านการ validate
  2. **Given** วิดีโอแนวนอน 16:9 **When** เลือก YouTube Shorts **Then** ระบบเตือนว่าจะไม่ถูกจัดเป็น Shorts

#### FR-SOC-008 · LinkedIn provider adapter

- **ที่มา:** "LinkedIn" · **Priority:** Later · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑 Community Management API approval
- **รายละเอียด:** adapter ผ่าน LinkedIn Posts API (header `Linkedin-Version: YYYYMM`, `X-Restli-Protocol-Version: 2.0.0`): โพสต์ในนาม Company Page ต้องได้ Community Management API (นิติบุคคล), Development tier 500 calls/app/24 ชม.; ไม่มี native scheduling; ไม่มี organic carousel (ใช้ MultiImage 2-20 รูป); access token 60 วัน
- **Acceptance criteria:**
  1. **Given** API version ที่ระบบ pin ไว้ใกล้ sunset **When** ระบบตรวจรายวัน **Then** แสดงคำเตือนใน Social Accounts health และ PROGRESS.md

#### FR-SOC-009 · Pinterest provider adapter

- **ที่มา:** "Pinterest" · **Priority:** Later · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑 Pinterest Standard access
- **รายละเอียด:** adapter ผ่าน Pinterest API v5: Trial access → Pin ที่สร้างเห็นเฉพาะผู้สร้าง, ต้องขอ Standard access; รองรับ image/video/carousel 2-5 รูป, `image_url` แบบ pull; access token 30 วัน continuous refresh 60 วัน; แก้ไข Pin ยังเป็น beta
- **Acceptance criteria:**
  1. **Given** แอปอยู่ใน Trial access **When** เผยแพร่ Pin **Then** UI แจ้งว่า Pin จะมองเห็นเฉพาะผู้สร้างจนกว่าได้ Standard access

#### FR-SOC-010 · LINE Official Account provider adapter

- **ที่มา:** "LINE Official Account" · **Priority:** Later · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑 channel credentials + แพ็กเกจ OA ที่เจ้าของเลือก
- **รายละเอียด:** adapter ผ่าน LINE Messaging API: ส่งข้อความ broadcast/narrowcast ถึงเพื่อนของ OA เท่านั้น (ไม่ใช่โพสต์ feed; LINE VOOM ยุติแล้ว ก.ย. 2026) ใช้ channel credentials (ไม่ใช่ user OAuth) คิดเงินตามจำนวนผู้รับ ส่งแล้วแก้/ลบไม่ได้ ใช้ `X-Line-Retry-Key` ตั้งแต่ request แรก
- **Acceptance criteria:**
  1. **Given** OA มีเพื่อน 5,000 คน และแพ็กเกจเหลือ 3,000 ข้อความ **When** ผู้ใช้ตั้งเวลา broadcast **Then** ระบบแสดงว่าจะใช้ ~5,000 ข้อความ เกินโควตา และไม่อนุญาตให้ตั้งเวลาจนกว่าจะแก้
  2. **Given** ผู้ใช้กดส่ง broadcast **When** ก่อนยืนยัน **Then** ต้องยืนยัน 2 ชั้นพร้อมคำเตือนว่าแก้/ลบไม่ได้

#### FR-SOC-011 · Google Business Profile provider adapter

- **ที่มา:** "Google Business Profile" · **Priority:** Later · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑 GBP API access approval
- **รายละเอียด:** adapter ผ่าน `accounts.locations.localPosts` (My Business API v4): ต้องได้ API access (GBP verified ≥ 60 วัน + เว็บไซต์; quota 0 = ยังไม่อนุมัติ), ไม่มี sandbox, ไม่มี idempotency (reconcile ด้วย `localPosts.list`), โพสต์ async `PROCESSING` → `LIVE`/`REJECTED`, post-level insights ถูกยกเลิกแล้ว
- **Acceptance criteria:**
  1. **Given** quota ของโปรเจกต์เป็น 0 QPM **When** ผู้ใช้เชื่อม GBP **Then** ระบบแจ้งว่ายังไม่ได้รับอนุมัติ API access และไม่เปิดให้ตั้งเวลา

#### FR-SOC-012 · Bluesky provider adapter

- **ที่มา:** "Bluesky" · **Priority:** Later · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑 client metadata URL สาธารณะ
- **รายละเอียด:** adapter ผ่าน AT Protocol: OAuth atproto (DPoP + PAR + PKCE, client metadata URL สาธารณะ) เป็นหลัก app password เป็นโหมด dev; อัปโหลด bytes เอง; facets ใช้ UTF-8 byte offset (สำคัญกับภาษาไทย); กันซ้ำด้วย `rkey` ที่กำหนดเอง; โพสต์ทุกอย่างเป็นสาธารณะ
- **Acceptance criteria:**
  1. **Given** แคปชันภาษาไทยที่มีลิงก์และ hashtag **When** สร้าง facets **Then** byte offset ถูกต้องตาม UTF-8 และลิงก์คลิกได้ถูกตำแหน่ง
  2. **Given** retry หลัง timeout **When** ส่ง `createRecord` ด้วย `rkey` เดิม **Then** ไม่เกิดโพสต์ซ้ำ

#### FR-SOC-013 · Mastodon provider adapter

- **ที่มา:** "Mastodon" · **Priority:** Later · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** adapter ผ่าน Mastodon REST: ลงทะเบียน app แยกต่อ instance (`POST /api/v1/apps`), OAuth authorization code (ไม่มี refresh token), `Idempotency-Key` (เก็บ 1 ชม.), `scheduled_at` (≥ 5 นาที), media async (202/206), อ่านข้อจำกัดจาก `GET /api/v2/instance`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ระบุโดเมน instance ใหม่ **When** เชื่อมบัญชี **Then** ระบบลงทะเบียน app ของ instance นั้นครั้งเดียวและ cache client credentials (เข้ารหัส)
  2. **Given** instance จำกัด 500 ตัวอักษร **When** เขียนแคปชัน 600 ตัวอักษร **Then** character counter แจ้งเกินตามค่าของ instance

#### FR-SOC-014 · OAuth connection flow for social accounts

- **ที่มา:** "OAuth Connection" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑 app credentials ของแต่ละแพลตฟอร์ม
- **รายละเอียด:** เชื่อมบัญชีผ่าน OAuth ของแต่ละแพลตฟอร์ม (หรือ channel credentials สำหรับ LINE) ด้วย state ที่เข้ารหัส + PKCE เมื่อแพลตฟอร์มรองรับ ขอ scope น้อยที่สุดที่จำเป็น แสดง scope ที่ได้จริงหลังเชื่อม และจัดการกรณีผู้ใช้ปฏิเสธ/ได้ scope ไม่ครบ
- **Acceptance criteria:**
  1. **Given** ผู้ใช้มี `social_accounts.manage` ในแบรนด์ A **When** กดเชื่อม Facebook และอนุมัติครบ **Then** สร้าง `social_accounts` ผูกแบรนด์ A และ token เก็บเข้ารหัสใน `social_credentials` พร้อม audit `social_account.connect`
  2. **Given** ผู้ใช้กดยกเลิกที่หน้า consent หรือได้ scope ไม่ครบ **When** callback กลับมา **Then** ไม่สร้างบัญชี (หรือสร้างเป็นสถานะ `needs_attention`) และแสดงข้อความภาษาไทยว่าขาด scope ใด
  3. **Given** `state` ไม่ตรงหรือหมดอายุ **When** callback กลับมา **Then** ปฏิเสธและบันทึก audit

#### FR-SOC-015 · Token refresh

- **ที่มา:** "Token Refresh" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** refresh token ก่อนหมดอายุตามกติกาแต่ละแพลตฟอร์ม แบบ single-flight ต่อบัญชี (distributed lock) เพื่อกัน rotating refresh token แข่งกันระหว่าง worker บันทึก token ใหม่แบบเข้ารหัสใน transaction
- **Acceptance criteria:**
  1. **Given** worker 2 ตัวพบว่า token ของบัญชีเดียวกันใกล้หมดอายุพร้อมกัน **When** ทั้งคู่พยายาม refresh **Then** มีการเรียก refresh endpoint เพียงครั้งเดียว และทั้งสองใช้ token ใหม่
  2. **Given** refresh ล้มเหลวด้วย `invalid_grant` **When** ระบบประมวลผล **Then** บัญชีเป็น `reauth_required`, target ที่รอส่งของบัญชีนั้นเป็น `PAUSED` และแจ้งเตือน owner

#### FR-SOC-016 · Token expiration tracking

- **ที่มา:** "Token Expiration" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** เก็บวันหมดอายุของ access/refresh token (หรือ `unknown` ถ้าแพลตฟอร์มไม่บอก เช่น Mastodon) แสดงใน Social Accounts และ Dashboard และส่ง trigger `Token Expiring` ล่วงหน้า (ค่าเริ่มต้น 7 วันและ 1 วัน)
- **Acceptance criteria:**
  1. **Given** token ของ Instagram จะหมดอายุใน 6 วันและ refresh อัตโนมัติไม่ได้ **When** job ตรวจรายวันทำงาน **Then** สร้าง notification ถึงผู้มี `social_accounts.manage` และ widget Token Expiration แสดงบัญชีนี้

#### FR-SOC-017 · Account validation & health check

- **ที่มา:** "Account Validation" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** ตรวจความถูกต้องของบัญชีตอนเชื่อมและเป็นระยะ: token ใช้ได้, scope ครบ, สิทธิ์บนเพจ (เช่น `CREATE_CONTENT`), ประเภทบัญชี (IG ต้องเป็น Business/Creator), โควตาคงเหลือ ผลเป็น health status (`ok`, `warning`, `reauth_required`, `error`)
- **Acceptance criteria:**
  1. **Given** บัญชี Instagram ส่วนตัว (ไม่ใช่ Business/Creator) **When** ผู้ใช้พยายามเชื่อม **Then** ระบบปฏิเสธพร้อมวิธีเปลี่ยนประเภทบัญชี
  2. **Given** ผู้ใช้ถูกถอดสิทธิ์ admin ออกจาก Facebook Page **When** health check รอบถัดไป **Then** สถานะเป็น `error` และ target ที่รอส่งถูก `PAUSED`

#### FR-SOC-018 · Capability matrix

- **ที่มา:** "สร้าง Capability Matrix สำหรับแต่ละ Platform" · **Priority:** MVP · **Phase:** 2-3
- **สถานะ:** ⏳ Planned (Phase 2 โครงสร้าง / Phase 3 ข้อมูลจริง) · เอกสารวิจัยเสร็จแล้วใน `docs/research/`
- **รายละเอียด:** มี capability matrix แบบ machine-readable ต่อ provider (และต่อประเภทบัญชี/โหมดการเข้าถึง) ครอบคลุม OAuth, token refresh/expiration, account validation, text, image, video, carousel, reels, stories, first comment, analytics, delete, edit, rate limits, pricing, app review พร้อมวันที่ตรวจสอบล่าสุดและลิงก์เอกสารทางการ เนื้อหาสาธารณะอยู่ใน [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md)
- **Acceptance criteria:**
  1. **Given** provider Threads **When** อ่าน capability `post_edit` **Then** ได้ `not_supported` พร้อมเหตุผลและ URL แหล่งอ้างอิง
  2. **Given** มีการเพิ่ม provider ใหม่ **When** รัน test **Then** test fail ถ้า provider ไม่ประกาศ capability ครบทุกรายการ

#### FR-SOC-019 · Disable unsupported features with reason

- **ที่มา:** "หาก API ไม่รองรับฟีเจอร์ใด ให้ปิดฟีเจอร์นั้นใน UI พร้อมแสดงเหตุผล" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** UI อ่าน capability ของบัญชีที่เลือกแล้วปิดตัวเลือกที่ไม่รองรับพร้อม tooltip/ข้อความภาษาไทยที่บอกเหตุผล (เช่น `Threads API ไม่รองรับ Stories`) API ฝั่ง backend ต้องปฏิเสธคำขอเดียวกันด้วย 422 แม้ UI จะถูกข้าม
- **Acceptance criteria:**
  1. **Given** ผู้ใช้เลือกบัญชี Threads และ Instagram **When** เปิดแท็บ Stories **Then** Stories เลือกได้เฉพาะ Instagram และ Threads แสดงเหตุผลที่ปิด
  2. **Given** client ส่งคำขอ first comment สำหรับ TikTok ตรงไปที่ API **When** backend ตรวจ **Then** ได้ 422 `capability_not_supported`

#### FR-SOC-020 · No assumed capabilities

- **ที่มา:** "ห้ามสมมติว่า API รองรับทุกฟังก์ชัน" · **Priority:** MVP · **Phase:** 2-3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** capability ที่ยังไม่ยืนยัน (`UNVERIFIED`) ถือว่าไม่รองรับจนกว่าจะทดสอบกับเอกสารทางการ/บัญชีทดสอบ และค่าจากแพลตฟอร์มที่เปลี่ยนได้ (เช่นโควตา IG) ต้องอ่านตอน runtime ไม่ hard-code
- **Acceptance criteria:**
  1. **Given** capability ของ Bluesky `post_edit` เป็น `UNVERIFIED` **When** ผู้ใช้เปิดโพสต์ Bluesky ที่เผยแพร่แล้ว **Then** ปุ่มแก้ไขถูกปิดพร้อมเหตุผล `ยังไม่ได้ยืนยันว่า API รองรับ`

#### FR-SOC-021 · Official APIs only, no browser automation

- **ที่มา:** "ใช้ Official API เท่านั้น", "ห้ามใช้ Browser Automation เพื่อหลีกเลี่ยงข้อจำกัดของ API" · **Priority:** MVP · **Phase:** 1-3
- **สถานะ:** ⏳ Planned (Phase 3) เป็นข้อบังคับการ review · ปัจจุบันไม่มี dependency ประเภทนี้ใน `go.mod`
- **รายละเอียด:** adapter ทุกตัวเรียกเฉพาะ endpoint ที่มีในเอกสารทางการ ห้ามใช้ headless browser, scraping, unofficial/private API หรือการเลียนแบบแอปมือถือ dependency ประเภท browser automation ห้ามอยู่ใน go.mod/package ของ worker
- **Acceptance criteria:**
  1. **Given** code review ของ adapter ใหม่ **When** ตรวจ endpoint ที่เรียก **Then** ทุก endpoint มีลิงก์เอกสารทางการใน SOCIAL_API_MATRIX.md หรือ docs/research
  2. **Given** CI ตรวจ dependency **When** พบ library browser automation (เช่น chromedp, playwright) ใน Go module **Then** CI fail

#### FR-SOC-022 · Provider adapter interface & mock provider separation

- **ที่มา:** "ออกแบบ Provider Adapter สำหรับแต่ละแพลตฟอร์ม" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2) (Mock Provider 🧪)
- **รายละเอียด:** interface เดียวสำหรับทุก provider (connect, refresh, validate, capabilities, publish, get status, list recent for reconciliation, delete, edit, insights) Mock Provider 🧪 อยู่ใน package แยก เปิดได้เฉพาะ `APP_ENV != production` หรือ workspace ที่ติดป้าย test และโพสต์ที่ส่งผ่าน mock ถูกติดป้าย 🧪 ใน UI
- **Acceptance criteria:**
  1. **Given** `APP_ENV=production` **When** ผู้ใช้พยายามเพิ่มบัญชี Mock **Then** ระบบไม่แสดง provider Mock และ API ปฏิเสธ
  2. **Given** โพสต์ที่ส่งผ่าน Mock Provider **When** แสดงใน Published **Then** มีป้าย `🧪 Mock` ชัดเจนและไม่นับใน analytics จริง

#### FR-SOC-023 · Text publishing capability

- **ที่มา:** "Text Publishing" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** รองรับโพสต์ข้อความล้วนเฉพาะแพลตฟอร์มที่รองรับ (FB, Threads, X, LinkedIn, Bluesky, Mastodon, LINE, GBP) แพลตฟอร์มที่ไม่รองรับ text-only (IG, TikTok, Pinterest, YouTube) ต้องบังคับให้มีสื่อ
- **Acceptance criteria:**
  1. **Given** โพสต์ข้อความล้วน **When** เลือกปลายทาง Instagram **Then** ระบบแจ้งว่าต้องแนบรูปหรือวิดีโออย่างน้อย 1 ชิ้นก่อนตั้งเวลา

#### FR-SOC-024 · Image publishing capability

- **ที่มา:** "Image Publishing" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** รองรับโพสต์รูปตาม spec ของแต่ละแพลตฟอร์ม (format, ขนาดไฟล์, สัดส่วน) validate ก่อนตั้งเวลาโดยอ่าน spec จาก capability matrix
- **Acceptance criteria:**
  1. **Given** รูป PNG ขนาดเกินกว่าที่ Instagram รับ **When** ตั้งเวลาโพสต์ IG **Then** ระบบปฏิเสธพร้อมเสนอให้บีบอัด/แปลงไฟล์ (FR-MED-011)

#### FR-SOC-025 · Video publishing capability

- **ที่มา:** "Video Publishing" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** รองรับวิดีโอตาม spec (codec, ความยาว, ขนาด) ของแต่ละแพลตฟอร์ม รวม async processing (poll สถานะ container/job) และ timeout ที่เหมาะสมต่อแพลตฟอร์ม
- **Acceptance criteria:**
  1. **Given** วิดีโอยาวเกินขีดจำกัดของแพลตฟอร์มปลายทาง **When** ตั้งเวลา **Then** ได้ข้อความบอกความยาวสูงสุดที่อนุญาตของแพลตฟอร์มนั้น

#### FR-SOC-026 · Carousel publishing capability

- **ที่มา:** "Carousel Publishing" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** รองรับ carousel/multi-image ตามจำนวนที่แต่ละแพลตฟอร์มรับ (เช่น IG/Threads carousel, FB multi-photo, LinkedIn MultiImage 2-20, Pinterest 2-5, X ≤ 4 รูปต่อโพสต์ตามที่ matrix ระบุ)
- **Acceptance criteria:**
  1. **Given** carousel 12 รูป **When** เลือกปลายทางที่รับได้ไม่เกิน 10 **Then** ระบบแจ้งจำนวนสูงสุดของปลายทางนั้น

#### FR-SOC-027 · Reels publishing capability

- **ที่มา:** "Reels Publishing" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** รองรับ Reels บน Facebook (จำกัด 30 โพสต์ API/24 ชม.) และ Instagram พร้อมกฎค่าเริ่มต้น ที่ต้องตั้งเวลาล่วงหน้า ≥ 45 นาที (FR-SCH-018)
- **Acceptance criteria:**
  1. **Given** Reel สำหรับ FB และ IG **When** ตั้งเวลา **Then** ระบบตรวจสัดส่วน 9:16, ความยาว และโควตา Reels ก่อนบันทึก

#### FR-SOC-028 · Stories publishing capability

- **ที่มา:** "Stories Publishing" · **Priority:** Should · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** รองรับ Stories เฉพาะแพลตฟอร์มที่ API รองรับ (Facebook Page, Instagram) แพลตฟอร์มอื่นปิดตัวเลือก
- **Acceptance criteria:**
  1. **Given** ผู้ใช้เลือก Stories **When** ปลายทางเป็น Instagram **Then** ตั้งเวลาได้และไม่มี caption field (ตามข้อจำกัดของ Stories)

#### FR-SOC-029 · First comment capability

- **ที่มา:** "First Comment" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** สร้างคอมเมนต์แรกหลังโพสต์หลักสำเร็จ เฉพาะแพลตฟอร์มที่รองรับ (FB, IG, YouTube, LinkedIn, Bluesky/Mastodon แบบ reply; X ขึ้นกับกฎ summon) ถ้าโพสต์หลักสำเร็จแต่ comment ล้มเหลว ให้แยกสถานะและ retry เฉพาะ comment
- **Acceptance criteria:**
  1. **Given** โพสต์ IG สำเร็จแต่ first comment ล้มเหลว **When** ระบบประมวลผล **Then** post target เป็น `PUBLISHED` พร้อมคำเตือน `first_comment_failed` และปุ่ม retry เฉพาะคอมเมนต์ ไม่โพสต์หลักซ้ำ

#### FR-SOC-030 · Analytics capability per provider

- **ที่มา:** "Analytics" · **Priority:** Later · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** ระบุว่า provider ให้ metric ใดได้บ้าง (post-level/account-level) ตาม matrix เช่น GBP ไม่มี post-level insights แล้ว และ metric ของ Meta หลายตัวถูก deprecate รายละเอียดการแสดงผลดู FR-ANL
- **Acceptance criteria:**
  1. **Given** provider ไม่ให้ metric `saves` **When** แสดง analytics ของโพสต์นั้น **Then** แสดง `N/A` พร้อม tooltip เหตุผล

#### FR-SOC-031 · Post deletion capability

- **ที่มา:** "Post Deletion" · **Priority:** Should · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** ลบโพสต์ที่เผยแพร่แล้วผ่าน API เฉพาะแพลตฟอร์มที่รองรับ (เช่น FB, Threads, X, YouTube, LinkedIn, Pinterest, Mastodon, Bluesky, GBP; IG เฉพาะบาง setup; TikTok/LINE ไม่ได้) ต้องยืนยันและมี permission `posts.delete`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้มี `posts.delete` และโพสต์อยู่บน Threads **When** กดลบและยืนยัน **Then** เรียก API ลบ บันทึก audit และสถานะ target เป็น `deleted_on_provider` (ประวัติยังอยู่)
  2. **Given** โพสต์บน LINE OA **When** กดลบ **Then** ปุ่มถูกปิดพร้อมเหตุผล

#### FR-SOC-032 · Post editing capability

- **ที่มา:** "Post Editing" · **Priority:** Should · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** แก้ไขโพสต์ที่เผยแพร่แล้วเฉพาะที่ API รองรับ (เช่น FB เฉพาะโพสต์ที่แอปสร้าง, YouTube, Mastodon; IG/Threads/TikTok/LINE ไม่ได้) การแก้ไขสร้าง version ใหม่และต้องผ่าน approval ตาม policy
- **Acceptance criteria:**
  1. **Given** โพสต์ Facebook ที่สร้างโดย Dream Social **When** แก้ข้อความหลังเผยแพร่ **Then** ต้องอนุมัติเวอร์ชันใหม่ก่อน แล้วระบบเรียก API แก้ไขและบันทึกประวัติ

#### FR-SOC-033 · Rate limit awareness

- **ที่มา:** "Rate Limits" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** เก็บและบังคับ rate limit/โควตาต่อ provider, ต่อแอป, ต่อบัญชี (เช่น IG publishing limit, Threads 250/24 ชม., YouTube 100 uploads/วัน, LinkedIn 500 calls/วัน) ทั้งก่อนตั้งเวลา (คำเตือน) และตอนส่ง (รอ/เลื่อน) อ่านค่า header/endpoint โควตาเมื่อแพลตฟอร์มมีให้
- **Acceptance criteria:**
  1. **Given** ได้ 429 พร้อม `Retry-After: 120` จาก provider **When** worker ประมวลผล **Then** เลื่อน retry ไม่น้อยกว่า 120 วินาทีและไม่นับเป็นความล้มเหลวถาวร

#### FR-SOC-034 · API pricing awareness

- **ที่มา:** "API Pricing" · **Priority:** Should · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** เก็บราคาต่อการเรียกของ provider ที่คิดเงิน (X ต่อโพสต์, LINE ต่อผู้รับ) พร้อมวันที่มีผล แสดงค่าใช้จ่ายโดยประมาณก่อนยืนยันและบันทึกต้นทุนจริงใน `api_usage` (THB และสกุลเงินต้นทาง)
- **Acceptance criteria:**
  1. **Given** โพสต์ X ที่มี URL และราคาในตาราง = $0.20 **When** ผู้ใช้กดตั้งเวลา **Then** เห็นค่าใช้จ่ายโดยประมาณและอัตราแลกเปลี่ยนที่ใช้ พร้อมวันที่ราคาอ้างอิง

#### FR-SOC-035 · App review status tracking

- **ที่มา:** "App Review Requirements" · **Priority:** Should · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** บันทึกสถานะการอนุมัติของแอปต่อ provider ต่อ workspace (เช่น Meta Standard/Advanced Access, TikTok audit, GBP API access, LinkedIn CM tier, Pinterest Trial/Standard, Google OAuth verification) และจำกัดฟีเจอร์ตามสถานะ เช่น TikTok ที่ยังไม่ผ่าน audit = private เท่านั้น
- **Acceptance criteria:**
  1. **Given** Pinterest app อยู่ใน Trial **When** ผู้ใช้เผยแพร่ Pin **Then** UI แจ้งว่า Pin เห็นเฉพาะผู้สร้าง และ capability `public_post` เป็น `restricted`

#### FR-SOC-036 · Bring-your-own platform app credentials per workspace

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) · 🔑
- **รายละเอียด:** เก็บ app credentials ของแพลตฟอร์ม (เช่น Meta App ID/Secret, X client, TikTok client key, Google OAuth client, LINE channel) ต่อ workspace แบบเข้ารหัส เพื่อรองรับ self-hosted และ SaaS (Meta Mode A เป็นค่าเริ่มต้น) มี onboarding wizard อธิบายขั้นตอนสร้างแอป
- **Acceptance criteria:**
  1. **Given** workspace ที่ยังไม่ตั้งค่า Meta app **When** ผู้ใช้กดเชื่อม Facebook **Then** ระบบพาไปหน้าตั้งค่า app credentials พร้อมคำแนะนำ ไม่แสดง error ทางเทคนิค
  2. **Given** บันทึก app secret **When** ตรวจฐานข้อมูลและ log **Then** secret ถูกเข้ารหัสด้วย keyring และไม่ปรากฏใน log

<a id="fr-cmp"></a>

### 4.4 FR-CMP — Post Composer (§6.4)

#### FR-CMP-001 · Select multiple social accounts

- **ที่มา:** "เลือกหลาย Social Accounts" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** เลือกบัญชีปลายทางหลายบัญชีจากแบรนด์เดียวกันในโพสต์เดียว แต่ละบัญชีกลายเป็น post target ที่มีสถานะของตัวเอง แสดงเฉพาะบัญชีของแบรนด์ที่ผู้ใช้มีสิทธิ์
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่จำกัดเฉพาะ แบรนด์ A **When** เปิดตัวเลือกบัญชี **Then** เห็นเฉพาะบัญชีของ แบรนด์ A
  2. **Given** เลือก FB Page, IG และ Threads **When** บันทึก draft **Then** มี post target 3 รายการสถานะ `DRAFT`

#### FR-CMP-002 · Central caption

- **ที่มา:** "เขียนแคปชันกลาง" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** เขียนแคปชันกลางครั้งเดียวและใช้กับทุกปลายทางที่ไม่ได้ปรับแยก
- **Acceptance criteria:**
  1. **Given** มี 3 ปลายทางที่ไม่ได้ปรับแยก **When** แก้แคปชันกลาง **Then** preview ทั้ง 3 แสดงข้อความใหม่

#### FR-CMP-003 · Per-platform caption override

- **ที่มา:** "แยกแคปชันรายแพลตฟอร์ม" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ปรับแคปชันเฉพาะแพลตฟอร์ม/บัญชีได้ (override) และกลับไปใช้แคปชันกลางได้ แสดงชัดว่าปลายทางใดถูก override
- **Acceptance criteria:**
  1. **Given** ปลายทาง X ถูก override **When** แก้แคปชันกลาง **Then** แคปชันของ X ไม่เปลี่ยนและมีป้าย `ปรับแยก`

#### FR-CMP-004 · Character counter per platform

- **ที่มา:** "Character Counter" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** นับตัวอักษรตามกติกาของแต่ละแพลตฟอร์ม (เช่น X นับ URL แบบคงที่และอักขระบางกลุ่มเป็น 2, Bluesky นับ grapheme, Mastodon ตามค่า instance) รองรับภาษาไทยที่มีสระ/วรรณยุกต์ถูกต้อง เกินขีดจำกัดตั้งเวลาไม่ได้
- **Acceptance criteria:**
  1. **Given** ข้อความภาษาไทยพร้อมวรรณยุกต์ **When** พิมพ์ในแคปชัน **Then** ตัวนับแสดงค่าตามกติกาแต่ละแพลตฟอร์มที่บันทึกใน capability matrix และ unit test ครอบคลุมกรณีภาษาไทย/emoji/URL
  2. **Given** แคปชันเกินขีดจำกัดของ Threads **When** กดตั้งเวลา **Then** ปุ่มถูกปิดและแสดงจำนวนที่เกิน

#### FR-CMP-005 · Emoji picker

- **ที่มา:** "Emoji Picker" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ตัวเลือก emoji ที่ค้นหาได้และแทรก ณ ตำแหน่ง cursor ใช้งานด้วยคีย์บอร์ดได้
- **Acceptance criteria:**
  1. **Given** cursor อยู่กลางข้อความ **When** เลือก emoji **Then** emoji ถูกแทรกที่ตำแหน่ง cursor และตัวนับอัปเดต

#### FR-CMP-006 · Hashtag manager

- **ที่มา:** "Hashtag Manager" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** บันทึกชุด hashtag ต่อแบรนด์ แทรกด้วยคลิก แจ้งเตือนเมื่อเกินจำนวนที่แพลตฟอร์มแนะนำ/จำกัด และใช้ hashtag rules ของแบรนด์
- **Acceptance criteria:**
  1. **Given** แบรนด์มีชุด hashtag `#TCAS70` **When** ผู้ใช้กดแทรกชุดนี้ **Then** hashtag ถูกเพิ่มท้ายแคปชันโดยไม่ซ้ำกับที่มีอยู่

#### FR-CMP-007 · Mentions when supported

- **ที่มา:** "Mention เมื่อ API รองรับ" · **Priority:** Later · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** รองรับการ mention เฉพาะแพลตฟอร์มที่ API รองรับ (เช่น Bluesky facets, Mastodon, X) แพลตฟอร์มอื่นแสดงเป็นข้อความธรรมดาพร้อมคำเตือน
- **Acceptance criteria:**
  1. **Given** ผู้ใช้พิมพ์ `@handle` สำหรับปลายทางที่ไม่รองรับ mention **When** ดู preview **Then** มีคำเตือนว่าจะไม่เป็นลิงก์ mention

#### FR-CMP-008 · URL preview

- **ที่มา:** "URL Preview" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ดึง Open Graph ของลิงก์ (ผ่าน URL fetcher ที่ป้องกัน SSRF) แสดง preview ใน composer ตามลักษณะที่แต่ละแพลตฟอร์มจะแสดง
- **Acceptance criteria:**
  1. **Given** ลิงก์บทความ example.com **When** วางในแคปชัน **Then** แสดงชื่อเรื่อง รูป และคำอธิบายจาก OG tags
  2. **Given** ลิงก์ชี้ไป `http://169.254.169.254/` **When** วางในแคปชัน **Then** ระบบปฏิเสธการดึง (SSRF protection) และไม่แสดง preview

#### FR-CMP-009 · UTM builder

- **ที่มา:** "UTM Builder" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** เติม `utm_source`, `utm_medium`, `utm_campaign` (และ content/term) ให้ลิงก์อัตโนมัติต่อแพลตฟอร์ม มีค่าเริ่มต้นต่อแบรนด์/แคมเปญ
- **Acceptance criteria:**
  1. **Given** ค่าเริ่มต้น utm_medium = social และแคมเปญ `tcas70` **When** เผยแพร่ไป FB และ IG **Then** ลิงก์ของแต่ละปลายทางมี `utm_source` เป็นชื่อแพลตฟอร์มนั้น

#### FR-CMP-010 · Image upload

- **ที่มา:** "Image Upload" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** อัปโหลดรูป (drag & drop/เลือกไฟล์/เลือกจาก media library) ตรวจ file type จาก magic bytes และขนาดสูงสุด
- **Acceptance criteria:**
  1. **Given** ไฟล์ `.jpg` ที่เนื้อในเป็น HTML **When** อัปโหลด **Then** ถูกปฏิเสธด้วย 422 `unsupported_media_type`

#### FR-CMP-011 · Video upload

- **ที่มา:** "Video Upload" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** อัปโหลดวิดีโอแบบ resumable/multipart ไป S3 พร้อม progress และอ่าน metadata (ความยาว ความละเอียด codec) ด้วย FFmpeg/ffprobe
- **Acceptance criteria:**
  1. **Given** วิดีโอ 200MB **When** อัปโหลดแล้วเน็ตหลุดกลางทาง **Then** อัปโหลดต่อได้โดยไม่เริ่มใหม่ทั้งหมด

#### FR-CMP-012 · Multiple images

- **ที่มา:** "Multiple Images" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** แนบหลายรูปในโพสต์เดียวและจัดลำดับด้วย drag & drop ภายในขีดจำกัดของปลายทาง
- **Acceptance criteria:**
  1. **Given** แนบ 4 รูป **When** ลากรูปที่ 4 ไปเป็นรูปแรก **Then** ลำดับใน preview และที่ส่งไปแพลตฟอร์มเปลี่ยนตาม

#### FR-CMP-013 · Carousel composer

- **ที่มา:** "Carousel" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สร้าง carousel (รูป/วิดีโอผสมตามที่แพลตฟอร์มรองรับ) และตรวจจำนวน/สัดส่วนต่อปลายทาง
- **Acceptance criteria:**
  1. **Given** carousel ที่มีรูปสัดส่วนต่างกัน **When** เลือกปลายทาง IG **Then** ระบบเตือนเรื่องการ crop ตามรูปแรก

#### FR-CMP-014 · Reels composer

- **ที่มา:** "Reels" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** โหมด Reels: วิดีโอแนวตั้ง, cover/thumbnail, แคปชัน และตรวจกฎ Reels lead time ของแบรนด์
- **Acceptance criteria:**
  1. **Given** Reel ที่ตั้งเวลาอีก 30 นาที (แบรนด์ตั้ง 45 นาที) **When** กดตั้งเวลา **Then** ถูกปฏิเสธพร้อมเวลาที่เร็วที่สุดที่อนุญาต

#### FR-CMP-015 · Stories composer

- **ที่มา:** "Stories" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** โหมด Stories สำหรับ FB/IG (รูปหรือวิดีโอแนวตั้ง ไม่มีแคปชันในโพสต์)
- **Acceptance criteria:**
  1. **Given** เลือกโหมด Stories **When** เลือกปลายทาง Threads **Then** ปลายทาง Threads ถูกปิดพร้อมเหตุผล

#### FR-CMP-016 · First comment field

- **ที่มา:** "First Comment" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ช่อง first comment ต่อปลายทางที่รองรับ (เช่นใส่ลิงก์หรือ hashtag) ตามข้อจำกัดของ FR-SOC-029
- **Acceptance criteria:**
  1. **Given** ปลายทาง FB และ TikTok **When** กรอก first comment **Then** ช่องใช้ได้เฉพาะ FB และ TikTok แสดงว่าไม่รองรับ

#### FR-CMP-017 · Alt text

- **ที่มา:** "Alt Text" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** กรอก alt text ต่อรูปและส่งไปยังแพลตฟอร์มที่ API รองรับ เตือนเมื่อรูปไม่มี alt text
- **Acceptance criteria:**
  1. **Given** รูปไม่มี alt text **When** กดส่งอนุมัติ **Then** แสดงคำเตือน (ไม่บล็อก) และ reviewer เห็นคำเตือนเดียวกัน

#### FR-CMP-018 · Auto save

- **ที่มา:** "Auto Save" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** บันทึกอัตโนมัติทุกครั้งที่หยุดพิมพ์ (debounce ~2 วินาที) และก่อนออกจากหน้า แสดงสถานะ `กำลังบันทึก/บันทึกแล้ว` ป้องกันการเขียนทับเมื่อแก้พร้อมกันหลายแท็บ (optimistic concurrency)
- **Acceptance criteria:**
  1. **Given** ผู้ใช้พิมพ์แล้วปิดแท็บ **When** เปิด draft ใหม่ **Then** เนื้อหาล่าสุดยังอยู่
  2. **Given** สองแท็บแก้ draft เดียวกัน **When** แท็บที่ 2 บันทึกหลังแท็บแรก **Then** แท็บที่ 2 ได้แจ้ง conflict ไม่เขียนทับเงียบ ๆ

#### FR-CMP-019 · Drafts

- **ที่มา:** "Draft" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** โพสต์สถานะ `DRAFT` แสดงในหน้า Drafts กรองตามแบรนด์/ผู้สร้าง แก้ไขต่อได้
- **Acceptance criteria:**
  1. **Given** มี draft ของ 2 แบรนด์ **When** ผู้ใช้ที่จำกัดแบรนด์เปิดหน้า Drafts **Then** เห็นเฉพาะแบรนด์ที่ได้รับสิทธิ์

#### FR-CMP-020 · Duplicate post

- **ที่มา:** "Duplicate Post" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ทำสำเนาโพสต์ (ข้อความ สื่อ ปลายทาง) เป็น draft ใหม่ ไม่คัดลอกการอนุมัติ เวลา หรือ provider post id
- **Acceptance criteria:**
  1. **Given** โพสต์ที่ `PUBLISHED` **When** กด Duplicate **Then** ได้ draft ใหม่สถานะ `DRAFT` ไม่มีการอนุมัติติดมา

#### FR-CMP-021 · Post version history

- **ที่มา:** "Post Version History" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ทุกการเปลี่ยนแปลงที่มีนัยสำคัญสร้าง `post_versions` ใหม่ ดูความต่าง (diff) ระหว่างเวอร์ชันและกู้คืนเวอร์ชันเก่าเป็น draft ได้
- **Acceptance criteria:**
  1. **Given** โพสต์มี 3 เวอร์ชัน **When** เปิดประวัติ **Then** เห็นผู้แก้ เวลา และ diff ของข้อความ/สื่อ/ปลายทาง

#### FR-CMP-022 · Content templates

- **ที่มา:** "Content Templates" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** แม่แบบแคปชันต่อแบรนด์ที่มีตัวแปร (`{{title}}`, `{{url}}`, `{{deadline_date}}` ฯลฯ) ใช้ได้ทั้งใน composer และ automation
- **Acceptance criteria:**
  1. **Given** แม่แบบมี `{{title}}` และ `{{url}}` **When** สร้างโพสต์จากบทความด้วยแม่แบบ **Then** ตัวแปรถูกแทนค่าครบ ถ้าตัวแปรไม่มีค่าระบบแจ้งเตือนไม่ปล่อยวงเล็บค้าง

#### FR-CMP-023 · Live preview

- **ที่มา:** "Live Preview" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** preview อัปเดตทันทีขณะพิมพ์ แยกแท็บต่อแพลตฟอร์ม (ภาพประกอบใกล้เคียง ไม่ลอกเลียน UI ของแพลตฟอร์มทั้งหมด)
- **Acceptance criteria:**
  1. **Given** พิมพ์แคปชัน **When** ดู preview **Then** ข้อความใน preview เปลี่ยนภายใน 300ms

#### FR-CMP-024 · Mobile preview

- **ที่มา:** "Mobile Preview" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** มุมมอง preview ขนาดมือถือ แสดงการตัดข้อความ ("...ดูเพิ่มเติม") และการ crop รูปโดยประมาณ
- **Acceptance criteria:**
  1. **Given** แคปชันยาว **When** เปิด mobile preview **Then** แสดงจุดที่ข้อความจะถูกตัดโดยประมาณตามแพลตฟอร์ม

#### FR-CMP-025 · Desktop preview

- **ที่มา:** "Desktop Preview" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** มุมมอง preview ขนาดเดสก์ท็อปสำหรับแพลตฟอร์มที่มีหน้าเว็บ
- **Acceptance criteria:**
  1. **Given** สลับเป็น desktop preview **When** เลือกปลายทาง FB **Then** แสดง layout แบบเดสก์ท็อป

#### FR-CMP-026 · AI caption generator in composer

- **ที่มา:** "AI Caption Generator" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** ปุ่มให้ AI สร้าง/ปรับแคปชันใน composer ตาม brand voice และข้อมูลต้นทาง (บทความ) โดยต้องแสดงว่าเป็นข้อความจาก AI และผ่าน approval ตาม policy รายละเอียดดู FR-AI-002..008
- **Acceptance criteria:**
  1. **Given** แบรนด์ตั้ง forbidden words **When** AI สร้างแคปชัน **Then** ผลลัพธ์ไม่มีคำต้องห้าม และ draft ถูกติดป้าย `AI-generated`

#### FR-CMP-027 · Publish now

- **ที่มา:** "Publish Now" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** เผยแพร่ทันที (เข้าคิวด้วยเวลาปัจจุบัน) ต้องมี `posts.publish` และผ่าน approval policy ยืนยันก่อนส่ง
- **Acceptance criteria:**
  1. **Given** editor ที่ไม่มี `posts.publish` **When** กด Publish Now **Then** ปุ่มไม่แสดงหรือ API ได้ 403
  2. **Given** owner กด Publish Now ของโพสต์ที่อนุมัติแล้ว **When** ยืนยัน **Then** post target เป็น `QUEUED` ภายใน 1 วินาที และเริ่ม `PROCESSING` ภายใน 60 วินาที

#### FR-CMP-028 · Schedule post

- **ที่มา:** "Schedule Post" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ตั้งเวลาเผยแพร่ (เลือกวันเวลาใน timezone ของผู้ใช้/แบรนด์ เก็บ UTC) ต้องมี `posts.schedule` ผ่าน rule check และ approval policy
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ timezone Asia/Bangkok เลือก 2026-12-22 09:00 **When** บันทึก **Then** ฐานข้อมูลเก็บ `2026-12-22T02:00:00Z` และแสดงกลับเป็น 09:00

#### FR-CMP-029 · Add to queue

- **ที่มา:** "Add to Queue" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** เพิ่มโพสต์ต่อท้ายคิวของบัญชี/แบรนด์ ระบบเลือกช่องเวลาถัดไปที่ว่างตาม posting slots และกฎ
- **Acceptance criteria:**
  1. **Given** คิวมี slot 09:00 และ 12:00 ที่ 09:00 ถูกใช้แล้ว **When** Add to Queue **Then** โพสต์ได้เวลา 12:00 ของวันเดียวกัน (ถ้ายังไม่ผ่านไป และผ่านกฎระยะห่าง)

#### FR-CMP-030 · Add to next available slot

- **ที่มา:** "Add to Next Available Slot" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** วางโพสต์ใน slot ว่างที่ใกล้ที่สุด (แทรกก่อนโพสต์อื่นได้) ต่างจาก Add to Queue ที่ต่อท้าย
- **Acceptance criteria:**
  1. **Given** มี slot ว่างพรุ่งนี้ 09:00 และคิวต่อท้ายอยู่วันศุกร์ **When** Add to Next Available Slot **Then** ได้เวลาพรุ่งนี้ 09:00

#### FR-CMP-031 · Save draft action

- **ที่มา:** "Save Draft" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ปุ่มบันทึก draft โดยไม่ส่งตรวจหรือตั้งเวลา
- **Acceptance criteria:**
  1. **Given** ผู้ใช้กด Save Draft **When** ระบบบันทึก **Then** สถานะ `DRAFT` และสร้างเวอร์ชันใหม่ถ้าเนื้อหาเปลี่ยน

#### FR-CMP-032 · Submit for approval

- **ที่มา:** "Submit for Approval" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ส่งเวอร์ชันปัจจุบันเข้าคิวอนุมัติ (สถานะ `PENDING_REVIEW`) พร้อมเวลาที่ต้องการ (ถ้ามี) และแจ้ง reviewer
- **Acceptance criteria:**
  1. **Given** Content Creator กด Submit for Approval **When** ระบบบันทึก **Then** สร้าง `approval_requests` ผูกกับ version id ปัจจุบัน และ reviewer ได้รับแจ้งเตือน

#### FR-CMP-033 · Recurring post

- **ที่มา:** "Recurring Post" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ตั้งโพสต์ซ้ำตามรอบ (รายวัน/สัปดาห์/เดือน หรือ RRULE) สร้าง occurrence ล่วงหน้าแบบจำกัดจำนวน และหยุดเมื่อถึงวันสิ้นสุด/เนื้อหาหมดอายุ
- **Acceptance criteria:**
  1. **Given** โพสต์ซ้ำทุกวันจันทร์ 09:00 สิ้นสุด 31 ม.ค. **When** ระบบสร้าง occurrence **Then** ไม่มี occurrence หลังวันสิ้นสุด และแต่ละ occurrence มีสถานะของตัวเอง

#### FR-CMP-034 · Schedule multiple dates

- **ที่มา:** "Schedule Multiple Dates" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** เลือกหลายวันเวลาให้โพสต์เดียวในครั้งเดียว (เช่น โพสต์ซ้ำ 3 ครั้งก่อนปิดรับ) แต่ละเวลาเป็น schedule แยกที่ตรวจกฎทีละรายการ
- **Acceptance criteria:**
  1. **Given** เลือก 3 วันเวลา ซึ่งวันหนึ่งชน blackout **When** บันทึก **Then** ระบบบันทึก 2 รายการและแจ้งว่ารายการที่ชน blackout ถูกปฏิเสธ

#### FR-CMP-035 · Pre-schedule validation against platform limits

- **ที่มา:** "ตรวจสอบข้อจำกัดของแต่ละแพลตฟอร์มก่อนอนุญาตให้ตั้งเวลา" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ก่อนตั้งเวลา/เข้าคิว ตรวจทุกปลายทาง: ความยาวข้อความ, สื่อ (ชนิด ขนาด สัดส่วน ความยาว จำนวน), capability, โควตา, สถานะบัญชี, กฎแบรนด์, วันหมดอายุ ผลรวมแสดงเป็นรายการ error/warning ต่อปลายทาง และ backend ตรวจซ้ำเสมอ
- **Acceptance criteria:**
  1. **Given** โพสต์ที่มีปัญหา 2 ปลายทาง **When** กดตั้งเวลา **Then** เห็นรายการปัญหาต่อปลายทาง และตั้งเวลาไม่ได้จนกว่า error จะหมด (warning ยืนยันผ่านได้)
  2. **Given** client ข้าม UI แล้วเรียก API ตั้งเวลาโดยตรง **When** backend ตรวจ **Then** ได้ 422 พร้อมรายละเอียดเดียวกัน

<a id="fr-cal"></a>

### 4.5 FR-CAL — Content Calendar (§6.5)

#### FR-CAL-001 · Monthly view

- **ที่มา:** "Monthly View" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ปฏิทินรายเดือนแสดงจำนวน/รายการโพสต์ต่อวัน สีตามแบรนด์/สถานะ
- **Acceptance criteria:**
  1. **Given** มีโพสต์ 5 รายการวันที่ 22 **When** เปิดเดือนธันวาคม **Then** ช่องวันที่ 22 แสดง 5 รายการ (หรือ +N เมื่อพื้นที่ไม่พอ)

#### FR-CAL-002 · Weekly view

- **ที่มา:** "Weekly View" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** มุมมองรายสัปดาห์แบบ time grid
- **Acceptance criteria:**
  1. **Given** โพสต์ตั้งเวลา 09:00 **When** เปิดสัปดาห์นั้น **Then** การ์ดอยู่ในช่อง 09:00 ตาม timezone ผู้ใช้

#### FR-CAL-003 · Daily view

- **ที่มา:** "Daily View" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** มุมมองรายวันแบบ time grid แยกตามบัญชีได้
- **Acceptance criteria:**
  1. **Given** เลือกวันวันนี้ **When** เปิด Daily **Then** เห็นโพสต์ทั้งหมดของวันเรียงตามเวลา

#### FR-CAL-004 · List view

- **ที่มา:** "List View" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** รายการโพสต์แบบตาราง เรียง/แบ่งหน้าแบบ cursor แสดงสถานะต่อปลายทาง
- **Acceptance criteria:**
  1. **Given** มีโพสต์ 300 รายการ **When** เปิด List **Then** โหลดทีละหน้าและเรียงตามเวลาได้

#### FR-CAL-005 · Queue view

- **ที่มา:** "Queue View" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** มุมมองคิวต่อบัญชี/แบรนด์ แสดง slot ว่างและโพสต์ที่รอ พร้อมสถานะ pause
- **Acceptance criteria:**
  1. **Given** คิวของ IG ถูก pause **When** เปิด Queue **Then** มีแถบแจ้งว่าคิวหยุดอยู่ และปุ่ม Resume (ถ้ามี `queue.control`)

#### FR-CAL-006 · Drag and drop

- **ที่มา:** "Drag and Drop" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ลากการ์ดโพสต์ไปวัน/เวลาใหม่ (เดสก์ท็อป) และมีทางเลือกที่ไม่ใช้การลากสำหรับ keyboard/มือถือ (WCAG 2.2 SC 2.5.7)
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ใช้คีย์บอร์ดเท่านั้น **When** เลื่อนโพสต์ **Then** ทำได้ผ่านเมนู `เลื่อนเวลา` โดยไม่ต้องลาก

#### FR-CAL-007 · Reschedule with rule check

- **ที่มา:** "Reschedule" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** การเลื่อนเวลา (จากปฏิทิน/รายการ/MCP) ตรวจกฎเหมือนการตั้งเวลาใหม่ และถ้าเวลาเป็นข้อมูลสำคัญตาม policy ต้องอนุมัติใหม่
- **Acceptance criteria:**
  1. **Given** ลากโพสต์ไปเวลาที่ห่างจากโพสต์อื่นบนบัญชีเดียวกันไม่ถึง 2 ชม. **When** ปล่อยเมาส์ **Then** การ์ดเด้งกลับที่เดิมพร้อมข้อความเหตุผล

#### FR-CAL-008 · Duplicate from calendar

- **ที่มา:** "Duplicate" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ทำสำเนาโพสต์จากปฏิทินเป็น draft ใหม่ (ตาม FR-CMP-020) โดยเลือกวันเวลาใหม่ได้ทันที
- **Acceptance criteria:**
  1. **Given** คลิกขวาที่การ์ด **When** เลือก Duplicate และวันใหม่ **Then** ได้ draft ใหม่ในวันนั้น ไม่มีการอนุมัติติดมา

#### FR-CAL-009 · Bulk schedule

- **ที่มา:** "Bulk Schedule" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** เลือกหลาย draft ที่อนุมัติแล้วและกระจายลง slot ว่าง/วันที่เลือก ผลรวมสรุปสำเร็จ/ไม่สำเร็จรายรายการ
- **Acceptance criteria:**
  1. **Given** เลือก 5 โพสต์ที่อนุมัติแล้ว **When** Bulk Schedule ลงคิว **Then** ทั้ง 5 ได้ slot ที่ผ่านกฎ หรือมีรายการที่ล้มเหลวพร้อมเหตุผล

#### FR-CAL-010 · Bulk cancel

- **ที่มา:** "Bulk Cancel" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ยกเลิกหลายโพสต์พร้อมกัน (ต้องมี `posts.delete`) พร้อมยืนยันและสรุปผล
- **Acceptance criteria:**
  1. **Given** เลือก 10 โพสต์ที่ `SCHEDULED` **When** Bulk Cancel **Then** ทั้ง 10 เป็น `CANCELLED` และไม่มี job ใดถูกส่งไป provider

#### FR-CAL-011 · Filter by brand

- **ที่มา:** "Filter by Brand" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** กรองตามแบรนด์ (เฉพาะแบรนด์ที่ผู้ใช้มีสิทธิ์)
- **Acceptance criteria:**
  1. **Given** เลือกแบรนด์ B **When** ดูปฏิทิน **Then** เห็นเฉพาะโพสต์ของ แบรนด์ B

#### FR-CAL-012 · Filter by platform

- **ที่มา:** "Filter by Platform" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** กรองตามแพลตฟอร์ม/บัญชี
- **Acceptance criteria:**
  1. **Given** เลือก Instagram **When** ดูปฏิทิน **Then** เห็นเฉพาะโพสต์ที่มีปลายทาง Instagram

#### FR-CAL-013 · Filter by status

- **ที่มา:** "Filter by Status" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** กรองตามสถานะ (14 สถานะ) ทั้งระดับโพสต์และระดับปลายทาง
- **Acceptance criteria:**
  1. **Given** เลือก `FAILED` **When** ดูปฏิทิน **Then** เห็นเฉพาะโพสต์ที่มีปลายทางล้มเหลว

#### FR-CAL-014 · Filter by campaign

- **ที่มา:** "Filter by Campaign" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** กรองตามแคมเปญ
- **Acceptance criteria:**
  1. **Given** เลือกแคมเปญ TCAS70 รอบ 1 **When** ดูปฏิทิน **Then** เห็นเฉพาะโพสต์ในแคมเปญนั้น

#### FR-CAL-015 · Color coding

- **ที่มา:** "Color Coding" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สีของการ์ดตามแบรนด์ (`brands.color`) หรือสถานะ (สลับได้) พร้อมไอคอน/ข้อความ ไม่สื่อความหมายด้วยสีอย่างเดียว
- **Acceptance criteria:**
  1. **Given** โหมดสีตามสถานะ **When** ดูการ์ด FAILED **Then** มีทั้งสีและไอคอน/ข้อความสถานะ

#### FR-CAL-016 · Calendar search

- **ที่มา:** "Calendar Search" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ค้นหาโพสต์ตามข้อความ แคปชัน ชื่อบทความ hashtag ภายในขอบเขตสิทธิ์
- **Acceptance criteria:**
  1. **Given** ค้นหา `มหิดล` **When** กด Enter **Then** แสดงโพสต์ที่มีคำนี้และไฮไลต์บนปฏิทิน

#### FR-CAL-017 · Local time display with IANA timezones

- **ที่มา:** "แสดงเวลาท้องถิ่นของผู้ใช้งาน และแปลงตาม IANA Timezone เมื่อแสดงผล" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** แสดงเวลาตาม IANA timezone ของผู้ใช้ (`users.timezone`) และแสดง timezone ของแบรนด์เมื่อแตกต่าง รองรับ DST ของ timezone อื่นถูกต้อง
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ตั้ง timezone `Europe/London` และแบรนด์เป็น `Asia/Bangkok` **When** ดูโพสต์ 09:00 เวลาไทย **Then** แสดง 02:00 (หรือ 01:00 ช่วง BST) พร้อมป้ายเวลาแบรนด์ 09:00 ICT

#### FR-CAL-018 · Store timestamps in UTC

- **ที่มา:** "เก็บ Timestamp ใน Database เป็น UTC" · **Priority:** MVP · **Phase:** 1 / 2
- **สถานะ:** ✅ Implemented (Phase 1) สำหรับตารางที่มีอยู่ (ทุกคอลัมน์เวลาเป็น `timestamptz`, OpenAPI ระบุ RFC 3339 UTC) · ⏳ Planned (Phase 2) ตารางโพสต์
- **รายละเอียด:** ทุก timestamp ในฐานข้อมูลเป็น `timestamptz` (UTC) API รับ/คืน RFC 3339 พร้อม offset
- **Acceptance criteria:**
  1. **Given** คำขอที่ส่ง `2026-12-22T09:00:00+07:00` **When** บันทึกและอ่านกลับ **Then** API คืน `2026-12-22T02:00:00Z`

<a id="fr-sch"></a>

### 4.6 FR-SCH — Smart Scheduling Engine (§6.6)

**Default rules ของแบรนด์** (ตั้งโดย `workspace.DefaultPublishingRules()` ✅ จัดเก็บ · ⏳ บังคับใช้ Phase 2):

| กฎ | ค่า | FR |
| - | - | - |
| ระยะห่างขั้นต่ำต่อบัญชี | 120 นาที | FR-SCH-004, FR-SCH-017 |
| Reels ต้องตั้งล่วงหน้า | ≥ 45 นาที | FR-SCH-018 |
| ตรวจโพสต์ซ้ำ | เปิด | FR-SCH-019 |
| ตรวจวันหมดอายุ / ห้ามข่าวรับสมัครที่พ้นกำหนด | เปิด | FR-SCH-020, FR-SCH-021 |
| หยุดเฉพาะ social / Reel / โปสเตอร์ | รองรับ | FR-SCH-022, FR-SCH-023, FR-SCH-024 |
| ยกเลิกทุกโพสต์ของบทความเดียวกัน | รองรับ | FR-SCH-025 |
| ประกาศต้นฉบับเปลี่ยน → ตรวจใหม่ | รองรับ | FR-SCH-026 |
| จำนวนโพสต์ต่อวัน | 0 = ไม่จำกัด (ปรับได้) | FR-SCH-005 |

#### FR-SCH-001 · Custom posting schedule (posting slots)

- **ที่มา:** "Custom Posting Schedule" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** กำหนด posting slots ต่อบัญชี/แบรนด์ (วันในสัปดาห์ + เวลา ใน timezone ของแบรนด์) ใช้กับ Add to Queue และ Next Available Slot
- **Acceptance criteria:**
  1. **Given** บัญชี FB ตั้ง slot จ-ศ 09:00, 12:00, 18:00 **When** ดู Queue View **Then** เห็น slot ว่างตามที่ตั้งสำหรับ 14 วันข้างหน้า

#### FR-SCH-002 · Best time to post

- **ที่มา:** "Best Time to Post" · **Priority:** Later · **Phase:** 5-6
- **สถานะ:** ⏳ Planned (Phase 5-6)
- **รายละเอียด:** แนะนำเวลาโพสต์จากข้อมูล engagement ย้อนหลังของบัญชี (ต้องมีข้อมูลขั้นต่ำ เช่น 30 โพสต์) ถ้าข้อมูลไม่พอแสดงว่า `ข้อมูลไม่เพียงพอ` ไม่เดา
- **Acceptance criteria:**
  1. **Given** บัญชีมีโพสต์ย้อนหลังน้อยกว่าเกณฑ์ **When** เปิดคำแนะนำเวลา **Then** แสดง `ข้อมูลไม่เพียงพอ` แทนตัวเลข

#### FR-SCH-003 · Auto scheduling

- **ที่มา:** "Auto Scheduling" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** ให้ระบบเลือกเวลาให้อัตโนมัติจาก slots + กฎ + (ถ้ามี) best time + priority โดยอธิบายเหตุผลที่เลือก
- **Acceptance criteria:**
  1. **Given** โพสต์ที่อนุมัติแล้ว 5 รายการ **When** เลือก Auto schedule **Then** ได้เวลาที่ผ่านกฎทั้งหมด และแต่ละรายการมีคำอธิบายเหตุผลสั้น ๆ

#### FR-SCH-004 · Minimum post interval

- **ที่มา:** "Minimum Post Interval" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** บังคับระยะห่างขั้นต่ำระหว่างโพสต์บนบัญชีเดียวกัน (`min_interval_minutes` ของแบรนด์ หรือค่า override ต่อบัญชี) ทั้งตอนตั้งเวลาและตอน worker จะส่ง
- **Acceptance criteria:**
  1. **Given** แบรนด์ A ตั้ง 120 นาที และมีโพสต์บน IG 10:00 **When** ตั้งเวลาโพสต์ใหม่บน IG 11:00 **Then** ถูกปฏิเสธพร้อมเสนอ 12:00
  2. **Given** โพสต์ใหม่บน FB 11:00 (คนละบัญชี) **When** ตั้งเวลา **Then** สำเร็จ เพราะกฎคิดต่อบัญชี

#### FR-SCH-005 · Daily post limit

- **ที่มา:** "Daily Post Limit" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** จำกัดจำนวนโพสต์ต่อวันต่อบัญชี (วันตาม timezone ของแบรนด์) ค่า 0 = ไม่จำกัด
- **Acceptance criteria:**
  1. **Given** limit = 3 และวันนี้มีโพสต์บนบัญชีนี้แล้ว 3 **When** ตั้งเวลาโพสต์ที่ 4 วันเดียวกัน **Then** ถูกปฏิเสธพร้อมเสนอวันถัดไป

#### FR-SCH-006 · Blackout periods

- **ที่มา:** "Blackout Period" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** กำหนดช่วงงดโพสต์ (ครั้งเดียวหรือซ้ำ) ต่อ workspace/แบรนด์/บัญชี โพสต์ที่ตกอยู่ในช่วงนี้ตั้งเวลาใหม่ไม่ได้ รวมทั้งย้ายโพสต์เดิมเข้ามาในช่วง ส่วนโพสต์ที่ตั้งเวลาไว้ก่อนแล้วออกตามเวลาเดิม ระบบไม่บล็อก ไม่ย้าย ไม่พัก และไม่ยกเลิก แต่บอกผู้ตั้งช่วงทันทีว่าโพสต์ใดบ้างตกอยู่ในช่วงที่เพิ่งตั้ง รวมถึงครั้งที่วางแผนไว้แล้วของชุดโพสต์ซ้ำและสำเนาที่ยังรออนุมัติ การแจ้งแยกตามจริง: โพสต์ที่ถูกพักอยู่และครั้งของชุดที่พักอยู่ไม่ออกตราบที่ยังพัก สำเนาที่รออนุมัติออกตามเวลาก็ต่อเมื่ออนุมัติทัน ครั้งของชุดโพสต์ซ้ำที่ยังไม่มีสำเนาย้ายทีละครั้งไม่ได้ (พักหรือหยุดได้ทั้งชุด) และโพสต์ที่ถูกแก้ข้อความจะหลุดจากตารางเวลา แล้วเวลาเดิมจะถูกปฏิเสธเพราะช่วงนั้น ข้อนี้ใช้กับวันหยุด (FR-SCH-007) ด้วย (เจ้าของโครงการกำหนด 2027-01-01) ไม่รวมการเตือนของ TCAS ที่ยังไม่มีคนอนุมัติและการเตือนจากกฎอัตโนมัติ ซึ่งยังไม่มีคนตั้งเวลาโพสต์ ระบบเป็นผู้เลือกหรือตรวจเวลาตอนที่ทำงานตามกฎที่ใช้อยู่ตอนนั้น
- **Acceptance criteria:**
  1. **Given** มี blackout 2026-12-31 18:00-23:59 **When** ตั้งเวลา 20:00 วันนั้น **Then** ถูกปฏิเสธ
  2. **Given** มีโพสต์ตั้งไว้ 20:00 ก่อนสร้าง blackout **When** สร้าง blackout **Then** ผู้สร้างได้รับแจ้งว่าโพสต์นั้นอยู่ในช่วง และโพสต์เผยแพร่ตอน 20:00 ตามเดิม (เจ้าของโครงการกำหนด 2027-01-01)
  3. **Given** ชุดโพสต์ซ้ำมีครั้งที่วางแผนไว้ 20:00 ก่อนสร้าง blackout **When** ถึงรอบสร้างสำเนา **Then** ได้สำเนาที่ออกตอน 20:00 ส่วนครั้งที่อยู่ในช่วงตั้งแต่ตอนสร้างชุด หรือของชุดที่สร้างหลังตั้งช่วง ยังถูกข้าม

#### FR-SCH-007 · Holiday settings

- **ที่มา:** "Holiday Settings" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ปฏิทินวันหยุดต่อ workspace (กรอกเอง/นำเข้า) กำหนดพฤติกรรมได้: งดโพสต์ ใช้ slot ชุดวันหยุด หรือไม่มีผล
- **Acceptance criteria:**
  1. **Given** ตั้งวันหยุด 2027-01-01 แบบงดโพสต์ **When** Add to Queue **Then** ไม่ได้ slot ในวันนั้น

#### FR-SCH-008 · Priority queue

- **ที่มา:** "Priority Queue" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** โพสต์มี priority (เช่น `urgent`, `normal`, `low`) ใช้ตัดสินลำดับเมื่อแย่ง slot และ worker หยิบงาน urgent ก่อนเมื่อถึงเวลาพร้อมกัน
- **Acceptance criteria:**
  1. **Given** โพสต์ urgent และ normal ถึงเวลาเดียวกันบนบัญชีเดียวกัน **When** worker ประมวลผล **Then** urgent ถูกส่งก่อน และ normal ถูกเลื่อนตามกฎระยะห่าง

#### FR-SCH-009 · Recurring schedule

- **ที่มา:** "Recurring Schedule" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ตารางซ้ำระดับคิว (เช่นทุกอาทิตย์ 10:00 สำหรับคอลัมน์ประจำ) สร้างตำแหน่งในคิวล่วงหน้าตาม RRULE (ต่างจาก FR-CMP recurring ที่ผูกกับโพสต์เดียว)
- **Acceptance criteria:**
  1. **Given** ตารางซ้ำ ทุกวันอาทิตย์ 10:00 หมวด `สรุปข่าวรายสัปดาห์` **When** ดู Queue **Then** เห็นช่องจองของ 4 สัปดาห์ข้างหน้า

#### FR-SCH-010 · Campaign schedule

- **ที่มา:** "Campaign Schedule" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** แคมเปญมีช่วงวันเริ่ม-สิ้นสุดและแผนความถี่ โพสต์ในแคมเปญตั้งเวลาได้เฉพาะในช่วงแคมเปญ และ pause แคมเปญได้
- **Acceptance criteria:**
  1. **Given** แคมเปญสิ้นสุด 2027-01-31 **When** ตั้งเวลาโพสต์ในแคมเปญวันที่ 2027-02-02 **Then** ระบบเตือนว่าอยู่นอกช่วงแคมเปญ

#### FR-SCH-011 · Deadline-based schedule

- **ที่มา:** "Deadline-based Schedule" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** วางแผนโพสต์โดยอ้างอิง deadline (เช่น วันปิดรับสมัคร) ด้วย offset (`-7d`, `-3d`, `-1d`, `0d`) และกำหนดเวลาในวัน ถ้า deadline เปลี่ยนให้คำนวณใหม่ (ใช้ร่วมกับ FR-TCAS)
- **Acceptance criteria:**
  1. **Given** deadline 2027-01-20 23:59 และ offset -3d เวลา 09:00 **When** สร้างแผน **Then** ได้โพสต์ 2027-01-17 09:00 (เวลาไทย)

#### FR-SCH-012 · Queue shuffle

- **ที่มา:** "Queue Shuffle" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** สลับลำดับโพสต์ในคิวแบบสุ่มหรือแบบกระจายหมวด (ไม่ให้หมวดเดียวติดกัน) โดยคงข้อจำกัดของกฎและเวลา deadline
- **Acceptance criteria:**
  1. **Given** คิวมีโพสต์หมวด TCAS 3 ชิ้นติดกัน **When** กด Shuffle แบบกระจายหมวด **Then** โพสต์หมวดเดียวกันไม่ติดกันเท่าที่ทำได้ และไม่มีโพสต์ใดเลยวันหมดอายุ

#### FR-SCH-013 · Pause queue

- **ที่มา:** "Pause Queue" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** หยุดคิวชั่วคราวระดับ workspace/แบรนด์/บัญชี (ต้องมี `queue.control`) target ที่ถึงเวลาระหว่างหยุดจะเป็น `PAUSED` ไม่ถูกส่ง (job ที่ `PROCESSING` แล้วทำต่อจนจบ)
- **Acceptance criteria:**
  1. **Given** คิวของ แบรนด์ A ถูก pause **When** ถึงเวลาโพสต์ที่ตั้งไว้ **Then** ไม่มีการเรียก provider และ target เป็น `PAUSED`
  2. **Given** editor ไม่มี `queue.control` **When** กด Pause **Then** ได้ 403

#### FR-SCH-014 · Resume queue

- **ที่มา:** "Resume Queue" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** เริ่มคิวต่อ พร้อมให้เลือกว่าจะส่งโพสต์ที่เลยเวลาระหว่างหยุดทันที/เลื่อนไป slot ถัดไป/คงไว้ให้ตัดสินใจทีละรายการ และตรวจวันหมดอายุก่อนส่งเสมอ
- **Acceptance criteria:**
  1. **Given** มี 3 โพสต์ที่เลยเวลาระหว่างหยุด หนึ่งในนั้นหมดอายุแล้ว **When** Resume แบบเลื่อนไป slot ถัดไป **Then** 2 โพสต์ได้เวลาใหม่ อีก 1 เป็น `EXPIRED`

#### FR-SCH-015 · Emergency stop

- **ที่มา:** "Emergency Stop" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ปุ่มหยุดฉุกเฉินระดับ workspace (หรือแบรนด์) ที่มีผลทันทีกับทุก worker: ไม่เริ่ม job ใหม่, ยกเลิก native scheduled post บนแพลตฟอร์มที่ลบ/ยกเลิกได้ (เช่น FB, YouTube, Mastodon, GBP) หรือแจ้งรายการที่ยกเลิกไม่ได้ ต้องยืนยันด้วยการพิมพ์ชื่อ workspace/แบรนด์ บันทึก audit และแจ้งเตือนทุก owner/admin ปลดได้เฉพาะผู้มี `queue.control`
- **Acceptance criteria:**
  1. **Given** มี 20 โพสต์ที่ `SCHEDULED`/`QUEUED` **When** Owner กด Emergency Stop และยืนยัน **Then** ภายใน 5 วินาทีไม่มี job ใหม่เริ่ม ทั้ง 20 รายการเป็น `PAUSED` และมีรายงานรายการที่อยู่ระหว่าง `PROCESSING`
  2. **Given** worker กำลังจะเรียก provider **When** ตรวจ stop flag ก่อนเรียก **Then** ถ้า flag เปิดอยู่ worker ไม่เรียก provider

#### FR-SCH-016 · Per-brand and per-account rule settings

- **ที่มา:** "ตั้งค่าราย Brand และราย Social Account ได้" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** กฎทุกตัวในหมวดนี้ตั้งได้ระดับแบรนด์และ override ระดับบัญชี ลำดับความสำคัญ: บัญชี > แบรนด์ > workspace > ค่าเริ่มต้นระบบ แสดงค่าที่มีผลจริง (effective) ใน UI
- **Acceptance criteria:**
  1. **Given** แบรนด์ตั้ง min interval 120 นาที และบัญชี X override เป็น 60 นาที **When** ตั้งเวลาโพสต์ X ห่างกัน 90 นาที **Then** สำเร็จ และ UI แสดงว่ากฎมาจาก override ของบัญชี

#### FR-SCH-017 · Brand default: 2-hour interval per account

- **ที่มา:** "เว้นระยะห่างโพสต์อย่างน้อย 2 ชั่วโมงต่อบัญชี" · **Priority:** MVP · **Phase:** 1 / 2
- **สถานะ:** ✅ Implemented (Phase 1) ค่าเริ่มต้น (`workspace.DefaultPublishingRules`) · ⏳ Planned (Phase 2) การบังคับใช้
- **รายละเอียด:** ค่าเริ่มต้นของแบรนด์ คือ `min_interval_minutes = 120` ต่อบัญชี (บังคับใช้ผ่าน FR-SCH-004)
- **Acceptance criteria:**
  1. **Given** แบรนด์ที่สร้างด้วย `api bootstrap` **When** อ่าน `publishing_rules` **Then** `min_interval_minutes = 120`
  2. **Given** Phase 2 **When** ตั้งเวลาโพสต์ห่าง 119 นาทีบนบัญชีเดียวกัน **Then** ถูกปฏิเสธ

#### FR-SCH-018 · Brand default: Reels lead time ≥ 45 minutes

- **ที่มา:** "ตั้งเวลา Reels ล่วงหน้าอย่างน้อย 45 นาที" · **Priority:** MVP · **Phase:** 1 / 2
- **สถานะ:** ✅ Implemented (Phase 1) ค่าเริ่มต้น `reels_min_lead_minutes = 45` · ⏳ Planned (Phase 2) การบังคับใช้
- **รายละเอียด:** Reels ต้องตั้งเวลาให้ห่างจากเวลาปัจจุบันอย่างน้อย `reels_min_lead_minutes = 45` (เผื่อเวลาอัปโหลด/ประมวลผลของแพลตฟอร์ม) Publish Now สำหรับ Reels ต้องเลือกเวลาไม่น้อยกว่านี้
- **Acceptance criteria:**
  1. **Given** เวลาปัจจุบัน 10:00 **When** ตั้งเวลา Reel 10:30 **Then** ถูกปฏิเสธพร้อมบอกเวลาเร็วสุด 10:45

#### FR-SCH-019 · Duplicate post check

- **ที่มา:** "ตรวจสอบโพสต์ซ้ำ" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ✅ Implemented (Phase 1) ค่าเริ่มต้น `duplicate_check = true` · ⏳ Planned (Phase 2) การตรวจ
- **รายละเอียด:** เมื่อ `duplicate_check = true` ตรวจโพสต์ซ้ำบนบัญชีเดียวกันในช่วงเวลาที่กำหนด (ค่าเริ่มต้น 30 วัน) ด้วย URL ต้นทางเดียวกัน หรือข้อความที่ normalize แล้วเหมือนกัน/คล้ายมาก หรือ media hash เดียวกัน แสดงคำเตือนและบล็อกเมื่อเหมือนกันทุกประการ
- **Acceptance criteria:**
  1. **Given** มีโพสต์ลิงก์บทความ X บน IG เมื่อ 3 วันก่อน **When** ตั้งเวลาโพสต์ลิงก์เดียวกันบน IG **Then** แสดงคำเตือนพร้อมลิงก์ไปยังโพสต์เดิม ต้องยืนยันเหตุผลจึงไปต่อได้
  2. **Given** ข้อความและสื่อเหมือนเดิมทุกประการบนบัญชีเดิม **When** ตั้งเวลา **Then** ถูกบล็อก

#### FR-SCH-020 · Content expiry check

- **ที่มา:** "ตรวจสอบวันหมดอายุของเนื้อหา" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** โพสต์/บทความมี `posts.expires_at` (เช่น วันปิดรับสมัคร) ตรวจตอนตั้งเวลา ตอนเข้าคิว และใน worker ก่อนส่ง ถ้าเวลาเผยแพร่ ≥ เวลาหมดอายุ target เป็น `EXPIRED`
- **Acceptance criteria:**
  1. **Given** บทความหมดอายุ 2026-12-25 16:30 **When** ตั้งเวลาโพสต์ 2026-12-25 18:00 **Then** ถูกปฏิเสธ
  2. **Given** วันหมดอายุถูกเลื่อนเร็วขึ้นหลังตั้งเวลาแล้ว **When** worker หยิบ job หลังเวลาหมดอายุ **Then** ไม่ส่ง และ target เป็น `EXPIRED`

#### FR-SCH-021 · Never publish expired admission news

- **ที่มา:** "ห้ามเผยแพร่ข่าวรับสมัครที่พ้นกำหนดแล้ว" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** เมื่อ `block_expired_content = true` (ค่าเริ่มต้นของแบรนด์) โพสต์ที่เชื่อมกับข่าวรับสมัครที่พ้นกำหนดแล้วจะเผยแพร่ไม่ได้ทุกช่องทาง รวม Publish Now, retry และ MCP — ไม่มีการ override ยกเว้นเปลี่ยนวันหมดอายุพร้อมเหตุผลและ audit
- **Acceptance criteria:**
  1. **Given** โพสต์ที่ `FAILED` ของข่าวที่หมดเขตแล้ว **When** ผู้ใช้กด Retry **Then** ระบบปฏิเสธ และสถานะเป็น `EXPIRED`
  2. **Given** AI agent เรียก `publish_post` ของข่าวที่หมดเขต **When** ระบบตรวจ **Then** tool error `content_expired`

#### FR-SCH-022 · Pause a specific social account/platform

- **ที่มา:** "รองรับการหยุดเฉพาะ Social Media" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** หยุดเฉพาะบัญชีหรือแพลตฟอร์ม (เช่น หยุดเฉพาะ X) โดยบัญชีอื่นของแบรนด์ยังทำงานต่อ
- **Acceptance criteria:**
  1. **Given** หยุดเฉพาะ Instagram ของ แบรนด์ A **When** ถึงเวลาโพสต์ที่มีปลายทาง FB + IG **Then** FB ถูกเผยแพร่ IG เป็น `PAUSED` และโพสต์เป็น `PARTIALLY_PUBLISHED` ชั่วคราวพร้อมเหตุผล

#### FR-SCH-023 · Pause Reels only

- **ที่มา:** "รองรับการหยุดเฉพาะ Reel" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** หยุดเฉพาะโพสต์ประเภท Reels (ระดับแบรนด์/บัญชี) โพสต์ประเภทอื่นทำงานต่อ
- **Acceptance criteria:**
  1. **Given** หยุด Reels ของ แบรนด์ A **When** ถึงเวลาโพสต์รูปและ Reel **Then** โพสต์รูปถูกส่ง Reel เป็น `PAUSED`

#### FR-SCH-024 · Pause posters only

- **ที่มา:** "รองรับการหยุดเฉพาะโปสเตอร์" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** หยุดเฉพาะโพสต์ประเภทโปสเตอร์ (รูปภาพที่ติดแท็ก/ประเภท `poster` หรือมาจาก path `posters/`) ประเภทอื่นทำงานต่อ
- **Acceptance criteria:**
  1. **Given** หยุดโปสเตอร์ **When** ถึงเวลาโพสต์ที่ใช้สื่อจาก `posters/2026-12/` **Then** โพสต์นั้นเป็น `PAUSED` ส่วน Reel ยังถูกส่ง

#### FR-SCH-025 · Cancel all posts of one article

- **ที่มา:** "รองรับการยกเลิกโพสต์ทั้งหมดของบทความเดียวกัน" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ยกเลิกโพสต์ทุกรายการ (ทุกแพลตฟอร์ม ทุกเวลา รวม reminder) ที่เชื่อมกับบทความ/source เดียวกันในคำสั่งเดียว พร้อมพรีวิวรายการก่อนยืนยัน
- **Acceptance criteria:**
  1. **Given** บทความหนึ่งมีโพสต์รอเผยแพร่ 6 รายการ (3 แพลตฟอร์ม × 2 เวลา) **When** กด `ยกเลิกทั้งหมดของบทความนี้` และยืนยัน **Then** ทั้ง 6 เป็น `CANCELLED` ไม่มี job ส่งออก และบันทึก audit 1 รายการพร้อมรายการ id

#### FR-SCH-026 · Re-validate pending posts when the source announcement changes

- **ที่มา:** "หากมีการเปลี่ยนแปลงประกาศต้นฉบับ ให้ตรวจสอบโพสต์ที่รอเผยแพร่ใหม่อีกครั้ง" · **Priority:** MVP · **Phase:** 2 / 4
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** เมื่อบทความ/ประกาศต้นฉบับเปลี่ยน (webhook update, sync TCAS) โพสต์ที่ยังไม่เผยแพร่ซึ่งเชื่อมกับ source นั้นถูกตั้งเป็น `PAUSED` พร้อมเหตุผล `source_changed` แสดง diff ของ source และต้องตรวจ/อนุมัติใหม่ตาม policy ก่อนกลับเข้าคิว
- **Acceptance criteria:**
  1. **Given** โพสต์ 3 รายการรอเผยแพร่จากบทความ A **When** บทความ A ถูกแก้วันปิดรับสมัคร **Then** ทั้ง 3 เป็น `PAUSED` เหตุผล `source_changed` และ reviewer ได้รับแจ้งพร้อม diff

<a id="fr-pub"></a>

### 4.7 FR-PUB — Publishing Engine (§6.7)

สถานะของโพสต์ (14 สถานะตาม §6.7) และการเปลี่ยนสถานะหลัก:

```mermaid
stateDiagram-v2
  [*] --> DRAFT
  DRAFT --> PENDING_REVIEW : submit
  PENDING_REVIEW --> APPROVED : approve
  PENDING_REVIEW --> REJECTED : reject
  PENDING_REVIEW --> DRAFT : request changes or edit
  REJECTED --> DRAFT : edit
  APPROVED --> SCHEDULED : schedule or queue
  APPROVED --> PENDING_REVIEW : material edit or revoke
  SCHEDULED --> QUEUED : due time reached
  SCHEDULED --> PAUSED : pause or stop
  QUEUED --> PAUSED : emergency stop
  PAUSED --> SCHEDULED : resume
  QUEUED --> PROCESSING : worker picks job
  PROCESSING --> PUBLISHED : all targets ok
  PROCESSING --> PARTIALLY_PUBLISHED : some targets ok
  PROCESSING --> FAILED : permanent error
  PROCESSING --> UNKNOWN : timeout after send
  UNKNOWN --> PUBLISHED : reconcile found
  UNKNOWN --> FAILED : reconcile not found
  FAILED --> QUEUED : manual retry
  PARTIALLY_PUBLISHED --> PUBLISHED : retry failed targets
  SCHEDULED --> CANCELLED : cancel
  PAUSED --> CANCELLED : cancel
  FAILED --> CANCELLED : cancel
  SCHEDULED --> EXPIRED : content expired
  PAUSED --> EXPIRED : content expired
  FAILED --> EXPIRED : content expired
  PUBLISHED --> [*]
  CANCELLED --> [*]
  EXPIRED --> [*]
```

สถานะระดับโพสต์คำนวณจากสถานะของ post target ทุกตัว (ดู FR-PUB-010) — สถานะ `PARTIALLY_PUBLISHED` มีเฉพาะระดับโพสต์

#### FR-PUB-001 · Persistent queue with PostgreSQL as source of truth

- **ที่มา:** "Persistent Queue", "PostgreSQL เป็นแหล่งข้อมูลหลักของสถานะงาน" · **Priority:** MVP · **Phase:** 1 / 2
- **สถานะ:** ✅ Implemented (Phase 1) foundation · `TestRelaySurvivesRedisOutage`, `TestRequeueLostTasksAndIdempotentProcessing`, `TestAsynqRoundTrip` · ⏳ Planned (Phase 2) publishing jobs
- **รายละเอียด:** สถานะงานทุกอย่างอยู่ใน PostgreSQL (`outbox_events` ✅, `publishing_jobs`/`post_targets` ⏳) Redis/Asynq เป็นเพียงช่องทางส่งงาน ถ้า Redis ข้อมูลหายระบบต้องสร้างคิวกลับจาก PostgreSQL ได้
- **Acceptance criteria:**
  1. **Given** Redis ล่มขณะ relay **When** relay ทำงาน **Then** event ยังเป็น `pending` ใน PostgreSQL และถูกส่งเมื่อ Redis กลับมา
  2. **Given** Redis ถูก flush หลัง dispatch **When** ผ่านไป 30 นาที **Then** event ที่ `dispatched` แต่ยังไม่ `processed` ถูก requeue ด้วย task id เดิม

#### FR-PUB-002 · Distributed locks

- **ที่มา:** "Distributed Lock" · **Priority:** MVP · **Phase:** 1 / 2
- **สถานะ:** ✅ Implemented (Phase 1) scheduler lock + relay locking · `TestAdvisoryLockGivesMutualExclusion`, `TestConcurrentRelaysDoNotDoubleDispatch` · ⏳ Planned (Phase 2) lock ต่อ post target
- **รายละเอียด:** ใช้ PostgreSQL advisory lock (`pg_try_advisory_lock`) สำหรับงาน scheduler ที่ต้องมีผู้ทำคนเดียว, `FOR UPDATE SKIP LOCKED` สำหรับหยิบงาน และ lock ต่อ post target/บัญชี (เช่น token refresh) เพื่อไม่ให้ส่งซ้อน
- **Acceptance criteria:**
  1. **Given** scheduler 2 instance รัน job เดียวกันพร้อมกัน **When** ถึงรอบ **Then** มีเพียง instance เดียวที่ได้ lock และทำงาน
  2. **Given** worker 2 ตัวได้ task ของ post target เดียวกัน (Phase 2) **When** ทั้งคู่เริ่มทำงาน **Then** มีเพียงตัวเดียวที่เรียก provider อีกตัวข้าม

#### FR-PUB-003 · Idempotency keys (API and provider level)

- **ที่มา:** "Idempotency Key" · **Priority:** MVP · **Phase:** 1 / 3
- **สถานะ:** ✅ Implemented (Phase 1) API level · `TestIdempotencyKey`, `TestIdempotencyConcurrent` · ⏳ Planned (Phase 3) provider level
- **รายละเอียด:** ระดับ API: header `Idempotency-Key` (8-255 ตัวอักษร) เก็บใน PostgreSQL 24 ชม. ตรวจ request hash, 409 ระหว่างทำ, ไม่ cache 5xx ✅ · ระดับ provider: แต่ละ publish attempt มี key คงที่ต่อ post target (ส่งเป็น `Idempotency-Key`/`X-Line-Retry-Key`/`creation_id`/`rkey` เมื่อแพลตฟอร์มรองรับ)
- **Acceptance criteria:**
  1. **Given** ส่ง `POST` สร้างแบรนด์ซ้ำด้วย key เดิมและ body เดิม **When** ครั้งที่สอง **Then** ได้ response เดิมพร้อม `Idempotent-Replayed: true` และมีแบรนด์เดียว
  2. **Given** key เดิมแต่ body ต่าง **When** ส่งคำขอ **Then** ได้ 422 `idempotency_key_reused`
  3. **Given** ส่งพร้อมกัน 8 คำขอด้วย key เดียว **When** ทั้งหมดเสร็จ **Then** แต่ละคำขอได้ 201 หรือ 409 และมีแบรนด์ถูกสร้างเพียง 1

#### FR-PUB-004 · Transactional outbox

- **ที่มา:** "Transactional Outbox" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestRelaySurvivesRedisOutage`, `TestConcurrentRelaysDoNotDoubleDispatch`, `TestRequeueLostTasksAndIdempotentProcessing`
- **รายละเอียด:** งานเบื้องหลังทุกอย่างเขียน `outbox_events` ใน transaction เดียวกับการเปลี่ยนข้อมูลธุรกิจ (ห้าม handler เรียก Redis ตรง) scheduler relay ด้วย `FOR UPDATE SKIP LOCKED` และใช้ event id เป็น Asynq TaskID เพื่อ dedupe; worker โหลด event จาก PostgreSQL และข้าม event ที่ processed แล้ว
- **Acceptance criteria:**
  1. **Given** transaction ธุรกิจ rollback **When** ตรวจ `outbox_events` **Then** ไม่มี event ของ transaction นั้น
  2. **Given** relay 2 ตัวทำงานพร้อมกันกับ 50 events **When** ทั้งคู่เสร็จ **Then** ทุก event ถูก dispatch ครั้งเดียว

#### FR-PUB-005 · Retry with exponential backoff and jitter

- **ที่มา:** "Retry with Exponential Backoff" · **Priority:** MVP · **Phase:** 1 / 2
- **สถานะ:** ✅ Implemented (Phase 1) สำหรับ outbox (`jobs.RetryDelay`, `MarkOutboxRetry`) · `TestFailedEventGoesDeadAfterMaxRetries` · ⏳ Planned (Phase 2) การจำแนก error ของ provider
- **รายละเอียด:** retry อัตโนมัติด้วย exponential backoff + full jitter (ฐาน 10 วินาที เพดาน 1 ชม. สำหรับ outbox) จำนวนครั้งสูงสุดตั้งได้ต่อ topic/provider; แยก error ที่ retry ได้ (timeout, 5xx, 429) กับ retry ไม่ได้ (validation, auth, policy)
- **Acceptance criteria:**
  1. **Given** provider ตอบ 503 **When** worker ประมวลผล **Then** retry ด้วยระยะรอที่เพิ่มขึ้นแบบมี jitter จนครบจำนวนที่กำหนด
  2. **Given** provider ตอบ 400 เนื้อหาผิด policy **When** worker ประมวลผล **Then** ไม่ retry และ target เป็น `FAILED` พร้อมเหตุผล

#### FR-PUB-006 · Dead letter queue

- **ที่มา:** "Dead Letter Queue" · **Priority:** MVP · **Phase:** 1 / 2
- **สถานะ:** ✅ Implemented (Phase 1) outbox `dead` · `TestFailedEventGoesDeadAfterMaxRetries` · ⏳ Planned (Phase 2) UI Failed Posts
- **รายละเอียด:** งานที่ retry ครบแล้วยังล้มเหลวถูกย้ายเป็นสถานะ `dead` (outbox) / `FAILED` (post target) พร้อม `last_error` แสดงในหน้า Failed Posts และสั่ง retry ด้วยมือได้
- **Acceptance criteria:**
  1. **Given** event ล้มเหลวเกิน `MaxAttempts` **When** relay/processor ทำงาน **Then** สถานะเป็น `dead` และมี `last_error`

#### FR-PUB-007 · Provider rate limit handling

- **ที่มา:** "Rate Limit Handling" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** เมื่อ provider ตอบ 429/โควตาหมด ให้เคารพ `Retry-After`/ค่ารีเซ็ตโควตา เลื่อน job โดยไม่นับเป็นความล้มเหลวถาวร และมี rate limiter ฝั่งเรา (token bucket ต่อ provider/app/บัญชี) เพื่อไม่ยิงเกิน
- **Acceptance criteria:**
  1. **Given** Threads เหลือโควตา 0 สำหรับ 24 ชม. **When** ถึงเวลาโพสต์ **Then** target รอจนโควตาว่างและแสดงเวลาคาดการณ์

#### FR-PUB-008 · Token refresh before publish

- **ที่มา:** "Token Refresh" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** worker ตรวจอายุ token ก่อนเรียก provider และ refresh แบบ single-flight (FR-SOC-015) ถ้า refresh ไม่ได้ target เป็น `PAUSED` พร้อมเหตุผล `reauth_required` (ไม่ใช่ FAILED ถาวร)
- **Acceptance criteria:**
  1. **Given** token หมดอายุก่อนเวลาส่ง 1 นาที **When** worker หยิบงาน **Then** refresh ก่อนแล้วจึงเผยแพร่ด้วย token ใหม่

#### FR-PUB-009 · Timeout handling and UNKNOWN status

- **ที่มา:** "Timeout Handling", "หากเกิด Timeout หลังส่งคำขอเผยแพร่และไม่สามารถยืนยันผลได้ ให้เปลี่ยนสถานะเป็น UNKNOWN" · **Priority:** MVP · **Phase:** 2-3
- **สถานะ:** ⏳ Planned (Phase 2 กับ Mock Provider 🧪 / Phase 3 จริง)
- **รายละเอียด:** ทุกการเรียก provider มี timeout ต่อ operation ถ้า timeout/connection reset เกิด **หลัง** ส่งคำขอเผยแพร่และยืนยันผลไม่ได้ target เป็น `UNKNOWN` ห้าม retry อัตโนมัติจนกว่าจะ reconcile (FR-PUB-016) ถ้า timeout เกิด **ก่อน** ส่ง request สำเร็จ (เช่น DNS/connect) ถือว่า retry ได้
- **Acceptance criteria:**
  1. **Given** Mock Provider จำลอง timeout หลังรับ request **When** worker ประมวลผล **Then** target เป็น `UNKNOWN` ไม่มีการส่งซ้ำทันที และมี job reconcile ถูกสร้าง
  2. **Given** connect timeout ก่อนส่ง body **When** worker ประมวลผล **Then** retry ตาม backoff ตามปกติ

#### FR-PUB-010 · Per-target status and partial success

- **ที่มา:** "Partial Success", "เก็บสถานะแยกตาม Social Account" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะเก็บต่อ post target (คู่โพสต์-บัญชี) และสถานะรวมของโพสต์คำนวณจาก target: ทุกตัวสำเร็จ = `PUBLISHED`, บางตัวสำเร็จ = `PARTIALLY_PUBLISHED`, ทุกตัวล้มเหลว = `FAILED`
- **Acceptance criteria:**
  1. **Given** โพสต์มี 3 target: FB สำเร็จ, IG ล้มเหลว, Threads สำเร็จ **When** งานเสร็จ **Then** โพสต์เป็น `PARTIALLY_PUBLISHED` และแต่ละ target แสดงสถานะ/ลิงก์ของตัวเอง

#### FR-PUB-011 · Retry only failed targets

- **ที่มา:** "หาก Facebook สำเร็จ แต่ Instagram ล้มเหลว ให้ Retry เฉพาะ Instagram" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** การ retry (อัตโนมัติหรือมือ) ทำเฉพาะ target ที่ `FAILED`/`UNKNOWN` (หลัง reconcile) ไม่ส่ง target ที่ `PUBLISHED` ซ้ำ
- **Acceptance criteria:**
  1. **Given** FB `PUBLISHED`, IG `FAILED` **When** กด Retry ที่โพสต์ **Then** มีการเรียก provider ของ IG เท่านั้น และ FB ไม่มี attempt ใหม่

#### FR-PUB-012 · Job recovery after Redis/worker restart and downtime

- **ที่มา:** "Job Recovery", "ระบบต้องสามารถกู้คืนคิวได้เมื่อ Redis หรือ Worker Restart" · **Priority:** MVP · **Phase:** 1 / 2
- **สถานะ:** ✅ Implemented (Phase 1) outbox requeue (stale 30 นาที) · `TestRequeueLostTasksAndIdempotentProcessing`, `TestRelaySurvivesRedisOutage` · ⏳ Planned (Phase 2) publishing jobs และนโยบาย catch-up
- **รายละเอียด:** เมื่อ worker ตายกลางงานหรือ Redis หาย: งานที่ค้าง `dispatched`/`PROCESSING` เกินเวลาที่กำหนดถูกตรวจ (ถ้าส่ง request ไปแล้วอาจเป็น `UNKNOWN`) แล้วนำกลับเข้าคิว; หลัง server downtime โพสต์ที่เลยเวลาจะถูกประเมินตามนโยบาย catch-up (ส่งทันทีถ้าเลยไม่เกินช่วงที่กำหนด เช่น 2 ชม. และยังไม่หมดอายุ มิฉะนั้น `PAUSED` ให้คนตัดสินใจ)
- **Acceptance criteria:**
  1. **Given** worker ถูก kill ระหว่าง `PROCESSING` ก่อนเรียก provider **When** worker ใหม่เริ่ม **Then** งานถูกหยิบใหม่และเผยแพร่ครั้งเดียว
  2. **Given** ระบบล่ม 5 ชม. และมีโพสต์เลยเวลา 4 ชม. **When** ระบบกลับมา **Then** โพสต์นั้นเป็น `PAUSED` พร้อมเหตุผล `missed_window` และ owner ได้รับแจ้ง

#### FR-PUB-013 · Worker and scheduler health checks

- **ที่มา:** "Worker Health Check" · **Priority:** MVP · **Phase:** 1 / 2
- **สถานะ:** ✅ Implemented (Phase 1) endpoint ของ api/worker/scheduler · `TestHealthAndOpenAPI` (ทดสอบฝั่ง api) · ⏳ Planned (Phase 2) widget สถานะ worker
- **รายละเอียด:** worker และ scheduler เปิด `/healthz` (liveness), `/readyz` (PostgreSQL, Redis) และ `/metrics` (bearer `METRICS_TOKEN`) Dashboard แสดงสถานะ worker และ heartbeat ล่าสุด (Phase 2)
- **Acceptance criteria:**
  1. **Given** PostgreSQL ไม่ตอบ **When** เรียก `/readyz` **Then** ได้ 503 และระบุ component ที่ล่ม
  2. **Given** เรียก `/metrics` โดยไม่มี token **When** ส่งคำขอ **Then** ได้ 401

#### FR-PUB-014 · Publishing history

- **ที่มา:** "Publishing History" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** บันทึกทุก attempt ใน `publishing_attempts` (เวลาเริ่ม/จบ, ผล, HTTP status, error code ที่ redact แล้ว, provider request id) และ `publishing_logs` (เหตุการณ์ เช่น brand check, token refresh) แสดงเป็น timeline ต่อ target ห้ามบันทึก token
- **Acceptance criteria:**
  1. **Given** target ที่ retry 2 ครั้งแล้วสำเร็จ **When** เปิด timeline **Then** เห็น 3 attempts พร้อมเหตุผลของ 2 ครั้งแรก และไม่มี token ใน log

#### FR-PUB-015 · Manual retry

- **ที่มา:** "Manual Retry" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ผู้มี `posts.publish` (หรือ `posts.schedule` สำหรับ retry ตามเวลาเดิม) กด retry target ที่ `FAILED` ได้ ระบบตรวจวันหมดอายุ แบรนด์ และ approval ก่อนเข้าคิวใหม่ target `UNKNOWN` ต้อง reconcile ก่อนจึง retry ได้
- **Acceptance criteria:**
  1. **Given** target `UNKNOWN` **When** กด Retry **Then** ระบบเริ่ม reconcile ก่อนและแจ้งผล ไม่ส่งซ้ำทันที

#### FR-PUB-016 · Reconciliation with provider

- **ที่มา:** "Reconciliation", "ตรวจสอบผลกับ Provider ก่อนส่งซ้ำ" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3) (Phase 2 กับ Mock 🧪)
- **รายละเอียด:** ตรวจผลจริงกับ provider ก่อนส่งซ้ำ: ใช้ idempotency/dedupe ของ provider เมื่อมี (Threads `creation_id`, X/Mastodon `Idempotency-Key`, LINE `X-Line-Retry-Key`, Bluesky `rkey`) มิฉะนั้น list โพสต์ล่าสุดของบัญชีในช่วงเวลาแล้ว match ด้วย marker/ข้อความ/เวลา ผลคือ `PUBLISHED` (เก็บ id/URL), ยืนยันว่าไม่มี (retry ได้), หรือยังไม่แน่ใจ (คง `UNKNOWN` และแจ้งคน)
- **Acceptance criteria:**
  1. **Given** target `UNKNOWN` บน FB และพบโพสต์ที่ข้อความตรงกันหลังเวลาส่ง **When** reconcile **Then** target เป็น `PUBLISHED` พร้อม post id และไม่มีการส่งซ้ำ
  2. **Given** ไม่พบโพสต์หลังตรวจครบหน้าต่างเวลา **When** reconcile **Then** target กลับเป็นพร้อม retry และบันทึกเหตุผล

#### FR-PUB-017 · No exactly-once guarantee

- **ที่มา:** "ห้ามรับประกัน Exactly-once หาก Provider ไม่รองรับ" · **Priority:** MVP · **Phase:** 2-3
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ระบบรับประกันแบบ at-least-once + idempotency + reconciliation เท่านั้น UI และเอกสารต้องไม่อ้างว่า exactly-once สำหรับ provider ที่ไม่มี dedupe และ capability matrix ระบุระดับการกันซ้ำของแต่ละ provider
- **Acceptance criteria:**
  1. **Given** หน้า capability ของ Instagram **When** ดูข้อมูล dedupe **Then** แสดงว่า `ไม่มี idempotency ใช้ reconciliation` ไม่ใช่ exactly-once

#### FR-PUB-018 · Post status DRAFT

- **ที่มา:** "DRAFT" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `DRAFT`: แบบร่างที่ยังไม่ส่งตรวจ แก้ไขได้อิสระ · เข้าสู่สถานะจาก: สร้างโพสต์ใหม่หรือ duplicate · ออกจากสถานะ: submit → `PENDING_REVIEW`; schedule โดยผู้มีสิทธิ์เมื่อ policy = automatic (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `DRAFT` **When** เกิดเหตุการณ์ สร้างโพสต์ใหม่หรือ duplicate **Then** สถานะเป็น `DRAFT` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `DRAFT` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

#### FR-PUB-019 · Post status PENDING_REVIEW

- **ที่มา:** "PENDING_REVIEW" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `PENDING_REVIEW`: รออนุมัติเวอร์ชันที่ส่ง · เข้าสู่สถานะจาก: submit for approval · ออกจากสถานะ: approve → `APPROVED`; reject → `REJECTED`; request changes → `DRAFT`; แก้ไขเนื้อหา → `DRAFT` (คำขอเดิมถูกยกเลิก) (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `PENDING_REVIEW` **When** เกิดเหตุการณ์ submit for approval **Then** สถานะเป็น `PENDING_REVIEW` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `PENDING_REVIEW` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

#### FR-PUB-020 · Post status APPROVED

- **ที่มา:** "APPROVED" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `APPROVED`: อนุมัติแล้วแต่ยังไม่ตั้งเวลา · เข้าสู่สถานะจาก: การอนุมัติครบทุกระดับ · ออกจากสถานะ: schedule/queue → `SCHEDULED`; แก้ไขสำคัญ → re-approval; revoke → `PENDING_REVIEW` (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `APPROVED` **When** เกิดเหตุการณ์ การอนุมัติครบทุกระดับ **Then** สถานะเป็น `APPROVED` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `APPROVED` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

#### FR-PUB-021 · Post status REJECTED

- **ที่มา:** "REJECTED" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `REJECTED`: ถูกปฏิเสธพร้อมเหตุผล · เข้าสู่สถานะจาก: reviewer reject · ออกจากสถานะ: แก้ไขแล้วส่งใหม่ → `DRAFT` → `PENDING_REVIEW` (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `REJECTED` **When** เกิดเหตุการณ์ reviewer reject **Then** สถานะเป็น `REJECTED` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `REJECTED` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

#### FR-PUB-022 · Post status SCHEDULED

- **ที่มา:** "SCHEDULED" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `SCHEDULED`: มีเวลาเผยแพร่แล้ว รอถึงเวลา · เข้าสู่สถานะจาก: schedule/add to queue หลังอนุมัติ · ออกจากสถานะ: ถึงเวลา → `QUEUED`; pause → `PAUSED`; cancel → `CANCELLED`; หมดอายุ → `EXPIRED` (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `SCHEDULED` **When** เกิดเหตุการณ์ schedule/add to queue หลังอนุมัติ **Then** สถานะเป็น `SCHEDULED` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `SCHEDULED` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

#### FR-PUB-023 · Post status QUEUED

- **ที่มา:** "QUEUED" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `QUEUED`: ถึงเวลาและถูกส่งเข้าคิว worker แล้ว · เข้าสู่สถานะจาก: scheduler dispatch ผ่าน outbox · ออกจากสถานะ: worker หยิบ → `PROCESSING`; emergency stop → `PAUSED` (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `QUEUED` **When** เกิดเหตุการณ์ scheduler dispatch ผ่าน outbox **Then** สถานะเป็น `QUEUED` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `QUEUED` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

#### FR-PUB-024 · Post status PROCESSING

- **ที่มา:** "PROCESSING" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `PROCESSING`: worker กำลังเรียก provider · เข้าสู่สถานะจาก: worker เริ่มงาน · ออกจากสถานะ: สำเร็จ → `PUBLISHED`; ล้มเหลวถาวร → `FAILED`; ยืนยันผลไม่ได้ → `UNKNOWN` (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `PROCESSING` **When** เกิดเหตุการณ์ worker เริ่มงาน **Then** สถานะเป็น `PROCESSING` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `PROCESSING` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

#### FR-PUB-025 · Post status PUBLISHED

- **ที่มา:** "PUBLISHED" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `PUBLISHED`: ทุก target เผยแพร่สำเร็จ (มี provider post id/URL) · เข้าสู่สถานะจาก: ทุก target สำเร็จ · ออกจากสถานะ: สถานะสุดท้าย (แก้ไข/ลบบนแพลตฟอร์มเป็นเหตุการณ์แยก) (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `PUBLISHED` **When** เกิดเหตุการณ์ ทุก target สำเร็จ **Then** สถานะเป็น `PUBLISHED` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `PUBLISHED` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

#### FR-PUB-026 · Post status PARTIALLY_PUBLISHED

- **ที่มา:** "PARTIALLY_PUBLISHED" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `PARTIALLY_PUBLISHED`: บาง target สำเร็จ บาง target ไม่สำเร็จ/หยุด · เข้าสู่สถานะจาก: สถานะรวมจาก target · ออกจากสถานะ: retry target ที่ล้มเหลวสำเร็จ → `PUBLISHED` (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `PARTIALLY_PUBLISHED` **When** เกิดเหตุการณ์ สถานะรวมจาก target **Then** สถานะเป็น `PARTIALLY_PUBLISHED` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `PARTIALLY_PUBLISHED` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

#### FR-PUB-027 · Post status FAILED

- **ที่มา:** "FAILED" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `FAILED`: ล้มเหลวหลัง retry อัตโนมัติครบหรือ error ที่ retry ไม่ได้ · เข้าสู่สถานะจาก: worker · ออกจากสถานะ: manual retry → `QUEUED`; cancel → `CANCELLED`; หมดอายุ → `EXPIRED` (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `FAILED` **When** เกิดเหตุการณ์ worker **Then** สถานะเป็น `FAILED` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `FAILED` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

#### FR-PUB-028 · Post status UNKNOWN

- **ที่มา:** "UNKNOWN" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `UNKNOWN`: ส่งแล้วแต่ยืนยันผลไม่ได้ · เข้าสู่สถานะจาก: timeout หลังส่ง · ออกจากสถานะ: reconcile → `PUBLISHED` หรือพร้อม retry (`FAILED` → retry) หรือคงไว้ให้คนตัดสิน (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `UNKNOWN` **When** เกิดเหตุการณ์ timeout หลังส่ง **Then** สถานะเป็น `UNKNOWN` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `UNKNOWN` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

#### FR-PUB-029 · Post status CANCELLED

- **ที่มา:** "CANCELLED" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `CANCELLED`: ถูกยกเลิกก่อนเผยแพร่ · เข้าสู่สถานะจาก: ผู้ใช้/automation/MCP ยกเลิก, บทความถูก unpublish, ประกาศยกเลิก · ออกจากสถานะ: สถานะสุดท้าย (duplicate เพื่อเริ่มใหม่) (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `CANCELLED` **When** เกิดเหตุการณ์ ผู้ใช้/automation/MCP ยกเลิก, บทความถูก unpublish, ประกาศยกเลิก **Then** สถานะเป็น `CANCELLED` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `CANCELLED` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

#### FR-PUB-030 · Post status EXPIRED

- **ที่มา:** "EXPIRED" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `EXPIRED`: เลยวันหมดอายุของเนื้อหาก่อนเผยแพร่ · เข้าสู่สถานะจาก: expiry check · ออกจากสถานะ: สถานะสุดท้าย เว้นแต่แก้วันหมดอายุพร้อมเหตุผลและอนุมัติใหม่ (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `EXPIRED` **When** เกิดเหตุการณ์ expiry check **Then** สถานะเป็น `EXPIRED` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `EXPIRED` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

#### FR-PUB-031 · Post status PAUSED

- **ที่มา:** "PAUSED" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สถานะ `PAUSED`: หยุดชั่วคราว (pause queue, emergency stop, blackout, source changed, reauth required) · เข้าสู่สถานะจาก: การหยุดระดับต่าง ๆ · ออกจากสถานะ: resume → `SCHEDULED`/`QUEUED` หลังตรวจกฎ; หมดอายุระหว่างหยุด → `EXPIRED` (ทุกการเปลี่ยนสถานะผ่าน state machine เดียว บันทึก audit/history และใช้ได้ทั้งระดับโพสต์และ post target ตามความเหมาะสม)
- **Acceptance criteria:**
  1. **Given** โพสต์อยู่ในสถานะที่นำไปสู่ `PAUSED` **When** เกิดเหตุการณ์ การหยุดระดับต่าง ๆ **Then** สถานะเป็น `PAUSED` และมีบันทึกการเปลี่ยนสถานะพร้อมผู้กระทำและเวลา
  2. **Given** โพสต์อยู่ในสถานะ `PAUSED` **When** มีคำสั่งเปลี่ยนไปสถานะที่ไม่อยู่ในรายการที่อนุญาต **Then** ระบบปฏิเสธด้วย 409 `invalid_state`

<a id="fr-med"></a>

### 4.8 FR-MED — Media Library (§6.8)

#### FR-MED-001 · AWS S3 storage

- **ที่มา:** "AWS S3" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2) · 🔑 AWS credentials
- **รายละเอียด:** เก็บสื่อบน AWS S3 ผ่าน storage interface (credential เป็น env/secret ไม่ hard-code, IAM จำกัดเฉพาะ bucket) อัปโหลดตรงจาก browser ด้วย presigned PUT/multipart และ backend ยืนยันไฟล์หลังอัปโหลด
- **Acceptance criteria:**
  1. **Given** ตั้งค่า S3 bucket แล้ว **When** อัปโหลดรูป **Then** ไฟล์อยู่ใน bucket และมีแถวใน `media_assets` ผูกแบรนด์ พร้อม checksum

#### FR-MED-002 · S3-compatible storage

- **ที่มา:** "S3 Compatible Storage" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** รองรับ endpoint S3-compatible (เช่น MinIO, Wasabi) ผ่านการตั้งค่า endpoint/region/path-style
- **Acceptance criteria:**
  1. **Given** ตั้งค่า MinIO ใน development **When** อัปโหลดและอ่านไฟล์ **Then** ทำงานเหมือน S3

#### FR-MED-003 · Cloudflare R2

- **ที่มา:** "Cloudflare R2" · **Priority:** Later · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** รองรับ Cloudflare R2 ผ่าน S3 API (ทดสอบ signed URL และ public bucket ตามข้อจำกัดของ R2)
- **Acceptance criteria:**
  1. **Given** ตั้งค่า R2 **When** สร้าง signed URL **Then** provider ดึงไฟล์ได้ภายในอายุ URL

#### FR-MED-004 · Local storage for development

- **ที่มา:** "Local Storage สำหรับ Development" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** driver local filesystem สำหรับ development/test เท่านั้น ห้ามใช้เมื่อ `APP_ENV=production` (config validation ปฏิเสธ)
- **Acceptance criteria:**
  1. **Given** `APP_ENV=production` และ `STORAGE_DRIVER=local` **When** เริ่มระบบ **Then** config validation ล้มเหลวพร้อมข้อความ

#### FR-MED-005 · Folder management

- **ที่มา:** "Folder Management" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สร้าง/เปลี่ยนชื่อ/ย้าย/ลบโฟลเดอร์ (`media_folders`) ภายในแบรนด์ โฟลเดอร์ที่มีไฟล์ลบได้เมื่อย้ายไฟล์ออกหรือยืนยันลบทั้งหมด
- **Acceptance criteria:**
  1. **Given** โฟลเดอร์มีไฟล์ที่ถูกใช้ในโพสต์ที่ตั้งเวลาไว้ **When** ลบโฟลเดอร์ **Then** ระบบปฏิเสธและแสดงโพสต์ที่ใช้อยู่

#### FR-MED-006 · Media tags

- **ที่มา:** "Tags" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ติดแท็กสื่อ (เช่น `poster`, `reel`, `tcas70`, `brand_asset`) และกรองด้วยแท็ก
- **Acceptance criteria:**
  1. **Given** ติดแท็ก `poster` ให้รูป **When** กรองด้วย `poster` **Then** เห็นรูปนั้น

#### FR-MED-007 · Media search

- **ที่มา:** "Search" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ค้นหาสื่อตามชื่อไฟล์ แท็ก โฟลเดอร์ ประเภท ขนาด วันที่ alt text ภายในแบรนด์ที่มีสิทธิ์
- **Acceptance criteria:**
  1. **Given** ค้นหา `จุฬา` **When** กด Enter **Then** ได้สื่อที่ชื่อ/แท็ก/alt text ตรง เฉพาะแบรนด์ที่มีสิทธิ์

#### FR-MED-008 · Image preview

- **ที่มา:** "Image Preview" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** แสดง thumbnail และ preview ขนาดใหญ่ของรูป ผ่าน URL ชั่วคราวที่ตรวจสิทธิ์
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ไม่มีสิทธิ์แบรนด์นั้น **When** เปิด URL preview ของสื่อ **Then** ได้ 404

#### FR-MED-009 · Video preview

- **ที่มา:** "Video Preview" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** เล่นวิดีโอใน browser (ใช้ไฟล์ preview ที่ transcode แล้วถ้ามี) พร้อม poster frame
- **Acceptance criteria:**
  1. **Given** วิดีโอ MOV ที่ browser เล่นไม่ได้ **When** เปิด preview **Then** เล่นจากไฟล์ preview MP4 ที่ระบบสร้าง

#### FR-MED-010 · Thumbnail generation

- **ที่มา:** "Thumbnail Generation" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** สร้าง thumbnail ของรูปและวิดีโอ (FFmpeg frame) เก็บใน path `thumbnails/YYYY-MM/` ผ่าน background job
- **Acceptance criteria:**
  1. **Given** อัปโหลดวิดีโอ **When** job ประมวลผลเสร็จ **Then** มี thumbnail ใน `thumbnails/YYYY-MM/` และแสดงในคลัง

#### FR-MED-011 · Image compression

- **ที่มา:** "Image Compression" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** บีบอัดรูปให้อยู่ในขนาดไฟล์ที่ปลายทางรับได้โดยคงคุณภาพตามเกณฑ์ เก็บต้นฉบับไว้เสมอ
- **Acceptance criteria:**
  1. **Given** รูป 12MB **When** เลือกบีบอัดสำหรับ IG **Then** ได้ไฟล์ใหม่ที่อยู่ในขีดจำกัดและต้นฉบับยังอยู่

#### FR-MED-012 · Image resize & crop

- **ที่มา:** "Image Resize" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** resize/crop รูปเป็น preset หรือขนาดกำหนดเอง พร้อม focal point ที่ผู้ใช้เลือก
- **Acceptance criteria:**
  1. **Given** รูป 4000×3000 และ preset 1080×1350 **When** resize **Then** ได้ไฟล์ 1080×1350 ที่ crop ตาม focal point

#### FR-MED-013 · Video transcoding

- **ที่มา:** "Video Transcoding" · **Priority:** Should · **Phase:** 2-5
- **สถานะ:** ⏳ Planned (Phase 2-5)
- **รายละเอียด:** transcode วิดีโอด้วย FFmpeg (เช่น H.264/AAC MP4, ปรับ bitrate/ความละเอียด) ใน worker แยกคิว จำกัด concurrency และเวลา
- **Acceptance criteria:**
  1. **Given** วิดีโอ HEVC ที่ปลายทางไม่รับ **When** สั่ง transcode **Then** ได้ MP4 H.264 ที่ผ่าน spec ของปลายทาง และ job ที่เกินเวลาถูกยกเลิกพร้อมแจ้ง

#### FR-MED-014 · FFmpeg-based processing

- **ที่มา:** "ใช้ FFmpeg สำหรับประมวลผลวิดีโอ" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** การอ่าน metadata, thumbnail และ transcode ใช้ FFmpeg/ffprobe ที่ติดตั้งใน image ของ worker เรียกแบบมี argument list (ไม่ผ่าน shell) พร้อม timeout และจำกัด resource
- **Acceptance criteria:**
  1. **Given** ชื่อไฟล์ที่มีอักขระพิเศษ `; rm -rf` **When** ประมวลผลวิดีโอ **Then** ไม่มีการตีความเป็นคำสั่ง shell (ไม่มี command injection)

#### FR-MED-015 · Media duplicate detection

- **ที่มา:** "Duplicate Detection" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ตรวจไฟล์ซ้ำด้วย SHA-256 (ซ้ำทุกไบต์) และ perceptual hash สำหรับรูป (คล้ายกัน) ภายในแบรนด์ แจ้งก่อนบันทึกซ้ำ
- **Acceptance criteria:**
  1. **Given** อัปโหลดไฟล์เดิมซ้ำ **When** อัปโหลดเสร็จ **Then** ระบบแจ้งว่ามีไฟล์นี้แล้วและเสนอให้ใช้ไฟล์เดิม

#### FR-MED-016 · Media metadata

- **ที่มา:** "Metadata" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** เก็บ metadata: ชนิด MIME จริง, ขนาด, มิติ, ความยาว, codec, alt text, ผู้อัปโหลด, checksum ลบ EXIF ที่เป็นข้อมูลส่วนบุคคล (เช่น GPS) ออกจากไฟล์ที่ใช้เผยแพร่
- **Acceptance criteria:**
  1. **Given** รูปที่มี GPS ใน EXIF **When** ใช้รูปในโพสต์ **Then** ไฟล์ที่ส่งไปแพลตฟอร์มไม่มีข้อมูล GPS

#### FR-MED-017 · Media usage history

- **ที่มา:** "Media Usage History" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** บันทึกว่าสื่อแต่ละชิ้นถูกใช้ในโพสต์/เวอร์ชัน/แพลตฟอร์มใด เมื่อไร (ผ่าน `post_media`) ใช้ป้องกันการลบสื่อที่กำลังจะใช้
- **Acceptance criteria:**
  1. **Given** รูปถูกใช้ใน 2 โพสต์ **When** เปิดรายละเอียดรูป **Then** เห็นรายการ 2 โพสต์พร้อมสถานะ

#### FR-MED-018 · Brand-specific media library

- **ที่มา:** "Brand-specific Media Library" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** คลังสื่อแยกต่อแบรนด์ (`media_assets.brand_id` + composite FK) ผู้ใช้เห็นเฉพาะแบรนด์ที่มีสิทธิ์ และโพสต์แนบได้เฉพาะสื่อของแบรนด์เดียวกัน
- **Acceptance criteria:**
  1. **Given** editor จำกัดเฉพาะ แบรนด์ B **When** ขอสื่อของ แบรนด์ A ด้วย id **Then** ได้ 404

#### FR-MED-019 · Preset size 1080×1350

- **ที่มา:** "1080 × 1350" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** preset ขนาด 1080 × 1350 (portrait 4:5 สำหรับ feed (IG/FB)) ใช้ได้ทั้ง resize รูปและเป็นเป้าหมายของการ transcode วิดีโอ
- **Acceptance criteria:**
  1. **Given** รูปต้นฉบับขนาดใดก็ได้ **When** เลือก preset 1080 × 1350 **Then** ได้ไฟล์ใหม่ขนาด 1080×1350 พอดี และแสดงใน preview ตามสัดส่วน

#### FR-MED-020 · Preset size 1080×1080

- **ที่มา:** "1080 × 1080" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** preset ขนาด 1080 × 1080 (square 1:1) ใช้ได้ทั้ง resize รูปและเป็นเป้าหมายของการ transcode วิดีโอ
- **Acceptance criteria:**
  1. **Given** รูปต้นฉบับขนาดใดก็ได้ **When** เลือก preset 1080 × 1080 **Then** ได้ไฟล์ใหม่ขนาด 1080×1080 พอดี และแสดงใน preview ตามสัดส่วน

#### FR-MED-021 · Preset size 1080×1920

- **ที่มา:** "1080 × 1920" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** preset ขนาด 1080 × 1920 (vertical 9:16 สำหรับ Reels/Stories/Shorts) ใช้ได้ทั้ง resize รูปและเป็นเป้าหมายของการ transcode วิดีโอ
- **Acceptance criteria:**
  1. **Given** รูปต้นฉบับขนาดใดก็ได้ **When** เลือก preset 1080 × 1920 **Then** ได้ไฟล์ใหม่ขนาด 1080×1920 พอดี และแสดงใน preview ตามสัดส่วน

#### FR-MED-022 · Preset size 1600×900

- **ที่มา:** "1600 × 900" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** preset ขนาด 1600 × 900 (landscape 16:9 สำหรับลิงก์/X/LinkedIn/YouTube thumbnail) ใช้ได้ทั้ง resize รูปและเป็นเป้าหมายของการ transcode วิดีโอ
- **Acceptance criteria:**
  1. **Given** รูปต้นฉบับขนาดใดก็ได้ **When** เลือก preset 1600 × 900 **Then** ได้ไฟล์ใหม่ขนาด 1600×900 พอดี และแสดงใน preview ตามสัดส่วน

#### FR-MED-023 · Custom resolution

- **ที่มา:** "Custom Resolution" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** กำหนดความกว้าง/สูงเอง (จำกัดช่วงที่ปลอดภัย เช่น 100-4096 px) พร้อมโหมด fit/fill/crop
- **Acceptance criteria:**
  1. **Given** ระบุ 5000×5000 **When** สั่ง resize **Then** ได้ 422 พร้อมช่วงที่อนุญาต

#### FR-MED-024 · Existing bucket layout

- **ที่มา:** "รองรับโครงสร้าง Storage เดิมของเจ้าของ" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2) · 🔑 AWS credentials
- **รายละเอียด:** ใช้ bucket `dream-social-media` และ path เดิม `posters/YYYY-MM/`, `reels/YYYY-MM/`, `images/YYYY-MM/`, `videos/YYYY-MM/`, `thumbnails/YYYY-MM/` (YYYY-MM ตามเวลา Asia/Bangkok ของการอัปโหลด) และนำเข้า (index) ไฟล์ที่มีอยู่แล้วเข้าคลังโดยไม่ย้ายไฟล์
- **Acceptance criteria:**
  1. **Given** อัปโหลด Reel วันที่ 2026-12-21 **When** บันทึก **Then** object key ขึ้นต้นด้วย `reels/2026-12/`
  2. **Given** มีไฟล์เดิมใน `posters/2026-11/` **When** รันคำสั่งนำเข้า **Then** ไฟล์ปรากฏในคลังของ แบรนด์ A โดย object เดิมไม่ถูกย้ายหรือแก้ไข

#### FR-MED-025 · Signed URLs

- **ที่มา:** "ใช้ Signed URL ตามความเหมาะสม" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ไฟล์ส่วนตัวเข้าถึงผ่าน signed URL อายุสั้นสำหรับ UI (เช่น 15 นาที) และ signed URL สำหรับ provider ที่สร้างตอน dispatch ไม่ใช่ตอนตั้งเวลา
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ copy URL preview ไปเปิดหลังหมดอายุ **When** เปิด URL **Then** ได้ 403 จาก S3

#### FR-MED-026 · Signed URL lifetime sufficient for provider fetch

- **ที่มา:** "ตรวจสอบว่า URL มีอายุเพียงพอสำหรับ Provider ดึงไฟล์" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** อายุ signed URL ที่ส่งให้ provider ≥ เวลาประมวลผลสูงสุดที่คาดของ provider + margin (ค่าต่อ provider ใน capability matrix เช่น IG/Threads container, TikTok PULL_FROM_URL) ถ้า provider ต้องใช้ verified domain/ไม่ redirect ต้องใช้ URL ที่ตรงตามนั้น
- **Acceptance criteria:**
  1. **Given** provider Instagram ที่ใช้เวลาประมวลผลวิดีโอได้นาน **When** สร้าง signed URL ตอน dispatch **Then** อายุ URL ≥ ค่าที่กำหนดใน capability ของ IG และบันทึกเวลาหมดอายุใน attempt
  2. **Given** URL หมดอายุก่อน container เสร็จ **When** provider แจ้ง error ดึงไฟล์ไม่ได้ **Then** ระบบสร้าง URL ใหม่และ retry โดยไม่สร้างโพสต์ซ้ำ

#### FR-MED-027 · Media upload security (type & size limits)

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ตรวจชนิดไฟล์จาก magic bytes (allowlist: JPEG, PNG, WebP, GIF, MP4, MOV) จำกัดขนาด (ค่าเริ่มต้นรูป 20MB วิดีโอ 1GB ปรับได้) ปฏิเสธ SVG/HTML และตั้ง `Content-Disposition`/`Content-Type` ถูกต้องเมื่อให้ดาวน์โหลด
- **Acceptance criteria:**
  1. **Given** ไฟล์ SVG ที่มี script **When** อัปโหลด **Then** ถูกปฏิเสธ 422
  2. **Given** วิดีโอเกินขนาดสูงสุด **When** เริ่มอัปโหลด **Then** ถูกปฏิเสธก่อนอัปโหลดทั้งไฟล์ (ตรวจจาก metadata) และ backend ตรวจซ้ำ

<a id="fr-apr"></a>

### 4.9 FR-APR — Approval Workflow (§6.9)

#### FR-APR-001 · Manual approval

- **ที่มา:** "Manual Approval" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** reviewer (ผู้มี `posts.approve` ในแบรนด์นั้น) อนุมัติเวอร์ชันที่ส่งมาด้วยตนเอง เป็นโหมดเริ่มต้นของทุกแบรนด์ · ผู้ที่มี `posts.publish` ในแบรนด์นั้นไม่ต้องขออนุมัติ (ADR-022)
- **Acceptance criteria:**
  1. **Given** โพสต์ `PENDING_REVIEW` ของ แบรนด์ A **When** reviewer ที่มีสิทธิ์แบรนด์นี้กดอนุมัติ **Then** สถานะเป็น `APPROVED` และ `approval_history` บันทึกผู้อนุมัติ เวลา และ version id
  2. **Given** reviewer ที่ถูกจำกัดเฉพาะ แบรนด์ B **When** พยายามอนุมัติโพสต์ แบรนด์ A **Then** ได้ 404

#### FR-APR-002 · Automatic approval

- **ที่มา:** "Automatic Approval" · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** แบรนด์ที่ตั้ง `mode = automatic` ข้ามขั้นอนุมัติ (บันทึกว่าอนุมัติโดยระบบ) ยกเว้นงานที่ AI สร้างเมื่อ `allow_ai_self_approval = false` ซึ่งยังต้องมีคนอนุมัติ · สิ่งที่ส่งด้วย API key ธรรมดาขึ้นกับ `via_api_key` ของแบรนด์ด้วย (FR-APR-016)
- **Acceptance criteria:**
  1. **Given** แบรนด์ mode automatic และ editor สร้างโพสต์ **When** กดตั้งเวลา **Then** ได้ `APPROVED` โดย actor = system และตั้งเวลาได้ทันที
  2. **Given** แบรนด์ mode automatic แต่ draft สร้างโดย AI agent **When** AI เรียก schedule **Then** ระบบบังคับส่งเข้า `PENDING_REVIEW`

#### FR-APR-003 · Multi-level approval

- **ที่มา:** "Multi-level Approval" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** approval หลายระดับตาม `approval_policy.levels` (1-5) แต่ละระดับกำหนด role/ผู้อนุมัติ ต้องผ่านตามลำดับ และผู้อนุมัติคนเดียวกันอนุมัติซ้ำหลายระดับไม่ได้
- **Acceptance criteria:**
  1. **Given** policy 2 ระดับ **When** reviewer A อนุมัติระดับ 1 แล้วพยายามอนุมัติระดับ 2 **Then** ถูกปฏิเสธ ต้องเป็นผู้อนุมัติคนอื่น

#### FR-APR-004 · Risk-based approval

- **ที่มา:** "Risk-based Approval" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** `mode = risk_based`: ประเมินความเสี่ยงจากกฎ (มีวันที่/ตัวเลข/ค่าใช้จ่าย, สร้างโดย AI, ปลายทาง LINE/X ที่มีค่าใช้จ่าย, คำต้องห้าม, ลิงก์ภายนอก) ความเสี่ยงต่ำอนุมัติอัตโนมัติ ความเสี่ยงสูงต้องอนุมัติด้วยมือ แสดงเหตุผลของคะแนน
- **Acceptance criteria:**
  1. **Given** โพสต์ AI ที่มีวันปิดรับสมัคร **When** ประเมินความเสี่ยง **Then** ระดับ high และต้องมีคนอนุมัติ พร้อมเหตุผล `contains_deadline`, `ai_generated`

#### FR-APR-005 · Approval policy by brand

- **ที่มา:** "Approval by Brand" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** แต่ละแบรนด์มี approval policy ของตัวเอง (FR-WS-011) และรายชื่อผู้อนุมัติของแบรนด์
- **Acceptance criteria:**
  1. **Given** แบรนด์ A = manual, แบรนด์ B = automatic **When** สร้างโพสต์ของทั้งสองแบรนด์ **Then** โพสต์ แบรนด์ A ต้องอนุมัติ ส่วน แบรนด์ B ไม่ต้อง

#### FR-APR-006 · Approval rules by platform

- **ที่มา:** "Approval by Platform" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** กำหนดเงื่อนไขเพิ่มต่อแพลตฟอร์ม เช่น LINE OA broadcast และ X ต้องอนุมัติเสมอแม้แบรนด์เป็น automatic
- **Acceptance criteria:**
  1. **Given** แบรนด์ automatic แต่ LINE ตั้งให้ต้องอนุมัติ **When** โพสต์ไป FB + LINE **Then** target FB อนุมัติอัตโนมัติ target LINE รออนุมัติ

#### FR-APR-007 · Approval via ChatGPT (MCP)

- **ที่มา:** "Approval via ChatGPT" · **Priority:** Later · **Phase:** 4-5
- **สถานะ:** ⏳ Planned (Phase 4-5)
- **รายละเอียด:** ผู้ใช้ที่เป็นมนุษย์และมี `posts.approve` อนุมัติผ่าน MCP tool `approve_post` ได้ (OAuth scope `social:approve`) โดยต้องระบุ version id ที่เห็น มี dry-run และบันทึกว่าอนุมัติผ่าน MCP client ใด token ของ AI agent/API key แบบ AI อนุมัติไม่ได้
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ reviewer เชื่อม ChatGPT ด้วย scope `social:approve` **When** สั่ง `อนุมัติโพสต์นี้` และยืนยันใน ChatGPT **Then** โพสต์เป็น `APPROVED` และ audit มี `actor_type` ของ MCP OAuth พร้อม client id
  2. **Given** version id ที่ส่งมาไม่ใช่เวอร์ชันล่าสุด **When** เรียก `approve_post` **Then** tool error `version_conflict`

#### FR-APR-008 · Approval history

- **ที่มา:** "Approval History" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** เก็บประวัติทุกการกระทำ (submit, approve, reject, request changes, revoke, auto-approve, invalidated) พร้อม version id ผู้กระทำ เวลา ความเห็น ใน `approval_history` (append-only)
- **Acceptance criteria:**
  1. **Given** โพสต์ผ่าน submit → request changes → submit → approve **When** เปิดประวัติ **Then** เห็น 4 รายการเรียงเวลาพร้อม version id ของแต่ละครั้ง

#### FR-APR-009 · Approval comments

- **ที่มา:** "Approval Comments" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ความเห็นระหว่าง reviewer และผู้เขียนผูกกับเวอร์ชัน (และตำแหน่งข้อความถ้ามี) แจ้งเตือนผู้เกี่ยวข้อง
- **Acceptance criteria:**
  1. **Given** reviewer เขียนความเห็น **When** บันทึก **Then** ผู้เขียนได้รับแจ้งเตือนและเห็นความเห็นในหน้าโพสต์

#### FR-APR-010 · Request changes

- **ที่มา:** "Request Changes" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** reviewer ขอแก้ไขพร้อมเหตุผล (บังคับกรอก) สถานะกลับเป็น `DRAFT` และผู้เขียนได้รับแจ้ง
- **Acceptance criteria:**
  1. **Given** reviewer กด Request Changes โดยไม่กรอกเหตุผล **When** ส่ง **Then** ได้ 422
  2. **Given** กรอกเหตุผลแล้ว **When** ส่ง **Then** โพสต์กลับเป็น `DRAFT` และผู้เขียนได้รับแจ้ง

#### FR-APR-011 · Reject

- **ที่มา:** "Reject" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** reviewer ปฏิเสธพร้อมเหตุผล สถานะ `REJECTED` (ต้องแก้และส่งใหม่จึงจะเข้าสู่การอนุมัติได้)
- **Acceptance criteria:**
  1. **Given** reviewer ปฏิเสธพร้อมเหตุผล **When** บันทึก **Then** สถานะ `REJECTED` และตั้งเวลาไม่ได้

#### FR-APR-012 · Revoke approval

- **ที่มา:** "Revoke Approval" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ผู้อนุมัติหรือ manager ถอนการอนุมัติของโพสต์ที่ยังไม่เผยแพร่ได้ target ที่ `SCHEDULED`/`QUEUED` ถูกนำออกจากคิว (`PAUSED` หรือกลับเป็น `PENDING_REVIEW`) งานที่ `PROCESSING` แล้วไม่สามารถดึงกลับได้และระบบแจ้งให้ทราบ
- **Acceptance criteria:**
  1. **Given** โพสต์ `SCHEDULED` อีก 1 ชม. **When** reviewer กด Revoke **Then** สถานะกลับเป็น `PENDING_REVIEW` และไม่มีการเผยแพร่เมื่อถึงเวลา

#### FR-APR-013 · Approval bound to content version

- **ที่มา:** "Approval ต้องผูกกับ Content Version" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** การอนุมัติอ้างอิง `post_versions.id` และ hash ของเนื้อหาที่มีผล (ข้อความ สื่อ ปลายทาง เวลา ลิงก์) worker ตรวจว่า version ที่จะส่งตรงกับ version ที่อนุมัติก่อนเรียก provider
- **Acceptance criteria:**
  1. **Given** อนุมัติเวอร์ชัน 3 แล้วมีการแก้เป็นเวอร์ชัน 4 **When** ถึงเวลาเผยแพร่ **Then** worker ไม่ส่งเวอร์ชัน 4 จนกว่าจะอนุมัติใหม่ และไม่ส่งเวอร์ชัน 3 ที่ล้าสมัยแทน

#### FR-APR-014 · Re-approval after material change

- **ที่มา:** "หากมีการเปลี่ยนแปลงข้อความ รูปภาพ บัญชีปลายทาง หรือข้อมูลสำคัญหลังอนุมัติ ให้ตรวจสอบสิทธิ์อนุมัติใหม่ตาม Policy" · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** การเปลี่ยนข้อความ รูป/วิดีโอ บัญชีปลายทาง ลิงก์ หรือข้อมูลสำคัญ (เช่น วันที่ในโพสต์ เวลาเผยแพร่ถ้า policy กำหนด) หลังอนุมัติ ทำให้การอนุมัติเดิมเป็น `invalidated` และต้องผ่าน policy อีกครั้ง การเปลี่ยนที่ไม่สำคัญ (เช่น แท็กภายใน) ไม่กระทบ — นิยาม "ข้อมูลสำคัญ" ตั้งค่าได้ต่อแบรนด์
- **Acceptance criteria:**
  1. **Given** โพสต์ `APPROVED` + `SCHEDULED` **When** editor เพิ่มบัญชีปลายทาง X **Then** การอนุมัติเป็น invalidated โพสต์กลับเป็น `PENDING_REVIEW` และ reviewer ได้รับแจ้งพร้อม diff
  2. **Given** แก้เฉพาะแท็กภายในของโพสต์ **When** บันทึก **Then** การอนุมัติยังมีผล

#### FR-APR-015 · AI agent cannot approve its own work by default

- **ที่มา:** "AI Agent ไม่สามารถอนุมัติงานของตัวเองได้โดยค่าเริ่มต้น" · **Priority:** MVP · **Phase:** 1 / 2
- **สถานะ:** ✅ Implemented (Phase 1) ระดับสิทธิ์ · `TestAIAgentCannotApproveOrPublish`, `TestAPIKeysAndAIAgentLimits` · ⏳ Planned (Phase 2) ระดับ workflow
- **รายละเอียด:** role `ai_agent` และ API key แบบ `is_ai_agent` ไม่มี `posts.approve`/`posts.publish` (บังคับแล้วใน Phase 1) และใน workflow: ผู้สร้างเวอร์ชันที่เป็น AI ไม่นับเป็นผู้อนุมัติของเวอร์ชันนั้น เว้นแต่ owner เปิด `allow_ai_self_approval` ของแบรนด์ (บันทึก audit)
- **Acceptance criteria:**
  1. **Given** key แบบ AI agent **When** สร้างด้วย scope `posts.approve` **Then** ได้ 422 `validation_failed`
  2. **Given** role `ai_agent` **When** ตรวจสิทธิ์ `posts.approve`, `posts.publish` **Then** ไม่มีทั้งคู่
  3. **Given** Phase 2: draft ที่ AI สร้าง **When** AI พยายามเรียก approve ผ่านช่องทางใด ๆ **Then** ถูกปฏิเสธ

#### FR-APR-016 · AI text sent with an API key: approve at once or wait for a person

- **ที่มา:** การตัดสินใจของเจ้าของโครงการ 2027-01-01 ([ADR-023](ARCHITECTURE.md), ต่างจาก §6.9) · **Priority:** Should · **Phase:** 2
- **สถานะ:** ✅ Implemented · `TestAITextThroughAnOrdinaryKeyGoesOutAtOnce`, `TestOnlyASubmitThatNamesWhatItSendsIsApprovedAtOnce`, `TestWhatAKeySendsWaitsForAPerson`, `TestChangingWhatHappensToAITextThroughAKey`, `TestARuleOfAnOrdinaryKeyWaitsForAPerson`, `TestASeriesOfAnOrdinaryKeyFollowsTheChoiceOfTheBrand`, `TestWhatHappensToAITextThroughAKeyIsChosenByAPerson`
- **รายละเอียด:** แบรนด์เลือก `approval_policy.via_api_key` สำหรับโพสต์ที่โปรแกรมส่งด้วย API key ธรรมดา: `approve` (ค่าเริ่มต้น) ออกได้ทันทีตามสิทธิ์ของ key หรือ `wait` ทุกโพสต์รอจนคนกดอนุมัติ และ key ข้ามหรืออนุมัติเองไม่ได้ ไม่ว่าใครเขียน
- **Acceptance criteria:**
  1. **Given** แบรนด์ที่ยังไม่เคยเลือก **When** อ่านนโยบาย **Then** ได้ `via_api_key = approve`
  2. **Given** `approve` และ key มี `posts.publish` **When** เผยแพร่พร้อม `version_id` หรือส่งอนุมัติข้อความของ AI โดยระบุ `version_id`/`content_hash` **Then** ออกได้โดยไม่ต้องมีคนอนุมัติ และประวัติไม่บันทึกว่าคนอนุมัติ
  3. **Given** `wait` **When** key ตั้งเวลาหรือเผยแพร่เวอร์ชันที่ยังไม่อนุมัติ **Then** ถูกปฏิเสธ การส่งหรือแก้โดย key เข้า `PENDING_REVIEW` และการกดอนุมัติด้วย key ได้ 403 `person_approval_required` รวมถึงโพสต์ที่คนเขียนและส่ง; MCP client อนุมัติสิ่งที่ key ส่งไม่ได้
  4. **Given** `wait` **When** คนอนุมัติแล้ว **Then** key ตั้งเวลาหรือเผยแพร่เวอร์ชันนั้นได้ และชุดโพสต์ซ้ำหรือกฎอัตโนมัติที่ key สร้างรอคนทุกครั้ง
  5. **Given** แบรนด์เลือก `wait` **When** แก้นโยบายโดยไม่ส่ง `via_api_key` **Then** ค่ายังเป็น `wait`; API key แก้นโยบายไม่ได้

<a id="fr-anl"></a>

### 4.10 FR-ANL — Analytics Dashboard (§6.10)

#### FR-ANL-001 · Metric: Total Posts

- **ที่มา:** "Total Posts" · **Priority:** MVP · **Phase:** 2 / 6
- **สถานะ:** ⏳ Planned (Phase 2 นับจากข้อมูลภายใน / Phase 6 dashboard)
- **รายละเอียด:** จำนวนโพสต์ที่เผยแพร่ในช่วงเวลา (นับจากข้อมูลของ Dream Social เอง ไม่ต้องพึ่ง API) เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Total Posts` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-002 · Metric: Reach

- **ที่มา:** "Reach" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** จำนวนผู้เข้าถึงที่ไม่ซ้ำตามที่ provider รายงาน (นิยามต่างกันต่อแพลตฟอร์ม ต้องแสดงคำอธิบาย) เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Reach` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-003 · Metric: Impressions

- **ที่มา:** "Impressions" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** จำนวนการแสดงผล/views ตามที่ provider รายงาน (metric บางตัวของ Meta ถูกเปลี่ยนชื่อ/ยกเลิก) เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Impressions` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-004 · Metric: Engagement

- **ที่มา:** "Engagement" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** ผลรวม interaction ตามนิยามที่ระบบประกาศ (likes + comments + shares + saves + clicks เท่าที่มี) เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Engagement` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-005 · Metric: Engagement Rate

- **ที่มา:** "Engagement Rate" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** engagement ÷ reach (หรือ impressions เมื่อไม่มี reach) แสดงสูตรที่ใช้ ถ้าตัวหารไม่มีแสดง N/A เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Engagement Rate` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-006 · Metric: Likes

- **ที่มา:** "Likes" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** จำนวน like/reaction เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Likes` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-007 · Metric: Comments

- **ที่มา:** "Comments" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** จำนวนคอมเมนต์/reply เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Comments` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-008 · Metric: Shares

- **ที่มา:** "Shares" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** จำนวนแชร์/repost เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Shares` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-009 · Metric: Saves

- **ที่มา:** "Saves" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** จำนวนบันทึก (เฉพาะแพลตฟอร์มที่มี) เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Saves` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-010 · Metric: Link Clicks

- **ที่มา:** "Link Clicks" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** จำนวนคลิกลิงก์ (จาก provider หรือจาก UTM ฝั่งเว็บไซต์ถ้าเชื่อม analytics เว็บในอนาคต — ต้องระบุแหล่ง) เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Link Clicks` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-011 · Metric: Video Views

- **ที่มา:** "Video Views" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** จำนวนการดูวิดีโอตามนิยามของ provider เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Video Views` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-012 · Metric: Watch Time

- **ที่มา:** "Watch Time" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** เวลารับชมรวม/เฉลี่ย (เฉพาะแพลตฟอร์มที่มี เช่น YouTube) เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Watch Time` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-013 · Metric: Followers

- **ที่มา:** "Followers" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** จำนวนผู้ติดตามของบัญชี ณ เวลาที่เก็บ snapshot เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Followers` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-014 · Metric: Follower Growth

- **ที่มา:** "Follower Growth" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** การเปลี่ยนแปลงผู้ติดตามระหว่าง snapshot ในช่วงเวลา เก็บจาก Official API ลง `analytics_snapshots` เป็นรอบ (ไม่เกิน rate limit) ถ้า API ไม่ให้ข้อมูลนี้ให้แสดง `N/A` พร้อมเหตุผล
- **Acceptance criteria:**
  1. **Given** บัญชีที่ provider ให้ metric `Follower Growth` **When** เปิด analytics ช่วง Last 7 Days **Then** ตัวเลขตรงกับค่าที่ API คืน (ตรวจด้วย fixture ของ provider mock) และแสดงเวลาที่อัปเดตล่าสุด
  2. **Given** provider ไม่รองรับ metric นี้ **When** เปิด analytics **Then** แสดง `N/A` ไม่ใช่ 0

#### FR-ANL-015 · Report: Best Performing Posts

- **ที่มา:** "Best Performing Posts" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** จัดอันดับโพสต์ตาม metric ที่เลือก (เช่น engagement rate) ภายในแบรนด์/แพลตฟอร์ม
- **Acceptance criteria:**
  1. **Given** มีข้อมูลในช่วงที่เลือก **When** เปิดรายงาน Best Performing Posts **Then** ข้อมูลกรองตามแบรนด์ที่ผู้ใช้มีสิทธิ์เท่านั้นและตรงกับข้อมูลต้นทาง
  2. **Given** ข้อมูลไม่เพียงพอหรือ API ไม่ให้ **When** เปิดรายงาน **Then** แสดงสถานะ `ข้อมูลไม่เพียงพอ`/`N/A` ไม่สร้างตัวเลขขึ้นเอง

#### FR-ANL-016 · Report: Best Posting Time

- **ที่มา:** "Best Posting Time" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** วิเคราะห์ช่วงวัน/เวลาที่ engagement สูง (ต้องมีข้อมูลขั้นต่ำ) ป้อนให้ FR-SCH best time
- **Acceptance criteria:**
  1. **Given** มีข้อมูลในช่วงที่เลือก **When** เปิดรายงาน Best Posting Time **Then** ข้อมูลกรองตามแบรนด์ที่ผู้ใช้มีสิทธิ์เท่านั้นและตรงกับข้อมูลต้นทาง
  2. **Given** ข้อมูลไม่เพียงพอหรือ API ไม่ให้ **When** เปิดรายงาน **Then** แสดงสถานะ `ข้อมูลไม่เพียงพอ`/`N/A` ไม่สร้างตัวเลขขึ้นเอง

#### FR-ANL-017 · Report: Platform Comparison

- **ที่มา:** "Platform Comparison" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** เปรียบเทียบ metric ที่นิยามตรงกันข้ามแพลตฟอร์ม พร้อมคำเตือนเรื่องนิยามต่างกัน
- **Acceptance criteria:**
  1. **Given** มีข้อมูลในช่วงที่เลือก **When** เปิดรายงาน Platform Comparison **Then** ข้อมูลกรองตามแบรนด์ที่ผู้ใช้มีสิทธิ์เท่านั้นและตรงกับข้อมูลต้นทาง
  2. **Given** ข้อมูลไม่เพียงพอหรือ API ไม่ให้ **When** เปิดรายงาน **Then** แสดงสถานะ `ข้อมูลไม่เพียงพอ`/`N/A` ไม่สร้างตัวเลขขึ้นเอง

#### FR-ANL-018 · Report: Brand Comparison

- **ที่มา:** "Brand Comparison" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** เปรียบเทียบแบรนด์ (เฉพาะผู้มีสิทธิ์ทุกแบรนด์ที่เปรียบเทียบ)
- **Acceptance criteria:**
  1. **Given** มีข้อมูลในช่วงที่เลือก **When** เปิดรายงาน Brand Comparison **Then** ข้อมูลกรองตามแบรนด์ที่ผู้ใช้มีสิทธิ์เท่านั้นและตรงกับข้อมูลต้นทาง
  2. **Given** ข้อมูลไม่เพียงพอหรือ API ไม่ให้ **When** เปิดรายงาน **Then** แสดงสถานะ `ข้อมูลไม่เพียงพอ`/`N/A` ไม่สร้างตัวเลขขึ้นเอง

#### FR-ANL-019 · Report: Campaign Performance

- **ที่มา:** "Campaign Performance" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** สรุปผลต่อแคมเปญ (จำนวนโพสต์ reach engagement คลิก)
- **Acceptance criteria:**
  1. **Given** มีข้อมูลในช่วงที่เลือก **When** เปิดรายงาน Campaign Performance **Then** ข้อมูลกรองตามแบรนด์ที่ผู้ใช้มีสิทธิ์เท่านั้นและตรงกับข้อมูลต้นทาง
  2. **Given** ข้อมูลไม่เพียงพอหรือ API ไม่ให้ **When** เปิดรายงาน **Then** แสดงสถานะ `ข้อมูลไม่เพียงพอ`/`N/A` ไม่สร้างตัวเลขขึ้นเอง

#### FR-ANL-020 · Report: Content Performance

- **ที่มา:** "Content Performance" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** ผลตามประเภท content (รูป/วิดีโอ/Reels/carousel) หมวด และแท็ก
- **Acceptance criteria:**
  1. **Given** มีข้อมูลในช่วงที่เลือก **When** เปิดรายงาน Content Performance **Then** ข้อมูลกรองตามแบรนด์ที่ผู้ใช้มีสิทธิ์เท่านั้นและตรงกับข้อมูลต้นทาง
  2. **Given** ข้อมูลไม่เพียงพอหรือ API ไม่ให้ **When** เปิดรายงาน **Then** แสดงสถานะ `ข้อมูลไม่เพียงพอ`/`N/A` ไม่สร้างตัวเลขขึ้นเอง

#### FR-ANL-021 · Report: API Usage

- **ที่มา:** "API Usage" · **Priority:** Should · **Phase:** 3 / 6
- **สถานะ:** ⏳ Planned (Phase 3 เก็บข้อมูล / Phase 6 dashboard)
- **รายละเอียด:** จำนวนการเรียก API ต่อ provider/บัญชี/วัน และโควตาคงเหลือ (เก็บใน `api_usage`)
- **Acceptance criteria:**
  1. **Given** มีข้อมูลในช่วงที่เลือก **When** เปิดรายงาน API Usage **Then** ข้อมูลกรองตามแบรนด์ที่ผู้ใช้มีสิทธิ์เท่านั้นและตรงกับข้อมูลต้นทาง
  2. **Given** ข้อมูลไม่เพียงพอหรือ API ไม่ให้ **When** เปิดรายงาน **Then** แสดงสถานะ `ข้อมูลไม่เพียงพอ`/`N/A` ไม่สร้างตัวเลขขึ้นเอง

#### FR-ANL-022 · Report: API Cost

- **ที่มา:** "API Cost" · **Priority:** Should · **Phase:** 3 / 6
- **สถานะ:** ⏳ Planned (Phase 3 เก็บข้อมูล / Phase 6 dashboard)
- **รายละเอียด:** ค่าใช้จ่าย API ที่คิดเงิน (X, LINE, AI) ต่อแบรนด์/เดือนเป็น THB พร้อมสกุลเงินต้นทาง เทียบกับงบ
- **Acceptance criteria:**
  1. **Given** มีข้อมูลในช่วงที่เลือก **When** เปิดรายงาน API Cost **Then** ข้อมูลกรองตามแบรนด์ที่ผู้ใช้มีสิทธิ์เท่านั้นและตรงกับข้อมูลต้นทาง
  2. **Given** ข้อมูลไม่เพียงพอหรือ API ไม่ให้ **When** เปิดรายงาน **Then** แสดงสถานะ `ข้อมูลไม่เพียงพอ`/`N/A` ไม่สร้างตัวเลขขึ้นเอง

#### FR-ANL-023 · Date range presets

- **ที่มา:** "Today", "Yesterday", "Last 7 Days", "Last 28 Days", "Last 30 Days", "Last 90 Days", "Custom Date Range" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** ช่วงเวลา Today, Yesterday, Last 7 Days, Last 28 Days, Last 30 Days, Last 90 Days และ Custom Date Range คำนวณขอบวันตาม timezone ของผู้ใช้ (ค่าเริ่มต้น Asia/Bangkok) แสดงช่วงวันจริงที่ใช้ และ custom range จำกัดตามข้อมูลที่ provider ย้อนหลังได้
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ timezone Asia/Bangkok เวลา 2026-12-21 08:00 **When** เลือก Today **Then** ช่วงคือ 2026-12-21 00:00-23:59 เวลาไทย (2026-12-20T17:00Z ถึง 2026-12-21T16:59:59Z)
  2. **Given** เลือก Last 7 Days **When** ดูหัวรายงาน **Then** แสดงวันที่เริ่ม-สิ้นสุดที่ใช้จริง (ไม่รวม/รวมวันนี้ตามนิยามที่ประกาศ)

#### FR-ANL-024 · Export CSV, Excel, PDF

- **ที่มา:** "CSV", "Excel", "PDF" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** export ข้อมูล analytics ตามตัวกรองปัจจุบันเป็น CSV (UTF-8 BOM สำหรับภาษาไทยใน Excel), Excel (.xlsx) และ PDF (ฟอนต์ไทย) ผ่าน background job พร้อมลิงก์ดาวน์โหลดอายุสั้น ค่า N/A คงเป็น N/A
- **Acceptance criteria:**
  1. **Given** รายงาน 7 วันที่มีชื่อโพสต์ภาษาไทย **When** export CSV แล้วเปิดใน Excel **Then** ภาษาไทยแสดงถูกต้อง และค่าที่ไม่มีเป็น `N/A`
  2. **Given** export PDF **When** เปิดไฟล์ **Then** ฟอนต์ไทยไม่เพี้ยนและมีช่วงวันที่/เวลาที่สร้างรายงาน

#### FR-ANL-025 · No simulated numbers in production; N/A for unavailable data

- **ที่มา:** "ห้ามสร้างตัวเลขจำลองใน Production", "ข้อมูลที่ API ไม่สามารถให้ได้ต้องแสดงเป็น N/A" · **Priority:** MVP · **Phase:** 2-6
- **สถานะ:** ⏳ Planned (Phase 2-6) เป็นข้อบังคับทุก phase
- **รายละเอียด:** production ห้ามมี code path ที่สร้างตัวเลขจำลอง/สุ่ม/ประมาณการแทนข้อมูลจริง ข้อมูลที่ไม่มีเก็บเป็น NULL และแสดง `N/A` (ไม่ใช่ 0) ข้อมูลจาก Mock Provider แสดงป้าย 🧪 และไม่ปนกับข้อมูลจริง
- **Acceptance criteria:**
  1. **Given** `APP_ENV=production` **When** provider ไม่คืน metric `saves` **Then** ฐานข้อมูลเก็บ NULL และ UI แสดง `N/A`
  2. **Given** ข้อมูลจาก Mock Provider ใน staging **When** เปิด dashboard **Then** ทุกตัวเลขมีป้าย 🧪 Mock

<a id="fr-ai"></a>

### 4.11 FR-AI — AI Content Management (§7)

#### FR-AI-001 · Pluggable AI provider interface

- **ที่มา:** "สร้าง AI Provider Interface ที่เปลี่ยน Model ได้" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5) · 🔑 API key ของ AI provider (ห้ามเปิดบริการเสียเงินโดยไม่ได้รับอนุญาต)
- **รายละเอียด:** interface กลางสำหรับ AI (generate text, structured output, image prompt/generation) รองรับ OpenAI API, Claude API, Gemini API, OpenAI-compatible API และ Local LLM (ตาม §4) เลือก provider/model ต่อแบรนด์และต่องาน โดยไม่แก้โค้ด เก็บ API key แบบเข้ารหัสใน `ai_providers`
- **Acceptance criteria:**
  1. **Given** แบรนด์ตั้ง model เป็น provider A **When** Owner เปลี่ยนเป็น Local LLM ผ่านหน้า Settings **Then** งานถัดไปใช้ Local LLM ทันทีโดยไม่ต้อง deploy
  2. **Given** ไม่มี AI provider ที่ตั้งค่าไว้ **When** ผู้ใช้กดปุ่ม AI **Then** ปุ่มถูกปิดพร้อมข้อความ `ยังไม่ได้ตั้งค่า AI provider`

#### FR-AI-002 · AI: Generate Caption

- **ที่มา:** "Generate Caption" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** สร้างแคปชันจากข้อมูลต้นทาง (บทความ/หัวข้อ/ข้อมูล TCAS) แยกต่อแพลตฟอร์มตามขีดจำกัดและ brand voice ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Generate Caption **Then** แคปชันของแต่ละแพลตฟอร์มไม่เกินขีดจำกัดตัวอักษร และไม่มีคำต้องห้าม
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Generate Caption **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-003 · AI: Rewrite Caption

- **ที่มา:** "Rewrite Caption" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** เขียนแคปชันใหม่ด้วยโทนที่เลือกโดยคงข้อเท็จจริงเดิม ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Rewrite Caption **Then** ตัวเลข วันที่ และลิงก์ในแคปชันเดิมยังอยู่ครบและไม่เปลี่ยนค่า
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Rewrite Caption **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-004 · AI: Shorten Caption

- **ที่มา:** "Shorten Caption" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** ย่อแคปชันให้อยู่ในจำนวนตัวอักษรเป้าหมาย ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Shorten Caption **Then** ผลลัพธ์ไม่เกินจำนวนตัวอักษรเป้าหมายตาม character counter ของแพลตฟอร์ม
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Shorten Caption **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-005 · AI: Expand Caption

- **ที่มา:** "Expand Caption" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** ขยายแคปชันโดยใช้เฉพาะข้อมูลในแหล่งต้นทาง ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Expand Caption **Then** ข้อความที่เพิ่มอ้างอิงได้จากแหล่งต้นทาง (ไม่มีข้อเท็จจริงใหม่ที่ไม่มีแหล่ง)
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Expand Caption **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-006 · AI: Generate Hashtags

- **ที่มา:** "Generate Hashtags" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** สร้าง hashtag ตาม hashtag rules ของแบรนด์ (จำนวน รูปแบบ hashtag บังคับ/ห้าม) ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Generate Hashtags **Then** hashtag เป็นไปตาม hashtag rules และจำนวนไม่เกินที่แพลตฟอร์มแนะนำ
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Generate Hashtags **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-007 · AI: Generate CTA

- **ที่มา:** "Generate CTA" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** สร้าง call-to-action ตาม CTA rules ของแบรนด์ ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Generate CTA **Then** CTA ตรงกับรูปแบบที่ CTA rules อนุญาต
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Generate CTA **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-008 · AI: Generate First Comment

- **ที่มา:** "Generate First Comment" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** สร้าง first comment (เช่น ลิงก์บทความ + hashtag) สำหรับแพลตฟอร์มที่รองรับ ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Generate First Comment **Then** สร้างเฉพาะสำหรับปลายทางที่ capability first comment = supported
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Generate First Comment **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-009 · AI: Generate Image Prompt

- **ที่มา:** "Generate Image Prompt" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** สร้าง prompt สำหรับสร้างภาพตาม logo rules/guidelines ของแบรนด์ ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Generate Image Prompt **Then** prompt มีข้อกำหนดของแบรนด์ (สี โลโก้) และไม่มีข้อความข้อเท็จจริงที่ไม่ได้ verify
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Generate Image Prompt **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-010 · AI: Generate Poster

- **ที่มา:** "Generate Poster" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** สร้างโปสเตอร์จากแม่แบบ (template + ข้อมูลที่ verify แล้ว) และ/หรือ image model บันทึกลง `posters/YYYY-MM/` ต้องผ่าน approval เสมอ ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Generate Poster **Then** ข้อความบนโปสเตอร์ (วันที่ ชื่อมหาวิทยาลัย) ตรงกับข้อมูลต้นทางทุกตัว และโปสเตอร์ถูกส่งเข้า approval
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Generate Poster **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-011 · AI: Generate Reel Script

- **ที่มา:** "Generate Reel Script" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** สร้างสคริปต์ Reels (hook, ฉาก, ข้อความบนจอ, CTA) ตามความยาวเป้าหมาย ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Generate Reel Script **Then** สคริปต์มีความยาวโดยประมาณไม่เกินเป้าหมายและอ้างอิงเฉพาะข้อมูลต้นทาง
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Generate Reel Script **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-012 · AI: Generate Content Calendar

- **ที่มา:** "Generate Content Calendar" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** เสนอแผน content รายสัปดาห์/เดือนเป็น draft (ไม่ตั้งเวลาเอง) โดยเคารพ posting slots และกฎ ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Generate Content Calendar **Then** ผลเป็นรายการ draft ที่ยังไม่ถูกตั้งเวลา และไม่ชนกฎระยะห่าง/blackout
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Generate Content Calendar **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-013 · AI: Repurpose Article

- **ที่มา:** "Repurpose Article" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** แปลงบทความเป็นชุดโพสต์หลายรูปแบบ (FB ยาว, IG carousel, Threads สั้น, Reel script) ใช้ใน CMS flow ขั้นที่ 6 ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Repurpose Article **Then** ได้ draft ต่อแพลตฟอร์มที่เลือก และแต่ละ draft มีลิงก์บทความต้นทาง
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Repurpose Article **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-014 · AI: Analyze Content Performance

- **ที่มา:** "Analyze Content Performance" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** สรุป insight จากข้อมูล analytics จริง (ไม่สร้างตัวเลข) พร้อมอ้างอิงตัวเลขที่ใช้ ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Analyze Content Performance **Then** ทุกตัวเลขในสรุปตรงกับข้อมูล analytics ที่อ้างอิง
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Analyze Content Performance **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-015 · AI: Suggest Posting Time

- **ที่มา:** "Suggest Posting Time" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** เสนอเวลาโพสต์จาก best-time data และกฎ ถ้าข้อมูลไม่พอบอกตรง ๆ ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Suggest Posting Time **Then** เวลาที่เสนอผ่านกฎทั้งหมด และถ้าข้อมูลไม่พอแสดงข้อความแทนการเดา
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Suggest Posting Time **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-016 · AI: Detect Duplicate Content

- **ที่มา:** "Detect Duplicate Content" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** ใช้ embedding/similarity ช่วยตรวจ content ที่คล้ายกับโพสต์เดิม (เสริม FR-SCH-019) ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Detect Duplicate Content **Then** โพสต์ที่คล้ายเกินเกณฑ์ถูกแจ้งพร้อมลิงก์โพสต์เดิม
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Detect Duplicate Content **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-017 · AI: Detect Expired Content

- **ที่มา:** "Detect Expired Content" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** ช่วยดึงวันหมดเขต/วันสิ้นสุดจากบทความเพื่อเสนอ `posts.expires_at` (ต้องให้คนยืนยัน ห้ามตั้งเองอัตโนมัติ) ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Detect Expired Content **Then** วันที่ที่ AI เสนอถูกแสดงเป็นข้อเสนอพร้อมข้อความต้นทาง และไม่มีผลจนกว่าคนยืนยัน
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Detect Expired Content **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-018 · AI: Brand Voice Customization

- **ที่มา:** "Brand Voice Customization" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** ใช้ system prompt, tone, audience, guidelines ของแบรนด์ทุกครั้งที่สร้าง content และมีชุดตัวอย่าง (few-shot) จากโพสต์ที่อนุมัติแล้ว ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง Brand Voice Customization **Then** prompt ที่ส่งไป AI มี brand settings ของแบรนด์ที่ถูกต้องเท่านั้น (ไม่ปนแบรนด์อื่น)
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง Brand Voice Customization **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-019 · AI: AI Cost Tracking

- **ที่มา:** "AI Cost Tracking" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** บันทึก token/ต้นทุนต่อคำขอใน `ai_usage` (provider, model, แบรนด์, ผู้ใช้, งาน, THB) และหยุดเมื่อถึงงบรายเดือน ผลลัพธ์เป็น draft/ข้อเสนอเสมอ ติดป้าย `AI-generated` และไม่ข้าม approval
- **Acceptance criteria:**
  1. **Given** แบรนด์มี brand settings และ AI provider พร้อม **When** ผู้ใช้สั่ง AI Cost Tracking **Then** ทุกคำขอ AI มีแถวใน `ai_usage` และเมื่อถึงงบคำขอใหม่ถูกปฏิเสธด้วย `ai_budget_exceeded`
  2. **Given** ผู้ใช้ไม่มี `ai.use` หรือแบรนด์ใช้งบ AI ครบแล้ว **When** สั่ง AI Cost Tracking **Then** ถูกปฏิเสธพร้อมเหตุผล (403 หรือ `ai_budget_exceeded`)

#### FR-AI-020 · Brand AI setting: System Prompt

- **ที่มา:** "System Prompt" · **Priority:** Should · **Phase:** 1 / 5
- **สถานะ:** ✅ Implemented (Phase 1) การจัดเก็บ/validate ใน `brands.ai_settings` · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 5) การใช้งานกับ AI
- **รายละเอียด:** แต่ละแบรนด์กำหนด System Prompt ได้เอง (ข้อความ ≤ 8,000 ตัวอักษร)
- **Acceptance criteria:**
  1. **Given** Owner/Manager ที่มี `brands.manage` **When** ตั้งค่า `ai_settings.system_prompt` ของแบรนด์ **Then** ค่าถูกบันทึกและอ่านกลับได้ (validate ตามข้อจำกัด)
  2. **Given** Phase 5 **When** AI สร้าง content ให้แบรนด์นี้ **Then** ค่าดังกล่าวถูกใช้ใน prompt ของแบรนด์นี้เท่านั้น

#### FR-AI-021 · Brand AI setting: Tone of Voice

- **ที่มา:** "Tone of Voice" · **Priority:** Should · **Phase:** 1 / 5
- **สถานะ:** ✅ Implemented (Phase 1) การจัดเก็บ/validate ใน `brands.ai_settings` · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 5) การใช้งานกับ AI
- **รายละเอียด:** แต่ละแบรนด์กำหนด Tone of Voice ได้เอง (ข้อความ ≤ 8,000 ตัวอักษร)
- **Acceptance criteria:**
  1. **Given** Owner/Manager ที่มี `brands.manage` **When** ตั้งค่า `ai_settings.tone_of_voice` ของแบรนด์ **Then** ค่าถูกบันทึกและอ่านกลับได้ (validate ตามข้อจำกัด)
  2. **Given** Phase 5 **When** AI สร้าง content ให้แบรนด์นี้ **Then** ค่าดังกล่าวถูกใช้ใน prompt ของแบรนด์นี้เท่านั้น

#### FR-AI-022 · Brand AI setting: Target Audience

- **ที่มา:** "Target Audience" · **Priority:** Should · **Phase:** 1 / 5
- **สถานะ:** ✅ Implemented (Phase 1) การจัดเก็บ/validate ใน `brands.ai_settings` · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 5) การใช้งานกับ AI
- **รายละเอียด:** แต่ละแบรนด์กำหนด Target Audience ได้เอง (ข้อความ ≤ 8,000 ตัวอักษร)
- **Acceptance criteria:**
  1. **Given** Owner/Manager ที่มี `brands.manage` **When** ตั้งค่า `ai_settings.target_audience` ของแบรนด์ **Then** ค่าถูกบันทึกและอ่านกลับได้ (validate ตามข้อจำกัด)
  2. **Given** Phase 5 **When** AI สร้าง content ให้แบรนด์นี้ **Then** ค่าดังกล่าวถูกใช้ใน prompt ของแบรนด์นี้เท่านั้น

#### FR-AI-023 · Brand AI setting: Forbidden Words

- **ที่มา:** "Forbidden Words" · **Priority:** Should · **Phase:** 1 / 5
- **สถานะ:** ✅ Implemented (Phase 1) การจัดเก็บ/validate ใน `brands.ai_settings` · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 5) การใช้งานกับ AI
- **รายละเอียด:** แต่ละแบรนด์กำหนด Forbidden Words ได้เอง นอกจากส่งให้ AI แล้ว ระบบต้องตรวจผลลัพธ์และแคปชันที่คนเขียนด้วย (deterministic check) ก่อนส่งอนุมัติ
- **Acceptance criteria:**
  1. **Given** Owner/Manager ที่มี `brands.manage` **When** ตั้งค่า `ai_settings.forbidden_words` ของแบรนด์ **Then** ค่าถูกบันทึกและอ่านกลับได้ (validate ตามข้อจำกัด)
  2. **Given** แบรนด์มีคำต้องห้าม `รับประกัน 100%` (Phase 5) **When** แคปชันมีคำนี้ **Then** ส่งอนุมัติได้แต่มีคำเตือนสีแดง และ risk-based approval จัดเป็น high

#### FR-AI-024 · Brand AI setting: Hashtag Rules

- **ที่มา:** "Hashtag Rules" · **Priority:** Should · **Phase:** 1 / 5
- **สถานะ:** ✅ Implemented (Phase 1) การจัดเก็บ/validate ใน `brands.ai_settings` · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 5) การใช้งานกับ AI
- **รายละเอียด:** แต่ละแบรนด์กำหนด Hashtag Rules ได้เอง (ข้อความ ≤ 8,000 ตัวอักษร)
- **Acceptance criteria:**
  1. **Given** Owner/Manager ที่มี `brands.manage` **When** ตั้งค่า `ai_settings.hashtag_rules` ของแบรนด์ **Then** ค่าถูกบันทึกและอ่านกลับได้ (validate ตามข้อจำกัด)
  2. **Given** Phase 5 **When** AI สร้าง content ให้แบรนด์นี้ **Then** ค่าดังกล่าวถูกใช้ใน prompt ของแบรนด์นี้เท่านั้น

#### FR-AI-025 · Brand AI setting: CTA Rules

- **ที่มา:** "CTA Rules" · **Priority:** Should · **Phase:** 1 / 5
- **สถานะ:** ✅ Implemented (Phase 1) การจัดเก็บ/validate ใน `brands.ai_settings` · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 5) การใช้งานกับ AI
- **รายละเอียด:** แต่ละแบรนด์กำหนด CTA Rules ได้เอง (ข้อความ ≤ 8,000 ตัวอักษร)
- **Acceptance criteria:**
  1. **Given** Owner/Manager ที่มี `brands.manage` **When** ตั้งค่า `ai_settings.cta_rules` ของแบรนด์ **Then** ค่าถูกบันทึกและอ่านกลับได้ (validate ตามข้อจำกัด)
  2. **Given** Phase 5 **When** AI สร้าง content ให้แบรนด์นี้ **Then** ค่าดังกล่าวถูกใช้ใน prompt ของแบรนด์นี้เท่านั้น

#### FR-AI-026 · Brand AI setting: Logo Rules

- **ที่มา:** "Logo Rules" · **Priority:** Should · **Phase:** 1 / 5
- **สถานะ:** ✅ Implemented (Phase 1) การจัดเก็บ/validate ใน `brands.ai_settings` · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 5) การใช้งานกับ AI
- **รายละเอียด:** แต่ละแบรนด์กำหนด Logo Rules ได้เอง (ข้อความ ≤ 8,000 ตัวอักษร)
- **Acceptance criteria:**
  1. **Given** Owner/Manager ที่มี `brands.manage` **When** ตั้งค่า `ai_settings.logo_rules` ของแบรนด์ **Then** ค่าถูกบันทึกและอ่านกลับได้ (validate ตามข้อจำกัด)
  2. **Given** Phase 5 **When** AI สร้าง content ให้แบรนด์นี้ **Then** ค่าดังกล่าวถูกใช้ใน prompt ของแบรนด์นี้เท่านั้น

#### FR-AI-027 · Brand AI setting: Content Guidelines

- **ที่มา:** "Content Guidelines" · **Priority:** Should · **Phase:** 1 / 5
- **สถานะ:** ✅ Implemented (Phase 1) การจัดเก็บ/validate ใน `brands.ai_settings` · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 5) การใช้งานกับ AI
- **รายละเอียด:** แต่ละแบรนด์กำหนด Content Guidelines ได้เอง (ข้อความ ≤ 8,000 ตัวอักษร)
- **Acceptance criteria:**
  1. **Given** Owner/Manager ที่มี `brands.manage` **When** ตั้งค่า `ai_settings.content_guidelines` ของแบรนด์ **Then** ค่าถูกบันทึกและอ่านกลับได้ (validate ตามข้อจำกัด)
  2. **Given** Phase 5 **When** AI สร้าง content ให้แบรนด์นี้ **Then** ค่าดังกล่าวถูกใช้ใน prompt ของแบรนด์นี้เท่านั้น

#### FR-AI-028 · Brand AI setting: AI Model

- **ที่มา:** "AI Model" · **Priority:** Should · **Phase:** 1 / 5
- **สถานะ:** ✅ Implemented (Phase 1) การจัดเก็บ/validate ใน `brands.ai_settings` · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 5) การใช้งานกับ AI
- **รายละเอียด:** แต่ละแบรนด์กำหนด AI Model ได้เอง (ชื่อ provider/model ≤ 100 ตัวอักษร)
- **Acceptance criteria:**
  1. **Given** Owner/Manager ที่มี `brands.manage` **When** ตั้งค่า `ai_settings.model` ของแบรนด์ **Then** ค่าถูกบันทึกและอ่านกลับได้ (validate ตามข้อจำกัด)
  2. **Given** Phase 5 **When** AI สร้าง content ให้แบรนด์นี้ **Then** ค่าดังกล่าวถูกใช้ใน prompt ของแบรนด์นี้เท่านั้น

#### FR-AI-029 · Brand AI setting: Monthly AI Budget

- **ที่มา:** "Monthly AI Budget" · **Priority:** Should · **Phase:** 1 / 5
- **สถานะ:** ✅ Implemented (Phase 1) การจัดเก็บ/validate ใน `brands.ai_settings` · `TestBrandCRUDAndValidation` · ⏳ Planned (Phase 5) การใช้งานกับ AI
- **รายละเอียด:** แต่ละแบรนด์กำหนด Monthly AI Budget ได้เอง (USD/เดือน, 0-1,000,000) ใช้บังคับใน AI Cost Tracking และ automation condition `Budget Remaining`
- **Acceptance criteria:**
  1. **Given** Owner/Manager ที่มี `brands.manage` **When** ตั้งค่า `ai_settings.monthly_budget_usd` ของแบรนด์ **Then** ค่าถูกบันทึกและอ่านกลับได้ (validate ตามข้อจำกัด)
  2. **Given** งบ 15 USD และใช้ไป 15 USD แล้ว (Phase 5) **When** เรียก AI **Then** ถูกปฏิเสธ `ai_budget_exceeded` และ owner ได้รับแจ้ง

#### FR-AI-030 · No fabricated facts (grounding & verification)

- **ที่มา:** "ห้าม AI สร้างข้อเท็จจริงที่ไม่มีหลักฐานรองรับ โดยเฉพาะวันที่ จำนวนรับ คุณสมบัติ ค่าใช้จ่าย และรายละเอียดการสมัครมหาวิทยาลัย" · **Priority:** MVP · **Phase:** 4-5
- **สถานะ:** ⏳ Planned (Phase 4-5 ตามวันที่เปิดใช้ AI)
- **รายละเอียด:** AI ต้องใช้เฉพาะข้อมูลจากแหล่งที่ระบุ (บทความ, ข้อมูล TCAS ที่ verified) prompt สั่งห้ามเติมข้อเท็จจริง; หลังสร้างระบบดึงวันที่/ตัวเลข/จำนวนเงิน/ชื่อสถาบันจากผลลัพธ์แล้วเทียบกับแหล่ง ถ้าไม่พบในแหล่งให้ไฮไลต์และบล็อกการส่งอนุมัติจนกว่าคนแก้/ยืนยัน content ที่มีข้อมูลประเภทนี้ต้องมีคนอนุมัติเสมอ — บังคับใช้ตั้งแต่วันแรกที่เปิดใช้ AI ใด ๆ (ถ้าเจ้าของเลือกเปิด AI caption ใน MVP ตาม PRD Q6 ข้อนี้ต้องเสร็จก่อน)
- **Acceptance criteria:**
  1. **Given** บทความระบุวันปิดรับ 20 ม.ค. แต่ AI เขียน 25 ม.ค. **When** ระบบตรวจผลลัพธ์ **Then** ไฮไลต์วันที่ที่ไม่ตรงแหล่ง และส่งอนุมัติไม่ได้จนกว่าจะแก้
  2. **Given** บทความไม่มีค่าสมัคร **When** AI ใส่ค่าสมัคร 300 บาท **Then** ถูกตรวจพบว่าไม่มีในแหล่งและถูกบล็อก

<a id="fr-cms"></a>

### 4.12 FR-CMS — CMS Integration (§8)

**CMS flow 15 ขั้น (§8)**

```mermaid
flowchart LR
  s1["1 รับ Webhook"] --> s2["2 ตรวจ Brand"] --> s3["3 ดึงบทความ"] --> s4["4 ตรวจซ้ำ"] --> s5["5 ตรวจวันหมดอายุ"]
  s5 --> s6["6 Caption ต่อ platform"] --> s7["7 สร้าง/เลือก Media"] --> s8["8 สร้าง Draft"] --> s9["9 Approval"] --> s10["10 เลือกเวลา"]
  s10 --> s11["11 Scheduled Post"] --> s12["12 เผยแพร่"] --> s13["13 บันทึก Post ID/URL"] --> s14["14 อัปเดตสถานะกลับ CMS"] --> s15["15 เก็บ Analytics"]
```

ขั้นที่ 1-15 คือ FR-CMS-008 ถึง FR-CMS-022 ตามลำดับ

#### FR-CMS-001 · CMS source: Ghost Admin API

- **ที่มา:** "Ghost Admin API" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4) · 🔑 credentials
- **รายละเอียด:** เชื่อม Ghost ด้วย Admin API key (เก็บเข้ารหัส) ดึงบทความ (title, excerpt, feature image, tags, URL, published/updated) และเขียนสถานะกลับ (ผ่าน field/tag ที่ตกลง) ตาม CMS step 3 และ 14
- **Acceptance criteria:**
  1. **Given** Ghost Admin API key ถูกต้อง **When** ทดสอบการเชื่อมต่อ **Then** แสดงชื่อเว็บไซต์และสถานะ `connected`
  2. **Given** key ผิด **When** ทดสอบการเชื่อมต่อ **Then** แสดง error ที่เข้าใจได้และไม่บันทึก key ลง log

#### FR-CMS-002 · CMS source: WordPress REST API

- **ที่มา:** "WordPress REST API" · **Priority:** Should · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** เชื่อม WordPress ด้วย Application Password ดึง post/featured media/categories/tags
- **Acceptance criteria:**
  1. **Given** integration WordPress REST API ที่ตั้งค่าถูกต้อง **When** มีบทความ/แถวใหม่ **Then** ระบบสร้างรายการบทความเข้า CMS flow (FR-CMS-008) โดยไม่ซ้ำกับที่นำเข้าแล้ว

#### FR-CMS-003 · CMS source: Custom CMS API

- **ที่มา:** "Custom CMS API" · **Priority:** Later · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** เชื่อม CMS อื่นด้วย mapping แบบตั้งค่าได้ (URL, auth header, JSON path ของฟิลด์) ผ่าน URL fetcher ที่ป้องกัน SSRF
- **Acceptance criteria:**
  1. **Given** integration Custom CMS API ที่ตั้งค่าถูกต้อง **When** มีบทความ/แถวใหม่ **Then** ระบบสร้างรายการบทความเข้า CMS flow (FR-CMS-008) โดยไม่ซ้ำกับที่นำเข้าแล้ว

#### FR-CMS-004 · CMS source: RSS Feed

- **ที่มา:** "RSS Feed" · **Priority:** Should · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** poll RSS/Atom feed ตามรอบ (เคารพ ETag/Last-Modified) สร้างรายการบทความใหม่โดยไม่ซ้ำ
- **Acceptance criteria:**
  1. **Given** integration RSS Feed ที่ตั้งค่าถูกต้อง **When** มีบทความ/แถวใหม่ **Then** ระบบสร้างรายการบทความเข้า CMS flow (FR-CMS-008) โดยไม่ซ้ำกับที่นำเข้าแล้ว

#### FR-CMS-005 · CMS source: Webhook

- **ที่มา:** "Webhook" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** รับ webhook ขาเข้า (Ghost/WordPress/custom) ที่ endpoint ต่อ integration ตรวจ signature/secret, timestamp (กัน replay) และตอบเร็ว (ประมวลผล async ผ่าน outbox)
- **Acceptance criteria:**
  1. **Given** webhook ที่ signature ไม่ถูกต้องหรือ timestamp เก่าเกิน 5 นาที **When** ส่งเข้ามา **Then** ได้ 401 ไม่สร้างงาน และบันทึก audit
  2. **Given** webhook ถูกต้อง **When** ส่งเข้ามา **Then** ตอบ 2xx ภายใน 2 วินาที และสร้าง outbox event สำหรับประมวลผล

#### FR-CMS-006 · CMS source: Google Sheets

- **ที่มา:** "Google Sheets" · **Priority:** Should · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4) · 🔑 credentials
- **รายละเอียด:** อ่านแถวจาก Google Sheets (เช่น ข้อมูล TCAS หรือแผนโพสต์) และเขียนสถานะกลับ ผ่าน Google OAuth/service account ที่เจ้าของอนุญาต
- **Acceptance criteria:**
  1. **Given** integration Google Sheets ที่ตั้งค่าถูกต้อง **When** มีบทความ/แถวใหม่ **Then** ระบบสร้างรายการบทความเข้า CMS flow (FR-CMS-008) โดยไม่ซ้ำกับที่นำเข้าแล้ว

#### FR-CMS-007 · CMS source: Manual URL Import

- **ที่มา:** "Manual URL Import" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** วาง URL บทความเพื่อนำเข้า ดึงเนื้อหาด้วย fetcher ที่ป้องกัน SSRF (ห้าม private IP/metadata endpoint, จำกัดขนาด/เวลา/redirect) แล้วเข้าสู่ flow เดียวกับ webhook
- **Acceptance criteria:**
  1. **Given** URL `http://127.0.0.1:6379/` **When** นำเข้า **Then** ถูกปฏิเสธ `ssrf_blocked`
  2. **Given** URL บทความสาธารณะ **When** นำเข้า **Then** ได้ข้อมูลบทความและเข้าสู่ขั้นตรวจแบรนด์/ซ้ำ/หมดอายุ

#### FR-CMS-008 · CMS flow step 1: รับ Webhook

- **ที่มา:** "ขั้นที่ 1: รับ Webhook" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ขั้นที่ 1 ของ flow บทความใหม่: รับเหตุการณ์บทความใหม่ (webhook หรือ poll/import) บันทึก raw event พร้อม delivery id และ dedupe key ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** Ghost ส่ง webhook `post.published` ซ้ำ 2 ครั้ง (delivery id เดียวกันหรือ post id + updated_at เดียวกัน) **When** ระบบรับ **Then** สร้างงานประมวลผลเพียงครั้งเดียว

#### FR-CMS-009 · CMS flow step 2: ตรวจสอบ Brand

- **ที่มา:** "ขั้นที่ 2: ตรวจสอบ Brand" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ขั้นที่ 2 ของ flow บทความใหม่: map integration/เว็บไซต์ → แบรนด์ (จาก `websites.brand_id`) ถ้า map ไม่ได้หรือแบรนด์ archived ให้หยุดและแจ้งเตือน ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** webhook มาจากเว็บไซต์ที่ผูกกับ แบรนด์ A **When** ประมวลผล **Then** draft ทั้งหมดอยู่ในแบรนด์ A เท่านั้น

#### FR-CMS-010 · CMS flow step 3: ดึงรายละเอียดบทความ

- **ที่มา:** "ขั้นที่ 3: ดึงรายละเอียดบทความ" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ขั้นที่ 3 ของ flow บทความใหม่: ดึงเนื้อหาเต็มจาก CMS API (ไม่เชื่อ payload ของ webhook อย่างเดียว) รวม feature image, tags, custom fields (เช่น ข้อมูล TCAS) ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** webhook มีข้อมูลไม่ครบ **When** ประมวลผล **Then** ระบบเรียก Ghost Admin API เพื่อดึงข้อมูลเต็ม

#### FR-CMS-011 · CMS flow step 4: ตรวจสอบบทความซ้ำ

- **ที่มา:** "ขั้นที่ 4: ตรวจสอบบทความซ้ำ" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ขั้นที่ 4 ของ flow บทความใหม่: ตรวจว่าบทความ (source id/URL/canonical) เคยถูกประมวลผลแล้วหรือไม่ ถ้าซ้ำให้ข้าม (หรือเข้าเส้นทาง update) ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** บทความเดิมถูกนำเข้าแล้ว **When** ได้รับ webhook published อีกครั้ง **Then** ไม่สร้าง draft ซ้ำ และบันทึก run เป็น `skipped_duplicate`

#### FR-CMS-012 · CMS flow step 5: ตรวจสอบวันหมดอายุ

- **ที่มา:** "ขั้นที่ 5: ตรวจสอบวันหมดอายุ" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ขั้นที่ 5 ของ flow บทความใหม่: หา `posts.expires_at` (จาก custom field/ข้อมูล TCAS หรือ AI เสนอแล้วให้คนยืนยัน) ถ้าหมดอายุแล้วไม่สร้างโพสต์ ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** บทความข่าวรับสมัครที่ปิดรับไปแล้ว **When** ประมวลผล **Then** ไม่สร้าง draft และบันทึกเหตุผล `expired`

#### FR-CMS-013 · CMS flow step 6: สร้าง Caption แยกแต่ละ Platform

- **ที่มา:** "ขั้นที่ 6: สร้าง Caption แยกแต่ละ Platform" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4) (AI caption/poster ใน Phase 5)
- **รายละเอียด:** ขั้นที่ 6 ของ flow บทความใหม่: สร้างแคปชันต่อแพลตฟอร์มที่แบรนด์เปิด automation ไว้ ด้วย content template (MVP) หรือ AI (Phase 5) ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** แบรนด์เปิด FB, IG, Threads **When** ประมวลผล **Then** ได้แคปชัน 3 ชุดที่ไม่เกินขีดจำกัดของแต่ละแพลตฟอร์ม

#### FR-CMS-014 · CMS flow step 7: สร้างหรือเลือก Media

- **ที่มา:** "ขั้นที่ 7: สร้างหรือเลือก Media" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4) (AI caption/poster ใน Phase 5)
- **รายละเอียด:** ขั้นที่ 7 ของ flow บทความใหม่: เลือก feature image (ดาวน์โหลดผ่าน fetcher ปลอดภัย, resize ตาม preset) หรือสื่อที่แท็กไว้ หรือสร้างโปสเตอร์ (Phase 5) ถ้าไม่มีสื่อที่ใช้ได้กับ IG ให้ draft ของ IG อยู่สถานะต้องแก้ ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** บทความมี feature image 1600×900 **When** ประมวลผล **Then** ได้รูป 1080×1350 สำหรับ IG ใน `images/YYYY-MM/` และใช้รูป 1600×900 สำหรับ FB

#### FR-CMS-015 · CMS flow step 8: สร้าง Draft

- **ที่มา:** "ขั้นที่ 8: สร้าง Draft" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ขั้นที่ 8 ของ flow บทความใหม่: สร้าง post + version + targets สถานะ `DRAFT` ผูก source (บทความ) เพื่อให้ยกเลิก/ตรวจใหม่ทั้งชุดได้ ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** ขั้นก่อนหน้าสำเร็จ **When** สร้าง draft **Then** มีโพสต์ที่ลิงก์กับบทความต้นทาง และเห็นในหน้า Drafts

#### FR-CMS-016 · CMS flow step 9: ส่งเข้าสู่ Approval Workflow

- **ที่มา:** "ขั้นที่ 9: ส่งเข้าสู่ Approval Workflow" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ขั้นที่ 9 ของ flow บทความใหม่: ส่ง draft เข้า approval ตาม policy ของแบรนด์ (draft จาก automation ถือเป็นงานของ system/AI ไม่อนุมัติตัวเอง) ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** policy manual **When** draft ถูกสร้าง **Then** สถานะ `PENDING_REVIEW` และ reviewer ได้รับแจ้ง

#### FR-CMS-017 · CMS flow step 10: เลือกเวลาที่เหมาะสม

- **ที่มา:** "ขั้นที่ 10: เลือกเวลาที่เหมาะสม" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ขั้นที่ 10 ของ flow บทความใหม่: เสนอเวลาจาก posting slots/กฎ (และ best time ในอนาคต) ตั้งแต่ตอนสร้าง draft เพื่อให้ reviewer เห็นเวลาที่จะใช้ ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** slot ถัดไปของ IG ว่าง 12:00 **When** สร้าง draft **Then** draft มีเวลาที่เสนอ 12:00 ที่ผ่านกฎ

#### FR-CMS-018 · CMS flow step 11: สร้าง Scheduled Post

- **ที่มา:** "ขั้นที่ 11: สร้าง Scheduled Post" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ขั้นที่ 11 ของ flow บทความใหม่: เมื่ออนุมัติแล้ว ตั้งเวลาตามเวลาที่เสนอ (หรือเวลาที่ reviewer ปรับ) โดยตรวจกฎอีกครั้ง ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** reviewer อนุมัติ **When** ระบบตั้งเวลา **Then** target เป็น `SCHEDULED` ตามเวลาที่เสนอหรือเวลาว่างถัดไปถ้าเวลานั้นไม่ผ่านกฎแล้ว

#### FR-CMS-019 · CMS flow step 12: เผยแพร่เมื่อถึงเวลา

- **ที่มา:** "ขั้นที่ 12: เผยแพร่เมื่อถึงเวลา" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ขั้นที่ 12 ของ flow บทความใหม่: Publishing engine เผยแพร่เมื่อถึงเวลา (ตรวจแบรนด์/วันหมดอายุ/อนุมัติก่อนส่ง) ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** ถึงเวลาที่ตั้ง **When** worker ประมวลผล **Then** เผยแพร่ภายใน 60 วินาทีของเวลาที่ตั้ง (p95)

#### FR-CMS-020 · CMS flow step 13: บันทึก Post ID และ URL

- **ที่มา:** "ขั้นที่ 13: บันทึก Post ID และ URL" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ขั้นที่ 13 ของ flow บทความใหม่: บันทึก provider post id และ permalink ต่อ target ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** เผยแพร่สำเร็จ **When** บันทึกผล **Then** target มี `external_post_id` และ `external_url` ที่เปิดได้

#### FR-CMS-021 · CMS flow step 14: อัปเดตสถานะกลับไปยัง CMS

- **ที่มา:** "ขั้นที่ 14: อัปเดตสถานะกลับไปยัง CMS" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ขั้นที่ 14 ของ flow บทความใหม่: เขียนสถานะกลับไป CMS (เช่น เพิ่ม internal tag `#social-published` หรือ field ที่ตกลงใน Ghost) เท่าที่ API อนุญาต หรือแสดงใน Dream Social ถ้า CMS ไม่รองรับ ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** โพสต์ทุกแพลตฟอร์มของบทความเผยแพร่แล้ว **When** ระบบอัปเดต CMS **Then** บทความใน Ghost มี internal tag/field สถานะตามที่ตั้งค่า และความล้มเหลวของขั้นนี้ไม่กระทบสถานะโพสต์

#### FR-CMS-022 · CMS flow step 15: เก็บ Analytics

- **ที่มา:** "ขั้นที่ 15: เก็บ Analytics" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** ขั้นที่ 15 ของ flow บทความใหม่: หลังเผยแพร่ ตั้ง job เก็บ analytics ของโพสต์ตามรอบ (เช่น 1 ชม., 24 ชม., 7 วัน) ผูกกับบทความเพื่อดูผลต่อบทความ ทุกขั้นบันทึกใน `automation_runs` (สถานะ/เหตุผล) และ idempotent เมื่อประมวลผลซ้ำ
- **Acceptance criteria:**
  1. **Given** โพสต์เผยแพร่แล้ว **When** ครบ 24 ชม. **Then** มี analytics snapshot ของโพสต์นั้น (Phase 6) หรือ N/A ถ้า provider ไม่ให้

#### FR-CMS-023 · Handle article update

- **ที่มา:** "ต้องรองรับ Article Update" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** เมื่อบทความถูกแก้ไข: โพสต์ที่ยังไม่เผยแพร่ของบทความนั้นถูก `PAUSED` (source_changed) พร้อม diff และต้องตรวจ/อนุมัติใหม่ (FR-SCH-026) โพสต์ที่เผยแพร่แล้วไม่ถูกแก้อัตโนมัติ (แจ้งเตือนให้พิจารณาแก้ไขเมื่อแพลตฟอร์มรองรับ)
- **Acceptance criteria:**
  1. **Given** บทความมีโพสต์รอเผยแพร่ 2 รายการ **When** Ghost ส่ง `post.edited` **Then** ทั้ง 2 เป็น `PAUSED` และ reviewer เห็น diff ของบทความ

#### FR-CMS-024 · Handle article unpublish

- **ที่มา:** "ต้องรองรับ Article Unpublish" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** เมื่อบทความถูก unpublish/ลบ: โพสต์ที่ยังไม่เผยแพร่ของบทความนั้นถูก `CANCELLED` ทันที (รวม reminder) และแจ้งเตือนว่ามีโพสต์ที่เผยแพร่ไปแล้วซึ่งลิงก์อาจเสีย
- **Acceptance criteria:**
  1. **Given** บทความมีโพสต์ `SCHEDULED` 3 รายการและ `PUBLISHED` 1 รายการ **When** Ghost ส่ง `post.unpublished` **Then** 3 รายการเป็น `CANCELLED` และ owner ได้รับแจ้งเรื่องโพสต์ที่เผยแพร่แล้ว 1 รายการ

<a id="fr-tcas"></a>

### 4.13 FR-TCAS — TCAS Automation (โมดูลเสริม) (§9)

**แผนโพสต์เตือน (reminder plan offsets)** — เวลาเริ่มต้นของ offset รายวันคือ 09:00 Asia/Bangkok (ตั้งค่าต่อแบรนด์ได้)

| Offset | สูตรวันที่ | FR |
| - | - | - |
| วันที่เผยแพร่บทความ | slot ถัดไปหลังบทความเผยแพร่ | FR-TCAS-004 |
| ก่อนเปิดรับสมัคร 3 วัน | `starts_on - 3d` | FR-TCAS-005 |
| วันเปิดรับสมัคร | `starts_on` | FR-TCAS-006 |
| ก่อนปิดรับสมัคร 7 วัน | `ends_on - 7d` | FR-TCAS-007 |
| ก่อนปิดรับสมัคร 3 วัน | `ends_on - 3d` | FR-TCAS-008 |
| ก่อนปิดรับสมัคร 1 วัน | `ends_on - 1d` | FR-TCAS-009 |
| วันสุดท้ายของการสมัคร | `ends_on` ก่อน `end_time` - 3h (ไม่ทราบเวลา → ส่งตรวจ) | FR-TCAS-010, FR-TCAS-013 |

#### FR-TCAS-001 · TCAS admission record data model

- **ที่มา:** "University", "Faculty", "Program", "TCAS Year", "TCAS Round", "Application Start Date", "Application End Date", "Application End Time", "Announcement URL", "Article URL", "Verification Status", "Source Updated At" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** เก็บรายการรับสมัคร TCAS ต่อแบรนด์ (เฉพาะ deployment ที่เปิดโมดูล TCAS) ในตาราง `tcas_programs` + `tcas_deadlines` (ดู DATABASE_SCHEMA §7): `university`, `faculty`, `program`, `tcas_year` (ปี พ.ศ. ตามที่ประกาศ เช่น 2570), `tcas_round` (`1`-`4`, `other`), วันเริ่ม/วันสิ้นสุดการสมัคร (`starts_on`, `ends_on`), เวลาปิดรับ (`end_time` nullable = ไม่ทราบ), `announcement_url`, `article_url`, `verification_status` (`unverified`, `verified`, `changed`, `cancelled`), `source_updated_at` วัน/เวลาเป็น date + time ในเขต Asia/Bangkok และคำนวณ `ends_at` (UTC) เฉพาะเมื่อทราบเวลาปิด
- **Acceptance criteria:**
  1. **Given** รายการที่ไม่มีเวลาปิดรับ **When** บันทึก **Then** บันทึกได้ `end_time` และ `ends_at` เป็น NULL (ไม่เติม 23:59 ให้เอง)
  2. **Given** วันสิ้นสุดก่อนวันเริ่มรับสมัคร **When** บันทึก **Then** ได้ 422 (และ DB check constraint กันอีกชั้น)
  3. **Given** URL ที่ไม่ใช่ http(s) **When** บันทึก `announcement_url` **Then** ได้ 422

#### FR-TCAS-002 · TCAS data sync (import) with change detection

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** นำเข้า/sync รายการ TCAS จากแหล่งที่เจ้าของเลือก (Google Sheets, Ghost custom fields หรือกรอกในระบบ) ด้วย natural key (`brand_id`, `tcas_year`, `tcas_round`, `university`, `faculty`, `program`) และ `source_hash` เปรียบเทียบ `source_updated_at` และค่าฟิลด์เพื่อตรวจการเปลี่ยนแปลง sync ซ้ำได้โดยไม่สร้างข้อมูลซ้ำ
- **Acceptance criteria:**
  1. **Given** sync แถวเดิมซ้ำโดยไม่มีการเปลี่ยนแปลง **When** รัน sync **Then** ไม่มีรายการใหม่และไม่มีโพสต์ใหม่
  2. **Given** แถวเดิมมี `source_updated_at` ใหม่และวันปิดรับเปลี่ยน **When** รัน sync **Then** ระบบบันทึกการเปลี่ยนแปลงและเข้ากระบวนการ FR-TCAS-014

#### FR-TCAS-003 · Verification gate before planning

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** สร้างแผนโพสต์เฉพาะรายการ `verification_status = verified` (ผู้ verify ต้องมี `posts.approve` หรือสิทธิ์ที่กำหนด) รายการ `unverified` แสดงในคิวตรวจสอบ
- **Acceptance criteria:**
  1. **Given** รายการ `unverified` **When** ระบบวางแผนโพสต์ **Then** ไม่สร้างโพสต์ และรายการแสดงในคิว `รอตรวจสอบข้อมูล TCAS`

#### FR-TCAS-004 · Reminder offset: วันที่เผยแพร่บทความ

- **ที่มา:** "วันที่เผยแพร่บทความ" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** แผนโพสต์รายการ `วันที่เผยแพร่บทความ`: เวลา = วันที่บทความเผยแพร่ (ใช้ slot ถัดไปหลังบทความเผยแพร่) สร้างเป็น draft ผูกกับรายการ TCAS และบทความ ใช้ content template ของแต่ละ offset และผ่าน approval/กฎของแบรนด์ (ระยะห่าง 2 ชม., blackout) ถ้าเวลาชนกฎให้เลื่อนไปเวลาที่ใกล้ที่สุดที่ยังก่อนเส้นตาย
- **Acceptance criteria:**
  1. **Given** รายการ verified ที่ บทความเผยแพร่ 2026-12-22 08:00 และ slot ถัดไป 09:00 และวันนี้ยังไม่ถึงเวลาของ offset นี้ **When** สร้างแผน **Then** โพสต์ถูกวางที่ 2026-12-22 09:00 (เวลาไทย)
  2. **Given** เวลาของ offset นี้ผ่านไปแล้ว **When** สร้างแผน **Then** ไม่สร้างโพสต์ของ offset นี้ (FR-TCAS-011)

#### FR-TCAS-005 · Reminder offset: ก่อนเปิดรับสมัคร 3 วัน

- **ที่มา:** "ก่อนเปิดรับสมัคร 3 วัน" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** แผนโพสต์รายการ `ก่อนเปิดรับสมัคร 3 วัน`: เวลา = `starts_on - 3 วัน` ณ เวลาเริ่มต้นของแบรนด์ (ค่าเริ่มต้น 09:00) สร้างเป็น draft ผูกกับรายการ TCAS และบทความ ใช้ content template ของแต่ละ offset และผ่าน approval/กฎของแบรนด์ (ระยะห่าง 2 ชม., blackout) ถ้าเวลาชนกฎให้เลื่อนไปเวลาที่ใกล้ที่สุดที่ยังก่อนเส้นตาย
- **Acceptance criteria:**
  1. **Given** รายการ verified ที่ เปิดรับ 2027-01-10 และวันนี้ยังไม่ถึงเวลาของ offset นี้ **When** สร้างแผน **Then** โพสต์ถูกวางที่ 2027-01-07 09:00
  2. **Given** เวลาของ offset นี้ผ่านไปแล้ว **When** สร้างแผน **Then** ไม่สร้างโพสต์ของ offset นี้ (FR-TCAS-011)

#### FR-TCAS-006 · Reminder offset: วันเปิดรับสมัคร

- **ที่มา:** "วันเปิดรับสมัคร" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** แผนโพสต์รายการ `วันเปิดรับสมัคร`: เวลา = `starts_on` ณ เวลาเริ่มต้น (ถ้าเปิดรับเวลาที่ระบุ ให้โพสต์หลังเวลาเปิด) สร้างเป็น draft ผูกกับรายการ TCAS และบทความ ใช้ content template ของแต่ละ offset และผ่าน approval/กฎของแบรนด์ (ระยะห่าง 2 ชม., blackout) ถ้าเวลาชนกฎให้เลื่อนไปเวลาที่ใกล้ที่สุดที่ยังก่อนเส้นตาย
- **Acceptance criteria:**
  1. **Given** รายการ verified ที่ เปิดรับ 2027-01-10 และวันนี้ยังไม่ถึงเวลาของ offset นี้ **When** สร้างแผน **Then** โพสต์ถูกวางที่ 2027-01-10 09:00
  2. **Given** เวลาของ offset นี้ผ่านไปแล้ว **When** สร้างแผน **Then** ไม่สร้างโพสต์ของ offset นี้ (FR-TCAS-011)

#### FR-TCAS-007 · Reminder offset: ก่อนปิดรับสมัคร 7 วัน

- **ที่มา:** "ก่อนปิดรับสมัคร 7 วัน" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** แผนโพสต์รายการ `ก่อนปิดรับสมัคร 7 วัน`: เวลา = `ends_on - 7 วัน` ณ เวลาเริ่มต้น สร้างเป็น draft ผูกกับรายการ TCAS และบทความ ใช้ content template ของแต่ละ offset และผ่าน approval/กฎของแบรนด์ (ระยะห่าง 2 ชม., blackout) ถ้าเวลาชนกฎให้เลื่อนไปเวลาที่ใกล้ที่สุดที่ยังก่อนเส้นตาย
- **Acceptance criteria:**
  1. **Given** รายการ verified ที่ ปิดรับ 2027-01-31 และวันนี้ยังไม่ถึงเวลาของ offset นี้ **When** สร้างแผน **Then** โพสต์ถูกวางที่ 2027-01-24 09:00
  2. **Given** เวลาของ offset นี้ผ่านไปแล้ว **When** สร้างแผน **Then** ไม่สร้างโพสต์ของ offset นี้ (FR-TCAS-011)

#### FR-TCAS-008 · Reminder offset: ก่อนปิดรับสมัคร 3 วัน

- **ที่มา:** "ก่อนปิดรับสมัคร 3 วัน" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** แผนโพสต์รายการ `ก่อนปิดรับสมัคร 3 วัน`: เวลา = `ends_on - 3 วัน` ณ เวลาเริ่มต้น สร้างเป็น draft ผูกกับรายการ TCAS และบทความ ใช้ content template ของแต่ละ offset และผ่าน approval/กฎของแบรนด์ (ระยะห่าง 2 ชม., blackout) ถ้าเวลาชนกฎให้เลื่อนไปเวลาที่ใกล้ที่สุดที่ยังก่อนเส้นตาย
- **Acceptance criteria:**
  1. **Given** รายการ verified ที่ ปิดรับ 2027-01-31 และวันนี้ยังไม่ถึงเวลาของ offset นี้ **When** สร้างแผน **Then** โพสต์ถูกวางที่ 2027-01-28 09:00
  2. **Given** เวลาของ offset นี้ผ่านไปแล้ว **When** สร้างแผน **Then** ไม่สร้างโพสต์ของ offset นี้ (FR-TCAS-011)

#### FR-TCAS-009 · Reminder offset: ก่อนปิดรับสมัคร 1 วัน

- **ที่มา:** "ก่อนปิดรับสมัคร 1 วัน" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** แผนโพสต์รายการ `ก่อนปิดรับสมัคร 1 วัน`: เวลา = `ends_on - 1 วัน` ณ เวลาเริ่มต้น สร้างเป็น draft ผูกกับรายการ TCAS และบทความ ใช้ content template ของแต่ละ offset และผ่าน approval/กฎของแบรนด์ (ระยะห่าง 2 ชม., blackout) ถ้าเวลาชนกฎให้เลื่อนไปเวลาที่ใกล้ที่สุดที่ยังก่อนเส้นตาย
- **Acceptance criteria:**
  1. **Given** รายการ verified ที่ ปิดรับ 2027-01-31 และวันนี้ยังไม่ถึงเวลาของ offset นี้ **When** สร้างแผน **Then** โพสต์ถูกวางที่ 2027-01-30 09:00
  2. **Given** เวลาของ offset นี้ผ่านไปแล้ว **When** สร้างแผน **Then** ไม่สร้างโพสต์ของ offset นี้ (FR-TCAS-011)

#### FR-TCAS-010 · Reminder offset: วันสุดท้ายของการสมัคร

- **ที่มา:** "วันสุดท้ายของการสมัคร" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** แผนโพสต์รายการ `วันสุดท้ายของการสมัคร`: เวลา = `ends_on` ณ เวลาที่เร็วกว่า `end_time` อย่างน้อยระยะกันชน (ค่าเริ่มต้น 3 ชม.) ถ้าไม่ทราบเวลาปิดให้ส่งตรวจ (FR-TCAS-013) สร้างเป็น draft ผูกกับรายการ TCAS และบทความ ใช้ content template ของแต่ละ offset และผ่าน approval/กฎของแบรนด์ (ระยะห่าง 2 ชม., blackout) ถ้าเวลาชนกฎให้เลื่อนไปเวลาที่ใกล้ที่สุดที่ยังก่อนเส้นตาย
- **Acceptance criteria:**
  1. **Given** รายการ verified ที่ ปิดรับ 2027-01-31 เวลา 16:30 และวันนี้ยังไม่ถึงเวลาของ offset นี้ **When** สร้างแผน **Then** โพสต์ถูกวางไม่ช้ากว่า 2027-01-31 13:30 และ `posts.expires_at` = 2027-01-31 16:30
  2. **Given** เวลาของ offset นี้ผ่านไปแล้ว **When** สร้างแผน **Then** ไม่สร้างโพสต์ของ offset นี้ (FR-TCAS-011)

#### FR-TCAS-011 · Create only future reminders

- **ที่มา:** "สร้างเฉพาะรายการที่ยังไม่พ้นกำหนด" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** ตอนวางแผน (และทุกครั้งที่ sync) สร้างเฉพาะ offset ที่เวลาที่คำนวณได้ยังอยู่ในอนาคต (มากกว่าเวลาปัจจุบัน + ระยะกันชนขั้นต่ำ) และก่อนเวลาปิดรับ รายการที่ปิดรับไปแล้วไม่สร้างอะไรเลย
- **Acceptance criteria:**
  1. **Given** วันนี้ 2027-01-29 และปิดรับ 2027-01-31 **When** สร้างแผนครั้งแรก **Then** สร้างเฉพาะ `ก่อนปิด 1 วัน` และ `วันสุดท้าย` (และ `วันที่เผยแพร่บทความ` ถ้ายังไม่ได้โพสต์)

#### FR-TCAS-012 · No duplicate reminders on re-sync

- **ที่มา:** "ไม่สร้างโพสต์ซ้ำเมื่อมีการ Sync ข้อมูลใหม่" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** แต่ละ reminder มี dedupe key ต่อ (`tcas_program_id`, offset, `social_account_id`) บังคับด้วย unique constraint (เช่น `automation_runs.dedupe_key` ตาม DATABASE_SCHEMA) การ sync ซ้ำจะอัปเดต/ข้าม ไม่สร้างใหม่
- **Acceptance criteria:**
  1. **Given** แผนของรายการหนึ่งถูกสร้างแล้ว **When** sync ข้อมูลเดิมอีก 3 ครั้ง **Then** จำนวน reminder ไม่เปลี่ยน
  2. **Given** 2 worker รันวางแผนรายการเดียวกันพร้อมกัน **When** ทั้งคู่เสร็จ **Then** ไม่มี reminder ซ้ำ (unique constraint)

#### FR-TCAS-013 · Unknown closing time goes to review

- **ที่มา:** "หากไม่ทราบเวลาปิดรับสมัคร ห้ามเดาเวลาเอง ให้ส่งเข้าตรวจสอบ" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** ถ้า `end_time` เป็น NULL ห้ามเดาเวลาปิด (เช่นห้ามตั้ง 23:59) reminder ที่ขึ้นกับเวลาปิด (โดยเฉพาะ `วันสุดท้ายของการสมัคร`) และ `posts.expires_at` ถูกตั้งเป็นสถานะ `needs_review` และสร้างงานตรวจให้ reviewer กรอกเวลาที่ยืนยันจากประกาศ
- **Acceptance criteria:**
  1. **Given** รายการที่ไม่มีเวลาปิด **When** สร้างแผน **Then** reminder `วันสุดท้าย` อยู่ในคิวตรวจสอบ ไม่ถูกตั้งเวลา และไม่มีการเติมเวลาอัตโนมัติ
  2. **Given** reviewer กรอกเวลาปิด 16:30 พร้อมแหล่งอ้างอิง **When** บันทึก **Then** ระบบคำนวณเวลา reminder และ `posts.expires_at` แล้วส่งเข้า approval

#### FR-TCAS-014 · Deadline change: pause related queue and recalculate

- **ที่มา:** "หากประกาศเปลี่ยนวันปิดรับสมัคร ให้ระงับคิวที่เกี่ยวข้องและคำนวณเวลาใหม่" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** เมื่อวัน/เวลาเปิดหรือปิดรับเปลี่ยน (`verification_status` เป็น `changed` และ `tcas_deadlines.revision` เพิ่ม): reminder ที่ยังไม่เผยแพร่ของรายการนั้นถูก `PAUSED` ทันที (ภายในรอบ sync) คำนวณเวลาใหม่ตาม offset, offset ที่กลายเป็นอดีตถูก `CANCELLED`, offset ที่เพิ่งเป็นไปได้ถูกสร้างใหม่, ข้อความที่มีวันที่ถูกสร้างใหม่ (version ใหม่) และต้องอนุมัติใหม่ก่อนกลับเข้าคิว หลังผู้ตรวจยืนยันข้อมูลใหม่ สถานะกลับเป็น `verified`
- **Acceptance criteria:**
  1. **Given** ปิดรับเดิม 2027-01-31 เลื่อนเป็น 2027-02-07 และ reminder `ก่อนปิด 3 วัน` ยังไม่เผยแพร่ **When** sync พบการเปลี่ยน **Then** reminder ถูก `PAUSED` แล้วคำนวณใหม่เป็น 2027-02-04 09:00 เป็นเวอร์ชันใหม่ที่ `PENDING_REVIEW`
  2. **Given** ปิดรับเลื่อนเร็วขึ้นจน offset `ก่อนปิด 7 วัน` เป็นอดีต **When** sync **Then** reminder นั้นเป็น `CANCELLED` พร้อมเหตุผล `deadline_changed`

#### FR-TCAS-015 · Cancelled announcement: cancel related posts immediately

- **ที่มา:** "หากประกาศถูกยกเลิก ให้ยกเลิกโพสต์ที่เกี่ยวข้องทันที" · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** เมื่อรายการถูกตั้ง `verification_status = cancelled` (จาก sync หรือคน) โพสต์ที่ยังไม่เผยแพร่ทั้งหมดของรายการนั้น (ทุก offset ทุกบัญชี รวมที่อยู่ระหว่าง `QUEUED`) ถูก `CANCELLED` ทันทีใน transaction เดียว และแจ้งเตือน owner พร้อมรายการโพสต์ที่เผยแพร่ไปแล้ว (เพื่อพิจารณาลบ/แก้บนแพลตฟอร์มที่รองรับ)
- **Acceptance criteria:**
  1. **Given** รายการมี reminder `SCHEDULED` 4 รายการ และ `QUEUED` 1 รายการ **When** ประกาศถูกยกเลิก **Then** ทั้ง 5 เป็น `CANCELLED` worker ไม่ส่งรายการ `QUEUED` (ตรวจสถานะก่อนเรียก provider) และ owner ได้รับแจ้ง

#### FR-TCAS-016 · Reminder content grounded in verified TCAS data

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** Should · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** ข้อความ reminder ใช้ template ที่ดึงค่าจากฟิลด์ที่ verified เท่านั้น (ชื่อมหาวิทยาลัย/คณะ/สาขา/รอบ/วันเวลา/ลิงก์) ถ้า AI ช่วยเขียนต้องผ่าน FR-AI-030 และแสดงวันที่ภาษาไทย (เช่น `31 ม.ค. 2570`) ตามการตั้งค่า
- **Acceptance criteria:**
  1. **Given** template มี `{{deadline_th}}` **When** สร้าง reminder **Then** ได้วันที่ภาษาไทยตรงกับข้อมูลที่ verified

<a id="fr-mcp"></a>

### 4.14 FR-MCP — MCP Server for ChatGPT (§10)

**รายการ MCP tools (§10)** — รายละเอียด schema อยู่ใน [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md)

| Tool | กลุ่ม | Scope | Annotations | dry_run | Priority | FR |
| - | - | - | - | - | - | - |
| `list_workspaces` | Workspace | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-003 |
| `list_brands` | Workspace | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-004 |
| `get_brand` | Workspace | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-005 |
| `list_social_accounts` | Workspace | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-006 |
| `get_account_status` | Workspace | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-007 |
| `list_posts` | Posts | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-008 |
| `get_post` | Posts | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-009 |
| `create_draft` | Posts | `social:draft` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | - | MVP | FR-MCP-010 |
| `update_draft` | Posts | `social:draft` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | - | MVP | FR-MCP-011 |
| `duplicate_post` | Posts | `social:draft` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | - | MVP | FR-MCP-012 |
| `preview_post` | Posts | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-013 |
| `schedule_post` | Posts | `social:schedule` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | ✓ | MVP | FR-MCP-014 |
| `reschedule_post` | Posts | `social:schedule` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | ✓ | MVP | FR-MCP-015 |
| `cancel_post` | Posts | `social:schedule` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | ✓ | MVP | FR-MCP-016 |
| `publish_post` | Posts | `social:publish` | `readOnlyHint: false`, `destructiveHint: true`, `openWorldHint: true` | ✓ | Should | FR-MCP-017 |
| `retry_failed_post` | Posts | `social:publish` | `readOnlyHint: false`, `destructiveHint: true`, `openWorldHint: true` | ✓ | Should | FR-MCP-018 |
| `get_calendar` | Calendar | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-019 |
| `get_queue` | Calendar | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-020 |
| `get_available_slots` | Calendar | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-021 |
| `get_next_available_slot` | Calendar | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-022 |
| `pause_queue` | Calendar | `social:schedule` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | ✓ | MVP | FR-MCP-023 |
| `resume_queue` | Calendar | `social:schedule` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | ✓ | MVP | FR-MCP-024 |
| `list_media` | Media | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-025 |
| `upload_media` | Media | `social:draft` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: true` | - | Should | FR-MCP-026 |
| `get_media` | Media | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-027 |
| `validate_media` | Media | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-028 |
| `list_pending_approvals` | Approval | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | MVP | FR-MCP-029 |
| `submit_for_approval` | Approval | `social:draft` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | - | MVP | FR-MCP-030 |
| `approve_post` | Approval | `social:approve` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | ✓ | Later | FR-MCP-031 |
| `reject_post` | Approval | `social:approve` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | ✓ | Later | FR-MCP-032 |
| `request_changes` | Approval | `social:approve` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | - | Later | FR-MCP-033 |
| `get_post_analytics` | Analytics | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | Later | FR-MCP-034 |
| `get_account_analytics` | Analytics | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | Later | FR-MCP-035 |
| `get_brand_analytics` | Analytics | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | Later | FR-MCP-036 |
| `get_top_posts` | Analytics | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | Later | FR-MCP-037 |
| `get_best_posting_times` | Analytics | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | Later | FR-MCP-038 |
| `get_performance_report` | Analytics | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | Later | FR-MCP-039 |
| `get_api_costs` | Analytics | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | Should | FR-MCP-040 |
| `create_automation` | Automation | `social:draft` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | - | Later | FR-MCP-041 |
| `list_automations` | Automation | `social:read` | `readOnlyHint: true`, `openWorldHint: false` | - | Later | FR-MCP-042 |
| `update_automation` | Automation | `social:draft` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | - | Later | FR-MCP-043 |
| `pause_automation` | Automation | `social:schedule` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | ✓ | Later | FR-MCP-044 |
| `import_article` | Automation | `social:draft` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: true` | ✓ | MVP | FR-MCP-045 |
| `generate_social_posts` | Automation | `social:draft` | `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` | - | MVP | FR-MCP-046 |

Permission แยก Read / Draft / Schedule / Approve / Publish / Delete ด้วย OAuth scopes ใน FR-MCP-058 · AI agent ไม่มี approve/publish โดยค่าเริ่มต้น (FR-APR-015)

#### FR-MCP-001 · Streamable HTTP transport (dual-era)

- **ที่มา:** "ใช้ Streamable HTTP ตามมาตรฐาน MCP ที่ตรวจสอบล่าสุด" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4) (ปัจจุบัน `cmd/mcp-server` เป็น stub ที่ออกด้วย exit code 2 โดยตั้งใจ)
- **รายละเอียด:** MCP server (`cmd/mcp-server`) ใช้ Streamable HTTP ตาม protocol revision `2026-07-28` (stateless) และรองรับ client ที่ใช้ `2025-11-25` (dual-era) ด้วย official Go SDK `github.com/modelcontextprotocol/go-sdk` (v1.9.1 ณ 2026-12-21) ตรวจ `Origin` header เพื่อกัน DNS rebinding และให้บริการบน HTTPS สาธารณะ
- **Acceptance criteria:**
  1. **Given** client ที่ส่ง `MCP-Protocol-Version: 2026-07-28` **When** เรียก `tools/list` **Then** ได้รายการ tool ทั้งหมดพร้อม schema และ annotations
  2. **Given** client รุ่น `2025-11-25` ที่ทำ `initialize` **When** เชื่อมต่อ **Then** ใช้งานได้ตามสเปกของ revision นั้น
  3. **Given** request ที่มี `Origin` ไม่อยู่ใน allowlist **When** ส่งเข้ามา **Then** ถูกปฏิเสธ 403

#### FR-MCP-002 · Support ChatGPT, Claude and other MCP agents

- **ที่มา:** "สร้าง MCP Server ที่รองรับการเชื่อมต่อกับ ChatGPT, Claude และ AI Agent ที่รองรับ MCP" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4) · 🔑 ChatGPT แผนที่รองรับ custom MCP แบบ write (ยืนยันแล้วเฉพาะ Business/Enterprise/Edu)
- **รายละเอียด:** รองรับ ChatGPT (OAuth 2.1 + PKCE เท่านั้น, CIMD/redirect ตามเอกสาร OpenAI), Claude และ MCP agent อื่น ทุกตัวเชื่อมต่อด้วย OAuth 2.1 เท่านั้น (MCP ไม่รับ API key; `dsk_` ใช้กับ REST API) และเข้าสู่ชั้น authorization เดียวกัน
- **Acceptance criteria:**
  1. **Given** ChatGPT เพิ่ม custom MCP server ด้วย URL `https://social.example.com/mcp` **When** ผู้ใช้ทำ OAuth สำเร็จ **Then** ChatGPT เรียก read tool ได้
  2. **Given** client ที่ส่ง API key (`dsk_`) แทน access token **When** เรียก MCP **Then** ถูกปฏิเสธ 401 ก่อนถึง tool ใด ๆ
  3. **Given** Claude ที่เชื่อมต่อด้วย OAuth โดยไม่ได้ scope อนุมัติ **When** เรียก `approve_post` **Then** ได้ tool error `insufficient_scope`

#### FR-MCP-003 · MCP tool list_workspaces

- **ที่มา:** "list_workspaces" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Workspace] คืน workspace ที่ผู้เรียกเป็นสมาชิก (id, name, timezone, role) · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `list_workspaces` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `list_workspaces` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-004 · MCP tool list_brands

- **ที่มา:** "list_brands" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Workspace] คืนแบรนด์ใน workspace ที่ผู้เรียกเข้าถึงได้ · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `list_brands` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `list_brands` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-005 · MCP tool get_brand

- **ที่มา:** "get_brand" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Workspace] คืนรายละเอียดแบรนด์ รวม guidelines, publishing rules, approval policy (ไม่รวม secret) · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_brand` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_brand` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-006 · MCP tool list_social_accounts

- **ที่มา:** "list_social_accounts" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Workspace] คืนบัญชีโซเชียลของแบรนด์พร้อมแพลตฟอร์ม สถานะ และ capability สรุป (ไม่รวม token) · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `list_social_accounts` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `list_social_accounts` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-007 · MCP tool get_account_status

- **ที่มา:** "get_account_status" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Workspace] คืน health, วันหมดอายุ token, โควตาคงเหลือ และสถานะ pause ของบัญชี · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_account_status` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_account_status` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-008 · MCP tool list_posts

- **ที่มา:** "list_posts" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Posts] ค้นหา/กรองโพสต์ (แบรนด์ สถานะ ช่วงเวลา แพลตฟอร์ม แคมเปญ) แบบ cursor pagination คืนเวลาทั้ง UTC และเวลาท้องถิ่น · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `list_posts` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `list_posts` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-009 · MCP tool get_post

- **ที่มา:** "get_post" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Posts] คืนโพสต์ เวอร์ชันล่าสุด targets และสถานะต่อปลายทาง (ใช้ติดตามผลหลัง publish) · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_post` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_post` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-010 · MCP tool create_draft

- **ที่มา:** "create_draft" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Posts] สร้าง draft (แบรนด์ ปลายทาง แคปชันกลาง/รายแพลตฟอร์ม สื่อ source URL) ติดป้ายผู้สร้างเป็น AI/ผู้ใช้ผ่าน MCP · scope: `social:draft` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:draft` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `create_draft` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `create_draft` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:draft` **When** เรียก `create_draft` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล

#### FR-MCP-011 · MCP tool update_draft

- **ที่มา:** "update_draft" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Posts] แก้ไข draft (สร้างเวอร์ชันใหม่) ถ้าโพสต์อนุมัติแล้วการแก้ไขทำให้ต้องอนุมัติใหม่ · scope: `social:draft` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:draft` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `update_draft` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `update_draft` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:draft` **When** เรียก `update_draft` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล

#### FR-MCP-012 · MCP tool duplicate_post

- **ที่มา:** "duplicate_post" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Posts] ทำสำเนาโพสต์เป็น draft ใหม่ (ไม่คัดลอกการอนุมัติ) · scope: `social:draft` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:draft` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `duplicate_post` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `duplicate_post` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:draft` **When** เรียก `duplicate_post` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล

#### FR-MCP-013 · MCP tool preview_post

- **ที่มา:** "preview_post" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Posts] คืน preview ต่อแพลตฟอร์ม (ข้อความหลังตัด/นับตัวอักษร คำเตือน capability ผลตรวจกฎ) โดยไม่เปลี่ยนข้อมูล · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `preview_post` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `preview_post` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-014 · MCP tool schedule_post

- **ที่มา:** "schedule_post" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Posts] ตั้งเวลาโพสต์ที่อนุมัติแล้ว (`scheduled_at` RFC 3339 หรือ `next_available_slot: true`) ตรวจกฎทั้งหมด · scope: `social:schedule` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · รองรับ `dry_run` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:schedule` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `schedule_post` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `schedule_post` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:schedule` **When** เรียก `schedule_post` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล
  4. **Given** อาร์กิวเมนต์ `dry_run: true` **When** เรียก `schedule_post` **Then** คืน `would_change` และ `warnings` โดยไม่เปลี่ยนข้อมูลใด ๆ (บันทึก audit `mcp.schedule_post.dry_run`)

#### FR-MCP-015 · MCP tool reschedule_post

- **ที่มา:** "reschedule_post" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Posts] เลื่อนเวลาโพสต์ที่ `SCHEDULED`/`PAUSED` · scope: `social:schedule` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · รองรับ `dry_run` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:schedule` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `reschedule_post` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `reschedule_post` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:schedule` **When** เรียก `reschedule_post` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล
  4. **Given** อาร์กิวเมนต์ `dry_run: true` **When** เรียก `reschedule_post` **Then** คืน `would_change` และ `warnings` โดยไม่เปลี่ยนข้อมูลใด ๆ (บันทึก audit `mcp.reschedule_post.dry_run`)

#### FR-MCP-016 · MCP tool cancel_post

- **ที่มา:** "cancel_post" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Posts] ยกเลิกโพสต์หรือบาง target ที่ยังไม่เผยแพร่ (CANCELLED เป็นสถานะสุดท้าย) หรือทุกโพสต์ที่ยังไม่เผยแพร่ของบทความเดียวกันด้วย `article_id` ไม่ลบโพสต์ที่เผยแพร่แล้วบนแพลตฟอร์ม · permission `posts.delete` · scope: `social:delete` · annotations: `readOnlyHint: false`, `destructiveHint: true`, `openWorldHint: false` · รองรับ `dry_run` · ต้องมี `idempotency_key` · ค่าเริ่มต้นต้องมี `confirmation_token` จาก dry-run
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:delete` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `cancel_post` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `cancel_post` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:delete` **When** เรียก `cancel_post` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล
  4. **Given** อาร์กิวเมนต์ `dry_run: true` **When** เรียก `cancel_post` **Then** คืน `would_change` และ `warnings` โดยไม่เปลี่ยนข้อมูลใด ๆ (บันทึก audit `mcp.cancel_post.dry_run`)
  5. **Given** ไม่ส่ง `confirmation_token` และ tool อยู่ใน policy `mcp.require_confirmation` **When** เรียกแบบ `dry_run: false` **Then** ได้ tool error `confirmation_required` พร้อมคำแนะนำให้เรียก `dry_run: true` ก่อน

#### FR-MCP-017 · MCP tool publish_post

- **ที่มา:** "publish_post" · **Priority:** Should · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Posts] เผยแพร่ทันทีสำหรับโพสต์ที่อนุมัติแล้ว คืน `QUEUED` ทันที ให้ติดตามด้วย `get_post` · scope: `social:publish` · annotations: `readOnlyHint: false`, `destructiveHint: true`, `openWorldHint: true` · รองรับ `dry_run` · ต้องมี `idempotency_key` · ค่าเริ่มต้นต้องมี `confirmation_token` จาก dry-run (policy `mcp.require_confirmation`)
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:publish` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `publish_post` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `publish_post` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:publish` **When** เรียก `publish_post` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล
  4. **Given** อาร์กิวเมนต์ `dry_run: true` **When** เรียก `publish_post` **Then** คืน `would_change` และ `warnings` โดยไม่เปลี่ยนข้อมูลใด ๆ (บันทึก audit `mcp.publish_post.dry_run`)
  5. **Given** โพสต์ที่ยังไม่อนุมัติหรือเนื้อหาหมดอายุ **When** เรียก `publish_post` **Then** ได้ tool error `not_approved` หรือ `content_expired`
  6. **Given** ไม่ส่ง `confirmation_token` และ tool อยู่ใน policy `mcp.require_confirmation` **When** เรียกแบบ `dry_run: false` **Then** ได้ tool error `confirmation_required` พร้อมคำแนะนำให้เรียก `dry_run: true` ก่อน

#### FR-MCP-018 · MCP tool retry_failed_post

- **ที่มา:** "retry_failed_post" · **Priority:** Should · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Posts] retry เฉพาะ target ที่ `FAILED` (target `UNKNOWN` ต้อง reconcile ก่อน) · scope: `social:publish` · annotations: `readOnlyHint: false`, `destructiveHint: true`, `openWorldHint: true` · รองรับ `dry_run` · ต้องมี `idempotency_key` · ค่าเริ่มต้นต้องมี `confirmation_token` จาก dry-run (policy `mcp.require_confirmation`)
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:publish` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `retry_failed_post` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `retry_failed_post` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:publish` **When** เรียก `retry_failed_post` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล
  4. **Given** อาร์กิวเมนต์ `dry_run: true` **When** เรียก `retry_failed_post` **Then** คืน `would_change` และ `warnings` โดยไม่เปลี่ยนข้อมูลใด ๆ (บันทึก audit `mcp.retry_failed_post.dry_run`)
  5. **Given** ไม่ส่ง `confirmation_token` และ tool อยู่ใน policy `mcp.require_confirmation` **When** เรียกแบบ `dry_run: false` **Then** ได้ tool error `confirmation_required` พร้อมคำแนะนำให้เรียก `dry_run: true` ก่อน

#### FR-MCP-019 · MCP tool get_calendar

- **ที่มา:** "get_calendar" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Calendar] คืนโพสต์ในช่วงวันที่ (เช่น วันนี้) ตาม timezone ที่ระบุหรือของผู้ใช้ · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_calendar` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_calendar` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)
  3. **Given** คำสั่ง `ดูโพสต์ที่ตั้งเวลาไว้วันนี้` และผู้ใช้ timezone Asia/Bangkok **When** model เรียก `get_calendar` ช่วงวันนี้ **Then** ช่วงที่ใช้คือ 00:00-23:59 เวลาไทย และผลแสดงเวลาท้องถิ่น

#### FR-MCP-020 · MCP tool get_queue

- **ที่มา:** "get_queue" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Calendar] คืนคิวของแบรนด์/บัญชี พร้อมสถานะ pause และ slot ถัดไป · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_queue` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_queue` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-021 · MCP tool get_available_slots

- **ที่มา:** "get_available_slots" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Calendar] คืน slot ว่าง N รายการที่ผ่านกฎ สำหรับบัญชี/แบรนด์ในช่วงเวลา · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_available_slots` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_available_slots` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-022 · MCP tool get_next_available_slot

- **ที่มา:** "get_next_available_slot" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Calendar] คืน slot ว่างถัดไปของบัญชี/แบรนด์ · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_next_available_slot` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_next_available_slot` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-023 · MCP tool pause_queue

- **ที่มา:** "pause_queue" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Calendar] หยุดคิวระดับแบรนด์/บัญชี/ประเภทสื่อ (ต้องมี `queue.control`) คืนจำนวนโพสต์ที่ได้รับผล · scope: `social:schedule` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · รองรับ `dry_run` · ต้องมี `idempotency_key` · ค่าเริ่มต้นต้องมี `confirmation_token` จาก dry-run (policy `mcp.require_confirmation`)
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:schedule` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `pause_queue` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `pause_queue` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:schedule` **When** เรียก `pause_queue` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล
  4. **Given** อาร์กิวเมนต์ `dry_run: true` **When** เรียก `pause_queue` **Then** คืน `would_change` และ `warnings` โดยไม่เปลี่ยนข้อมูลใด ๆ (บันทึก audit `mcp.pause_queue.dry_run`)
  5. **Given** ไม่ส่ง `confirmation_token` และ tool อยู่ใน policy `mcp.require_confirmation` **When** เรียกแบบ `dry_run: false` **Then** ได้ tool error `confirmation_required` พร้อมคำแนะนำให้เรียก `dry_run: true` ก่อน

#### FR-MCP-024 · MCP tool resume_queue

- **ที่มา:** "resume_queue" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Calendar] เริ่มคิวต่อพร้อมนโยบายจัดการโพสต์ที่เลยเวลา (ต้องมี `queue.control`) · scope: `social:schedule` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · รองรับ `dry_run` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:schedule` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `resume_queue` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `resume_queue` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:schedule` **When** เรียก `resume_queue` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล
  4. **Given** อาร์กิวเมนต์ `dry_run: true` **When** เรียก `resume_queue` **Then** คืน `would_change` และ `warnings` โดยไม่เปลี่ยนข้อมูลใด ๆ (บันทึก audit `mcp.resume_queue.dry_run`)

#### FR-MCP-025 · MCP tool list_media

- **ที่มา:** "list_media" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Media] ค้นหาสื่อในคลังของแบรนด์ · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `list_media` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `list_media` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-026 · MCP tool upload_media

- **ที่มา:** "upload_media" · **Priority:** Should · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Media] นำเข้าสื่อจาก URL สาธารณะ (ผ่าน fetcher ที่ป้องกัน SSRF) หรือขอ presigned upload URL · scope: `social:draft` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: true` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:draft` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `upload_media` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `upload_media` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:draft` **When** เรียก `upload_media` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล

#### FR-MCP-027 · MCP tool get_media

- **ที่มา:** "get_media" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Media] คืน metadata และ URL preview อายุสั้นของสื่อ · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_media` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_media` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-028 · MCP tool validate_media

- **ที่มา:** "validate_media" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Media] ตรวจสื่อกับ spec ของปลายทางที่ระบุ คืนรายการปัญหา/คำแนะนำ · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `validate_media` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `validate_media` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-029 · MCP tool list_pending_approvals

- **ที่มา:** "list_pending_approvals" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Approval] คืนโพสต์ที่รออนุมัติในแบรนด์ที่ผู้เรียกเข้าถึงได้ · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `list_pending_approvals` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `list_pending_approvals` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-030 · MCP tool submit_for_approval

- **ที่มา:** "submit_for_approval" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Approval] ส่งเวอร์ชันปัจจุบันเข้าคิวอนุมัติ · scope: `social:draft` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:draft` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `submit_for_approval` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `submit_for_approval` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:draft` **When** เรียก `submit_for_approval` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล

#### FR-MCP-031 · MCP tool approve_post

- **ที่มา:** "approve_post" · **Priority:** Later · **Phase:** 4-5
- **สถานะ:** ⏳ Planned (Phase 4-5)
- **รายละเอียด:** [Approval] อนุมัติเวอร์ชันที่ระบุ (ต้องส่ง `version_id`) เฉพาะผู้ใช้ที่เป็นมนุษย์และมี `posts.approve` — AI agent key ใช้ไม่ได้ · scope: `social:approve` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · รองรับ `dry_run` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:approve` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `approve_post` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `approve_post` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:approve` **When** เรียก `approve_post` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล
  4. **Given** อาร์กิวเมนต์ `dry_run: true` **When** เรียก `approve_post` **Then** คืน `would_change` และ `warnings` โดยไม่เปลี่ยนข้อมูลใด ๆ (บันทึก audit `mcp.approve_post.dry_run`)
  5. **Given** token ที่ออกให้ AI agent หรือ API key แบบ `is_ai_agent` **When** เรียก `approve_post` **Then** ได้ tool error `forbidden` เสมอ

#### FR-MCP-032 · MCP tool reject_post

- **ที่มา:** "reject_post" · **Priority:** Later · **Phase:** 4-5
- **สถานะ:** ⏳ Planned (Phase 4-5)
- **รายละเอียด:** [Approval] ปฏิเสธพร้อมเหตุผล · scope: `social:approve` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · รองรับ `dry_run` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:approve` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `reject_post` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `reject_post` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:approve` **When** เรียก `reject_post` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล
  4. **Given** อาร์กิวเมนต์ `dry_run: true` **When** เรียก `reject_post` **Then** คืน `would_change` และ `warnings` โดยไม่เปลี่ยนข้อมูลใด ๆ (บันทึก audit `mcp.reject_post.dry_run`)

#### FR-MCP-033 · MCP tool request_changes

- **ที่มา:** "request_changes" · **Priority:** Later · **Phase:** 4-5
- **สถานะ:** ⏳ Planned (Phase 4-5)
- **รายละเอียด:** [Approval] ขอแก้ไขพร้อมเหตุผล · scope: `social:approve` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:approve` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `request_changes` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `request_changes` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:approve` **When** เรียก `request_changes` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล

#### FR-MCP-034 · MCP tool get_post_analytics

- **ที่มา:** "get_post_analytics" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** [Analytics] คืน metric ของโพสต์ (N/A เมื่อ provider ไม่ให้) · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_post_analytics` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_post_analytics` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-035 · MCP tool get_account_analytics

- **ที่มา:** "get_account_analytics" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** [Analytics] คืน metric ระดับบัญชีในช่วงเวลา · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_account_analytics` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_account_analytics` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-036 · MCP tool get_brand_analytics

- **ที่มา:** "get_brand_analytics" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** [Analytics] คืน metric รวมระดับแบรนด์ · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_brand_analytics` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_brand_analytics` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-037 · MCP tool get_top_posts

- **ที่มา:** "get_top_posts" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** [Analytics] คืนโพสต์ที่ผลดีที่สุดตาม metric ที่ระบุ · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_top_posts` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_top_posts` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-038 · MCP tool get_best_posting_times

- **ที่มา:** "get_best_posting_times" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** [Analytics] คืนช่วงเวลาที่ engagement สูง หรือ `insufficient_data` · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_best_posting_times` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_best_posting_times` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-039 · MCP tool get_performance_report

- **ที่มา:** "get_performance_report" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** [Analytics] คืนรายงานสรุป (เช่น engagement ย้อนหลัง 7 วัน) แบบ structured · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_performance_report` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_performance_report` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-040 · MCP tool get_api_costs

- **ที่มา:** "get_api_costs" · **Priority:** Should · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** [Analytics] คืนการใช้งาน/ค่าใช้จ่าย API และ AI ต่อแบรนด์/provider เป็น THB · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `get_api_costs` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `get_api_costs` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-041 · MCP tool create_automation

- **ที่มา:** "create_automation" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** [Automation] สร้าง automation (trigger/conditions/actions) ในสถานะ disabled จนกว่าคนเปิด (ต้องมี `automation.manage`) · scope: `social:draft` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · รองรับ `dry_run` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:draft` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `create_automation` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `create_automation` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:draft` **When** เรียก `create_automation` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล
  4. **Given** อาร์กิวเมนต์ `dry_run: true` **When** เรียก `create_automation` **Then** คืน `would_change` และ `warnings` (สำหรับ generate_social_posts คืนค่าประมาณต้นทุน AI โดยไม่เรียก model) โดยไม่เปลี่ยนข้อมูล

#### FR-MCP-042 · MCP tool list_automations

- **ที่มา:** "list_automations" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** [Automation] คืน automation และสรุปผลการทำงานล่าสุด · scope: `social:read` · annotations: `readOnlyHint: true`, `openWorldHint: false`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:read` และเข้าถึงได้เฉพาะแบรนด์ A **When** เรียก `list_automations` ด้วยอาร์กิวเมนต์ที่ถูกต้อง **Then** ได้ `structuredContent` ที่ตรง output schema และมีเฉพาะข้อมูลของแบรนด์ที่เข้าถึงได้
  2. **Given** อาร์กิวเมนต์อ้าง `brand_id` ที่ผู้ใช้ไม่มีสิทธิ์ **When** เรียก `list_automations` **Then** ได้ tool error `not_found` (ไม่เปิดเผยว่ามีอยู่)

#### FR-MCP-043 · MCP tool update_automation

- **ที่มา:** "update_automation" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** [Automation] แก้ไข automation (เวอร์ชันใหม่) · scope: `social:draft` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · รองรับ `dry_run` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:draft` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `update_automation` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `update_automation` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:draft` **When** เรียก `update_automation` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล
  4. **Given** อาร์กิวเมนต์ `dry_run: true` **When** เรียก `update_automation` **Then** คืน `would_change` และ `warnings` (สำหรับ generate_social_posts คืนค่าประมาณต้นทุน AI โดยไม่เรียก model) โดยไม่เปลี่ยนข้อมูล

#### FR-MCP-044 · MCP tool pause_automation

- **ที่มา:** "pause_automation" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** [Automation] หยุด automation · scope: `social:schedule` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:schedule` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `pause_automation` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `pause_automation` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:schedule` **When** เรียก `pause_automation` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล

#### FR-MCP-045 · MCP tool import_article

- **ที่มา:** "import_article" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Automation] นำเข้าบทความจาก URL หรือ CMS id เข้าสู่ CMS flow (ตรวจแบรนด์ ซ้ำ หมดอายุ) ผ่าน fetcher ที่ป้องกัน SSRF · scope: `social:draft` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: true` · รองรับ `dry_run` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:draft` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `import_article` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `import_article` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:draft` **When** เรียก `import_article` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล
  4. **Given** อาร์กิวเมนต์ `dry_run: true` **When** เรียก `import_article` **Then** คืน `would_change` และ `warnings` โดยไม่เปลี่ยนข้อมูลใด ๆ (บันทึก audit `mcp.import_article.dry_run`)

#### FR-MCP-046 · MCP tool generate_social_posts

- **ที่มา:** "generate_social_posts" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** [Automation] สร้าง draft รายแพลตฟอร์มจากบทความ/ข้อมูล TCAS ด้วย AI ตาม brand voice (ต้องมี `ai.use` และงบ AI; ถ้าเจ้าของยังไม่เปิด AI ใน MVP ใช้ content template แทน — PRD Q6) และส่งเข้า approval ตาม policy · scope: `social:draft` · annotations: `readOnlyHint: false`, `destructiveHint: false`, `openWorldHint: false` · รองรับ `dry_run` · ต้องมี `idempotency_key`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่มี scope `social:draft` และ permission ที่ตรงกันในแบรนด์นั้น **When** เรียก `generate_social_posts` พร้อม `idempotency_key` ใหม่ **Then** การเปลี่ยนแปลงสำเร็จ คืนผลตาม output schema และมี audit log ของ tool call
  2. **Given** เรียกซ้ำด้วย `idempotency_key` และอาร์กิวเมนต์เดิม **When** เรียก `generate_social_posts` อีกครั้ง **Then** ได้ผลเดิมพร้อม `idempotent_replay: true` และไม่เกิดการเปลี่ยนแปลงซ้ำ
  3. **Given** token ไม่มี scope `social:draft` **When** เรียก `generate_social_posts` **Then** ได้ HTTP 403 `insufficient_scope` (step-up) หรือ tool error ตาม FR-MCP-054 และไม่เปลี่ยนข้อมูล
  4. **Given** อาร์กิวเมนต์ `dry_run: true` **When** เรียก `generate_social_posts` **Then** คืน `would_change` และ `warnings` (สำหรับ generate_social_posts คืนค่าประมาณต้นทุน AI โดยไม่เรียก model) โดยไม่เปลี่ยนข้อมูล

#### FR-MCP-047 · MCP delete tools (delete_post, delete_media) — proposed

- **ที่มา:** "delete (permission Delete)" · **Priority:** Later · **Phase:** 4-5
- **สถานะ:** ⏳ Planned (Phase 4-5) · ข้อเสนอ ต้องให้เจ้าของยืนยัน
- **รายละเอียด:** MASTER_PROMPT แยก permission Delete แต่ไม่ได้ระบุชื่อ tool ลบ ใน Phase 4 permission Delete ใช้กับ `cancel_post` (FR-MCP-016) ส่วนการลบโพสต์ที่เผยแพร่แล้ว/ลบสื่อ (`delete_post`, `delete_media`) ยังไม่ออกแบบ ถ้าเพิ่มภายหลังจะเป็น scope `social:delete`, `destructiveHint: true`, บังคับ `dry_run` + `confirmation_token` + `idempotency_key` และค่าเริ่มต้นไม่เปิดให้ AI agent (สอดคล้อง MCP_SPECIFICATION)
- **Acceptance criteria:**
  1. **Given** token ที่มี `social:delete` และผู้ใช้มี `posts.delete` **When** เรียก `delete_post` แบบ `dry_run: true` **Then** คืนรายการสิ่งที่จะถูกลบและแพลตฟอร์มที่ลบไม่ได้ โดยไม่ลบจริง
  2. **Given** API key แบบ AI agent **When** เรียก `delete_post` **Then** ได้ tool error `forbidden`

#### FR-MCP-048 · Tool input schemas

- **ที่มา:** "Input Schema" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ทุก tool มี `inputSchema` (JSON Schema) ที่ระบุ type, required, enum, รูปแบบ (uuid, date-time RFC 3339), ขอบเขตค่า และคำอธิบายภาษาอังกฤษ + ตัวอย่างภาษาไทยใน description เพื่อให้ model เลือกใช้ถูก
- **Acceptance criteria:**
  1. **Given** รายการ tool ทั้งหมด **When** รัน contract test **Then** ทุก tool มี inputSchema ที่ valid และทุก field required มีคำอธิบาย

#### FR-MCP-049 · Tool output schemas (structured content)

- **ที่มา:** "Output Schema" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ทุก tool มี `outputSchema` และคืน `structuredContent` ที่ตรง schema พร้อม text summary ภาษาไทยสั้น ๆ เวลาในผลลัพธ์มีทั้ง UTC และเวลาท้องถิ่นของ workspace
- **Acceptance criteria:**
  1. **Given** tool ใด ๆ คืนผลสำเร็จ **When** validate ผลกับ outputSchema ใน test **Then** ผ่านทุก tool

#### FR-MCP-050 · Server-side validation of tool arguments

- **ที่มา:** "Validation" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** validate อาร์กิวเมนต์ซ้ำฝั่ง server ทุกครั้ง (ไม่เชื่อว่า client validate แล้ว) รวม business validation (สถานะที่เปลี่ยนได้ กฎการโพสต์ capability) ข้อผิดพลาดคืนเป็น tool error ที่บอก field และวิธีแก้
- **Acceptance criteria:**
  1. **Given** `scheduled_at` ไม่มี timezone offset **When** เรียก `schedule_post` **Then** ได้ tool error `validation_failed` ระบุ field `scheduled_at` และตัวอย่างรูปแบบที่ถูก

#### FR-MCP-051 · MCP authentication (OAuth 2.1 resource server)

- **ที่มา:** "Authentication" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** MCP server เป็น OAuth 2.1 resource server: เผยแพร่ Protected Resource Metadata (`/.well-known/oauth-protected-resource`), ตรวจ signature/`iss`/`aud`/`exp`/scope ทุก request, ตอบ 401 + `WWW-Authenticate` เมื่อไม่มี/ผิด token, ห้าม token passthrough ไปยัง API ภายนอก; ไม่รับ API key `dsk_` (ใช้กับ REST API เท่านั้น)
- **Acceptance criteria:**
  1. **Given** request ไม่มี token **When** เรียก `/mcp` **Then** ได้ 401 พร้อม `WWW-Authenticate: Bearer resource_metadata=...`
  2. **Given** token ที่ `aud` เป็น resource อื่น **When** เรียก tool **Then** ได้ 401

#### FR-MCP-052 · MCP authorization = scope ∩ RBAC ∩ brand

- **ที่มา:** "Authorization" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** สิทธิ์จริงของทุก tool call = OAuth scope (เพดาน) ∩ permission ของ role ผู้ใช้ใน workspace (ตรวจสดทุกครั้ง) ∩ แบรนด์ที่ผู้ใช้/คีย์เข้าถึงได้ scope อย่างเดียวไม่เคยให้สิทธิ์ และ AI agent ไม่มี approve/publish โดยค่าเริ่มต้น
- **Acceptance criteria:**
  1. **Given** token มี `social:schedule` แต่ผู้ใช้เป็น content_creator (ไม่มี `posts.schedule`) **When** เรียก `schedule_post` **Then** ได้ tool error `forbidden` (ไม่ใช่ step-up เพราะ re-auth ไม่ช่วย)

#### FR-MCP-053 · MCP brand isolation

- **ที่มา:** "Brand Isolation" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ทุก tool ที่เกี่ยวกับข้อมูลแบรนด์ต้องรับ `brand_id` (หรือ resolve จาก resource id) และตรวจว่าอยู่ใน workspace/แบรนด์ที่เข้าถึงได้ ผลลัพธ์ list ถูกกรองตามแบรนด์ ห้ามคืนข้อมูลข้ามแบรนด์แม้ model จะขอ
- **Acceptance criteria:**
  1. **Given** API key ที่จำกัดเฉพาะ แบรนด์ A **When** เรียก `list_posts` โดยไม่ระบุแบรนด์ **Then** ได้เฉพาะโพสต์ แบรนด์ A
  2. **Given** `create_draft` ใช้ media ของ แบรนด์ B ในโพสต์ แบรนด์ A **When** เรียก tool **Then** ได้ tool error `not_found` (id ที่อยู่นอกแบรนด์ถือว่ามองไม่เห็น)

#### FR-MCP-054 · MCP error handling and step-up

- **ที่มา:** "Error Handling" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** แยก error 3 ชั้น: (1) HTTP 401 (ไม่มี/ผิด token) (2) HTTP 403 `insufficient_scope` พร้อม scope ที่ต้องการ เพื่อ step-up (3) tool execution error (`isError: true`) สำหรับ business error เช่น `forbidden`, `not_found`, `validation_failed`, `invalid_state`, `content_expired`, `schedule_rule_violation`, `idempotency_key_reused`, `in_progress` ข้อความ error ภาษาไทย+code ภาษาอังกฤษ ไม่เปิดเผยรายละเอียดภายใน
- **Acceptance criteria:**
  1. **Given** token มีเฉพาะ `social:read` **When** เรียก `schedule_post` **Then** ได้ HTTP 403 `insufficient_scope` ที่มี `scope="social:read social:schedule"`
  2. **Given** เกิด error ภายใน (เช่น DB ล่ม) **When** เรียก tool **Then** ได้ tool error `internal_error` พร้อม request id และไม่มี stack trace/ข้อความ SQL

#### FR-MCP-055 · MCP audit logging

- **ที่มา:** "Audit Log" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** บันทึกทุก tool call (รวม dry-run และคำขอที่ถูกปฏิเสธ) ลง `audit_logs`: actor (user/api_key + OAuth client id), workspace, brand, tool, scopes, args hash + อาร์กิวเมนต์ที่ redact แล้ว, idempotency key, dry_run, ผลลัพธ์/error code, duration ห้ามบันทึก token การเปลี่ยนข้อมูลบันทึกใน transaction เดียวกับการเปลี่ยนแปลง
- **Acceptance criteria:**
  1. **Given** `schedule_post` สำเร็จ **When** ดู Activity Logs **Then** มีรายการที่ระบุ OAuth client (เช่น ChatGPT) ผู้ใช้ tool และโพสต์
  2. **Given** ตรวจ log ทั้งหมด **When** ค้นหา access token **Then** ไม่พบ token ใน audit/app log

#### FR-MCP-056 · MCP idempotency for mutating tools

- **ที่มา:** "Idempotency สำหรับคำสั่งที่เปลี่ยนข้อมูล" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** tool ที่เปลี่ยนข้อมูลรับ `idempotency_key` (UUID; required สำหรับทุก tool ที่เปลี่ยนข้อมูล ยกเว้นเมื่อ `dry_run: true`) เก็บผลด้วย key `(workspace_id, actor, tool, idempotency_key)` พร้อม fingerprint ของอาร์กิวเมนต์ อายุ 24 ชม. (ตาม MCP_SPECIFICATION §5.1) key เดิม+อาร์กิวเมนต์ต่าง = `idempotency_key_reused` key เดิมที่กำลังทำ = `idempotency_in_progress`
- **Acceptance criteria:**
  1. **Given** เรียก `create_draft` สองครั้งด้วย key เดียวกันพร้อมกัน **When** ทั้งสองเสร็จ **Then** มี draft เดียว และอีกคำขอได้ผลเดิมหรือ `in_progress`

#### FR-MCP-057 · MCP dry run for important commands

- **ที่มา:** "Dry Run สำหรับคำสั่งสำคัญ" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** tool สำคัญ (schedule, reschedule, cancel, publish, retry, approve, reject, pause/resume queue, create/update automation, import_article, generate_social_posts) รับ `dry_run: true` ที่ทำ validation ทั้งหมดแล้วคืน `would_change`/`warnings` โดยไม่เปลี่ยนข้อมูล (บันทึก audit `mcp.<tool>.dry_run`) และ tool ผลสูงตาม policy `mcp.require_confirmation` (ค่าเริ่มต้น `publish_post`, `retry_failed_post`, `cancel_post`, `pause_queue`) ต้องส่ง `confirmation_token` (HMAC, อายุ 5 นาที, ใช้ครั้งเดียว, ผูกกับ user/client/tool/args) ที่ได้จาก dry-run — รายละเอียดใน MCP_SPECIFICATION §5.2-5.3
- **Acceptance criteria:**
  1. **Given** `pause_queue` แบรนด์ A `dry_run: true` **When** เรียก tool **Then** คืนจำนวนโพสต์ที่จะถูกหยุดและรายการ โดยคิวยังทำงานปกติ
  2. **Given** ได้ `confirmation_token` จาก dry-run ของ `pause_queue` แล้วเปลี่ยนอาร์กิวเมนต์ **When** เรียกจริงด้วย token เดิม **Then** ได้ tool error `confirmation_mismatch`

#### FR-MCP-058 · Six non-overlapping MCP scopes

- **ที่มา:** "แยก Permission ระหว่าง Read, Draft, Schedule, Approve, Publish และ Delete" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** OAuth scopes 6 ตัวที่ไม่ซ้อนกัน `social:read`, `social:draft`, `social:schedule`, `social:approve`, `social:publish`, `social:delete` (+ `offline_access`) map กับ permission ภายใน (`social:read` ↔ `*.read`, `social:draft` ↔ `posts.draft`/`media.manage`/`ai.use`/`automation.manage`, `social:schedule` ↔ `posts.schedule`/`queue.control`, `social:approve` ↔ `posts.approve`, `social:publish` ↔ `posts.publish`, `social:delete` ↔ `posts.delete` ซึ่งใช้กับ `cancel_post`) ตาม MCP_SPECIFICATION §3 ขอ scope น้อยที่สุดตอนแรก (`social:read social:draft`) และ step-up เมื่อจำเป็น ทุก tool ประกาศ `_meta.securitySchemes`
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ consent เฉพาะ read+draft **When** model เรียก `publish_post` **Then** ได้ 403 `insufficient_scope` และ ChatGPT/Claude ขอ re-authorize
  2. **Given** หน้า consent **When** ผู้ใช้ดูรายการ scope **Then** เห็นคำอธิบายภาษาไทยของแต่ละ scope และเลือกได้ทีละตัว

#### FR-MCP-059 · Tool annotations (readOnlyHint / destructiveHint / openWorldHint)

- **ที่มา:** เพิ่มโดยทีม (ข้อกำหนดของ ChatGPT/MCP จาก docs/research/mcp.md) · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** ทุก tool ประกาศ annotations ครบ 4 ค่า (`readOnlyHint`, `destructiveHint`, `idempotentHint`, `openWorldHint` — Go SDK ใช้ `*bool` ต้องตั้งค่าเอง) ตามพฤติกรรมเมื่อ `dry_run=false`: read tools `readOnlyHint: true`; `publish_post`, `retry_failed_post`, `cancel_post` `destructiveHint: true`; tool ที่ติดต่อภายนอก `openWorldHint: true` (ChatGPT ถือว่า tool ที่ไม่มี `readOnlyHint: true` เป็น write action และขอการยืนยัน) ค่าจริงทุก tool อยู่ใน MCP_SPECIFICATION §4
- **Acceptance criteria:**
  1. **Given** รายการ tool **When** รัน test ตรวจ annotation **Then** ทุก tool ใน `social:read` มี `readOnlyHint: true`, ทุก tool ประกาศครบ 4 ค่า และ `publish_post`/`cancel_post` มี `destructiveHint: true`

#### FR-MCP-060 · Thai command: ดูโพสต์ที่ตั้งเวลาไว้วันนี้

- **ที่มา:** "ดูโพสต์ที่ตั้งเวลาไว้วันนี้" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** รองรับคำสั่งภาษาไทย "ดูโพสต์ที่ตั้งเวลาไว้วันนี้" — model เรียก `get_calendar` (ช่วงวันนี้ตาม timezone ผู้ใช้) แล้วสรุปเป็นภาษาไทย (การตีความภาษาไทยเป็นงานของ model ฝั่ง client; ฝั่งเราต้องมี tool/description/schema ที่ทำให้ทำได้ถูกต้องและปลอดภัย)
- **Acceptance criteria:**
  1. **Given** ผู้ใช้เชื่อม ChatGPT หรือ Claude ด้วยสิทธิ์ที่เพียงพอ และใช้ Mock Provider ใน staging **When** พิมพ์ "ดูโพสต์ที่ตั้งเวลาไว้วันนี้" **Then** ได้รายการโพสต์ `SCHEDULED` วันนี้ของแบรนด์ที่ผู้ใช้เข้าถึงได้ พร้อมเวลาไทย

#### FR-MCP-061 · Thai command: สร้างโพสต์จากบทความนี้ลง Facebook และ Instagram

- **ที่มา:** "สร้างโพสต์จากบทความนี้ลง Facebook และ Instagram" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** รองรับคำสั่งภาษาไทย "สร้างโพสต์จากบทความนี้ลง Facebook และ Instagram" — model เรียก `import_article` → `generate_social_posts` (เลือกบัญชี FB+IG ของแบรนด์ที่บทความสังกัด) → `submit_for_approval` (การตีความภาษาไทยเป็นงานของ model ฝั่ง client; ฝั่งเราต้องมี tool/description/schema ที่ทำให้ทำได้ถูกต้องและปลอดภัย)
- **Acceptance criteria:**
  1. **Given** ผู้ใช้เชื่อม ChatGPT หรือ Claude ด้วยสิทธิ์ที่เพียงพอ และใช้ Mock Provider ใน staging **When** พิมพ์ "สร้างโพสต์จากบทความนี้ลง Facebook และ Instagram" **Then** ได้ draft 2 ปลายทางของแบรนด์ที่ถูกต้อง สถานะ `PENDING_REVIEW` (ไม่เผยแพร่เอง)

#### FR-MCP-062 · Thai command: ตั้งเวลาโพสต์พรุ่งนี้เวลา 09:00 น.

- **ที่มา:** "ตั้งเวลาโพสต์พรุ่งนี้เวลา 09:00 น." · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** รองรับคำสั่งภาษาไทย "ตั้งเวลาโพสต์พรุ่งนี้เวลา 09:00 น." — model แปลงเป็น `scheduled_at` RFC 3339 +07:00 แล้วเรียก `schedule_post` แบบ `dry_run` ก่อน แสดงเวลา UTC และเวลาไทยให้ยืนยัน แล้วจึงเรียกจริง (การตีความภาษาไทยเป็นงานของ model ฝั่ง client; ฝั่งเราต้องมี tool/description/schema ที่ทำให้ทำได้ถูกต้องและปลอดภัย)
- **Acceptance criteria:**
  1. **Given** ผู้ใช้เชื่อม ChatGPT หรือ Claude ด้วยสิทธิ์ที่เพียงพอ และใช้ Mock Provider ใน staging **When** พิมพ์ "ตั้งเวลาโพสต์พรุ่งนี้เวลา 09:00 น." **Then** โพสต์ที่อนุมัติแล้วเป็น `SCHEDULED` เวลา 09:00 ICT ของวันถัดไป หรือได้ error ที่อธิบายว่าทำไมตั้งไม่ได้ (ยังไม่อนุมัติ/ชนกฎ)

#### FR-MCP-063 · Thai command: หาเวลาว่างสำหรับโพสต์อีก 5 เรื่อง

- **ที่มา:** "หาเวลาว่างสำหรับโพสต์อีก 5 เรื่อง" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** รองรับคำสั่งภาษาไทย "หาเวลาว่างสำหรับโพสต์อีก 5 เรื่อง" — model เรียก `get_available_slots` (count=5) สำหรับแบรนด์/บัญชีที่ระบุ (การตีความภาษาไทยเป็นงานของ model ฝั่ง client; ฝั่งเราต้องมี tool/description/schema ที่ทำให้ทำได้ถูกต้องและปลอดภัย)
- **Acceptance criteria:**
  1. **Given** ผู้ใช้เชื่อม ChatGPT หรือ Claude ด้วยสิทธิ์ที่เพียงพอ และใช้ Mock Provider ใน staging **When** พิมพ์ "หาเวลาว่างสำหรับโพสต์อีก 5 เรื่อง" **Then** ได้ 5 slot ที่ผ่านกฎทั้งหมด (ระยะห่าง 2 ชม., daily limit, blackout) โดยไม่จองหรือเปลี่ยนข้อมูล

#### FR-MCP-064 · Thai command: หยุดโพสต์ของ แบรนด์ A ทั้งหมดชั่วคราว

- **ที่มา:** "หยุดโพสต์ของ แบรนด์ A ทั้งหมดชั่วคราว" · **Priority:** MVP · **Phase:** 4
- **สถานะ:** ⏳ Planned (Phase 4)
- **รายละเอียด:** รองรับคำสั่งภาษาไทย "หยุดโพสต์ของ แบรนด์ A ทั้งหมดชั่วคราว" — model เรียก `pause_queue` (brand = แบรนด์ A) แบบ `dry_run` แสดงจำนวนโพสต์ที่ได้รับผล แล้วเรียกจริงหลังผู้ใช้ยืนยัน (การตีความภาษาไทยเป็นงานของ model ฝั่ง client; ฝั่งเราต้องมี tool/description/schema ที่ทำให้ทำได้ถูกต้องและปลอดภัย)
- **Acceptance criteria:**
  1. **Given** ผู้ใช้เชื่อม ChatGPT หรือ Claude ด้วยสิทธิ์ที่เพียงพอ และใช้ Mock Provider ใน staging **When** พิมพ์ "หยุดโพสต์ของ แบรนด์ A ทั้งหมดชั่วคราว" **Then** คิวของ แบรนด์ A ถูกหยุด โพสต์ที่รออยู่เป็น `PAUSED` และ แบรนด์ B ไม่ได้รับผล; ถ้าผู้ใช้ไม่มี `queue.control` ได้ `forbidden`

#### FR-MCP-065 · Thai command: สรุป Engagement ย้อนหลัง 7 วัน

- **ที่มา:** "สรุป Engagement ย้อนหลัง 7 วัน" · **Priority:** Later · **Phase:** 4 / 6
- **สถานะ:** ⏳ Planned (Phase 4 tool / Phase 6 ข้อมูล)
- **รายละเอียด:** รองรับคำสั่งภาษาไทย "สรุป Engagement ย้อนหลัง 7 วัน" — model เรียก `get_performance_report` (Last 7 Days) (การตีความภาษาไทยเป็นงานของ model ฝั่ง client; ฝั่งเราต้องมี tool/description/schema ที่ทำให้ทำได้ถูกต้องและปลอดภัย)
- **Acceptance criteria:**
  1. **Given** ผู้ใช้เชื่อม ChatGPT หรือ Claude ด้วยสิทธิ์ที่เพียงพอ และใช้ Mock Provider ใน staging **When** พิมพ์ "สรุป Engagement ย้อนหลัง 7 วัน" **Then** ได้สรุปจากข้อมูลจริง ค่าที่ไม่มีเป็น N/A (ก่อน Phase 6 tool ตอบว่ายังไม่มีข้อมูล analytics ไม่สร้างตัวเลข)

#### FR-MCP-066 · Thai command: สร้างโพสต์เตือนก่อนหมดเขตรับสมัคร 3 วัน

- **ที่มา:** "สร้างโพสต์เตือนก่อนหมดเขตรับสมัคร 3 วัน" · **Priority:** MVP · **Phase:** 4 / 5
- **สถานะ:** ⏳ Planned (Phase 4-5)
- **รายละเอียด:** รองรับคำสั่งภาษาไทย "สร้างโพสต์เตือนก่อนหมดเขตรับสมัคร 3 วัน" — model หา deadline จากข้อมูล TCAS/บทความที่ verified แล้วเรียก `create_draft` พร้อม `scheduled_at` = ปิดรับ - 3 วัน (หรือใช้ automation `create_reminder`) (การตีความภาษาไทยเป็นงานของ model ฝั่ง client; ฝั่งเราต้องมี tool/description/schema ที่ทำให้ทำได้ถูกต้องและปลอดภัย)
- **Acceptance criteria:**
  1. **Given** ผู้ใช้เชื่อม ChatGPT หรือ Claude ด้วยสิทธิ์ที่เพียงพอ และใช้ Mock Provider ใน staging **When** พิมพ์ "สร้างโพสต์เตือนก่อนหมดเขตรับสมัคร 3 วัน" **Then** ได้ draft ที่มีวันที่ตรงกับข้อมูลที่ verified รอการอนุมัติ; ถ้าไม่มีวันปิดรับที่ยืนยันแล้ว tool ตอบว่าต้องตรวจสอบข้อมูลก่อน ไม่เดาวัน

<a id="fr-auto"></a>

### 4.15 FR-AUTO — Automation Rule Engine (§11)

| ประเภท | รายการ (§11) | FR |
| - | - | - |
| Triggers (10) | Article Published, Article Updated, Article Unpublished, Webhook Received, Scheduled Time, Deadline Approaching, Post Published, Post Failed, Token Expiring, Engagement Threshold | FR-AUTO-002 ถึง FR-AUTO-011 |
| Conditions (12) | Brand, Platform, Category, Tag, Keyword, Date, Time, Approval Status, Content Status, Media Availability, Verification Status, Budget Remaining | FR-AUTO-012 ถึง FR-AUTO-023 |
| Actions (11) | Create Draft, Generate Caption, Generate Media, Schedule Post, Request Approval, Send Notification, Cancel Post, Update Post, Create Reminder, Update Google Sheets, Call Webhook | FR-AUTO-024 ถึง FR-AUTO-034 |
| Safety | Execution history, infinite loop prevention, duplicate execution prevention | FR-AUTO-035 ถึง FR-AUTO-037 |

#### FR-AUTO-001 · Automation builder (trigger / condition / action)

- **ที่มา:** "สร้าง Automation Builder แบบ Trigger / Condition / Action" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** หน้าสร้าง automation แบบไม่ต้องเขียนโค้ด: เลือก trigger 1 ตัว, condition หลายตัว (AND/OR แบบกลุ่ม), action หลายขั้นตามลำดับ เก็บเป็น JSON ที่ validate ด้วย schema มีเวอร์ชัน มีสถานะ enabled/disabled ทดสอบแบบ dry-run กับข้อมูลตัวอย่างได้ และอยู่ภายใต้แบรนด์ (ต้องมี `automation.manage`)
- **Acceptance criteria:**
  1. **Given** ผู้ใช้มี `automation.manage` ในแบรนด์ A **When** สร้าง automation `Article Published → Category = TCAS → Create Draft + Request Approval` และกด Test (dry-run) **Then** เห็นผลลัพธ์จำลองของแต่ละขั้นโดยไม่มีการสร้าง draft จริง
  2. **Given** action อ้างอิงบัญชีของแบรนด์อื่น **When** บันทึก **Then** ได้ 422 `validation_failed`

#### FR-AUTO-002 · Trigger: Article Published

- **ที่มา:** "Trigger: Article Published" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** trigger `Article Published`: บทความใหม่เผยแพร่ใน CMS (webhook/poll/import) เหตุการณ์ถูกส่งผ่าน outbox (at-least-once) และมี dedupe key ต่อเหตุการณ์
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled ใช้ trigger `Article Published` **When** Ghost ส่ง `post.published` ของเว็บไซต์ที่ผูกกับแบรนด์ **Then** automation ที่ใช้ trigger นี้ถูกประเมินครั้งเดียวต่อบทความ

#### FR-AUTO-003 · Trigger: Article Updated

- **ที่มา:** "Trigger: Article Updated" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** trigger `Article Updated`: บทความถูกแก้ไข (มี `updated_at` ใหม่และเนื้อหาสำคัญเปลี่ยน) เหตุการณ์ถูกส่งผ่าน outbox (at-least-once) และมี dedupe key ต่อเหตุการณ์
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled ใช้ trigger `Article Updated` **When** Ghost ส่ง `post.edited` ที่แก้เฉพาะ metadata ไม่สำคัญ **Then** ไม่ trigger ถ้าฟิลด์ที่สนใจ (ตั้งค่าได้) ไม่เปลี่ยน

#### FR-AUTO-004 · Trigger: Article Unpublished

- **ที่มา:** "Trigger: Article Unpublished" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** trigger `Article Unpublished`: บทความถูก unpublish/ลบ เหตุการณ์ถูกส่งผ่าน outbox (at-least-once) และมี dedupe key ต่อเหตุการณ์
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled ใช้ trigger `Article Unpublished` **When** Ghost ส่ง `post.unpublished` **Then** automation ถูกประเมินและ action เช่น Cancel Post ทำงาน

#### FR-AUTO-005 · Trigger: Webhook Received

- **ที่มา:** "Trigger: Webhook Received" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** trigger `Webhook Received`: รับ webhook ขาเข้าที่ผู้ใช้สร้างเอง (endpoint + secret ต่อ automation) พร้อม JSON payload เหตุการณ์ถูกส่งผ่าน outbox (at-least-once) และมี dedupe key ต่อเหตุการณ์
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled ใช้ trigger `Webhook Received` **When** request ที่ signature ถูกต้อง **Then** payload ใช้เป็นตัวแปรใน condition/action ได้ และ request ที่ signature ผิดไม่ trigger

#### FR-AUTO-006 · Trigger: Scheduled Time

- **ที่มา:** "Trigger: Scheduled Time" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** trigger `Scheduled Time`: ทำงานตามเวลา (cron/RRULE ใน timezone ของแบรนด์) เหตุการณ์ถูกส่งผ่าน outbox (at-least-once) และมี dedupe key ต่อเหตุการณ์
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled ใช้ trigger `Scheduled Time` **When** ตั้ง `ทุกวันจันทร์ 08:00 Asia/Bangkok` **Then** ทำงานครั้งเดียวต่อรอบแม้มี scheduler หลาย instance (advisory lock)

#### FR-AUTO-007 · Trigger: Deadline Approaching

- **ที่มา:** "Trigger: Deadline Approaching" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** trigger `Deadline Approaching`: deadline (เช่น `ends_on`, `posts.expires_at`) ใกล้ถึงตาม offset ที่กำหนด เหตุการณ์ถูกส่งผ่าน outbox (at-least-once) และมี dedupe key ต่อเหตุการณ์
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled ใช้ trigger `Deadline Approaching` **When** รายการ TCAS ปิดรับในอีก 3 วัน และ automation ตั้ง offset 3 วัน **Then** trigger ครั้งเดียวต่อรายการต่อ offset

#### FR-AUTO-008 · Trigger: Post Published

- **ที่มา:** "Trigger: Post Published" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** trigger `Post Published`: post target เผยแพร่สำเร็จ เหตุการณ์ถูกส่งผ่าน outbox (at-least-once) และมี dedupe key ต่อเหตุการณ์
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled ใช้ trigger `Post Published` **When** target IG เป็น `PUBLISHED` **Then** ได้ตัวแปร permalink/provider post id สำหรับ action ถัดไป

#### FR-AUTO-009 · Trigger: Post Failed

- **ที่มา:** "Trigger: Post Failed" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** trigger `Post Failed`: post target เป็น `FAILED` หรือ `UNKNOWN` เหตุการณ์ถูกส่งผ่าน outbox (at-least-once) และมี dedupe key ต่อเหตุการณ์
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled ใช้ trigger `Post Failed` **When** target FB เป็น `FAILED` หลัง retry ครบ **Then** trigger พร้อม error code และไม่ trigger ซ้ำสำหรับ attempt เดิม

#### FR-AUTO-010 · Trigger: Token Expiring

- **ที่มา:** "Trigger: Token Expiring" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** trigger `Token Expiring`: token ของบัญชีโซเชียลจะหมดอายุภายในช่วงที่กำหนดและ refresh อัตโนมัติไม่ได้ เหตุการณ์ถูกส่งผ่าน outbox (at-least-once) และมี dedupe key ต่อเหตุการณ์
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled ใช้ trigger `Token Expiring` **When** token LinkedIn จะหมดใน 7 วัน **Then** trigger ครั้งเดียวต่อบัญชีต่อเกณฑ์ (7 วัน, 1 วัน)

#### FR-AUTO-011 · Trigger: Engagement Threshold

- **ที่มา:** "Trigger: Engagement Threshold" · **Priority:** Later · **Phase:** 6
- **สถานะ:** ⏳ Planned (Phase 6)
- **รายละเอียด:** trigger `Engagement Threshold`: metric ของโพสต์เกินเกณฑ์ (เช่น engagement rate > 5% ภายใน 24 ชม.) จากข้อมูล analytics จริง เหตุการณ์ถูกส่งผ่าน outbox (at-least-once) และมี dedupe key ต่อเหตุการณ์
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled ใช้ trigger `Engagement Threshold` **When** โพสต์มี engagement เกินเกณฑ์ใน snapshot ล่าสุด **Then** trigger ครั้งเดียวต่อโพสต์ต่อกฎ และไม่ trigger จากค่า N/A

#### FR-AUTO-012 · Condition: Brand

- **ที่มา:** "Condition: Brand" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** condition `Brand`: แบรนด์ของเหตุการณ์ (ปกติ automation ผูกแบรนด์อยู่แล้ว ใช้กับ automation ระดับ workspace) ประเมินแบบ deterministic และบันทึกผลการประเมินแต่ละเงื่อนไขใน `automation_runs`
- **Acceptance criteria:**
  1. **Given** automation มีเงื่อนไข Brand **When** เหตุการณ์จาก แบรนด์ B กับเงื่อนไข Brand = แบรนด์ A **Then** เงื่อนไขเป็นเท็จ action ไม่ทำงาน และ run บันทึกว่า `conditions_not_met` พร้อมเงื่อนไขที่ไม่ผ่าน

#### FR-AUTO-013 · Condition: Platform

- **ที่มา:** "Condition: Platform" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** condition `Platform`: แพลตฟอร์ม/บัญชีของเหตุการณ์หรือปลายทาง ประเมินแบบ deterministic และบันทึกผลการประเมินแต่ละเงื่อนไขใน `automation_runs`
- **Acceptance criteria:**
  1. **Given** automation มีเงื่อนไข Platform **When** เหตุการณ์ Post Failed บน X กับเงื่อนไข Platform ∈ {Facebook, Instagram} **Then** เงื่อนไขเป็นเท็จ action ไม่ทำงาน และ run บันทึกว่า `conditions_not_met` พร้อมเงื่อนไขที่ไม่ผ่าน

#### FR-AUTO-014 · Condition: Category

- **ที่มา:** "Condition: Category" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** condition `Category`: หมวดหมู่ของบทความ (เช่น primary tag ของ Ghost) ประเมินแบบ deterministic และบันทึกผลการประเมินแต่ละเงื่อนไขใน `automation_runs`
- **Acceptance criteria:**
  1. **Given** automation มีเงื่อนไข Category **When** บทความหมวด `สุขภาพ` กับเงื่อนไข Category = TCAS **Then** เงื่อนไขเป็นเท็จ action ไม่ทำงาน และ run บันทึกว่า `conditions_not_met` พร้อมเงื่อนไขที่ไม่ผ่าน

#### FR-AUTO-015 · Condition: Tag

- **ที่มา:** "Condition: Tag" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** condition `Tag`: แท็กของบทความ/โพสต์/สื่อ (มี/ไม่มี แท็กที่ระบุ) ประเมินแบบ deterministic และบันทึกผลการประเมินแต่ละเงื่อนไขใน `automation_runs`
- **Acceptance criteria:**
  1. **Given** automation มีเงื่อนไข Tag **When** บทความไม่มีแท็ก `#social` กับเงื่อนไข Tag contains `#social` **Then** เงื่อนไขเป็นเท็จ action ไม่ทำงาน และ run บันทึกว่า `conditions_not_met` พร้อมเงื่อนไขที่ไม่ผ่าน

#### FR-AUTO-016 · Condition: Keyword

- **ที่มา:** "Condition: Keyword" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** condition `Keyword`: คำในชื่อเรื่อง/เนื้อหา/แคปชัน (รองรับภาษาไทย ไม่สนตัวพิมพ์) ประเมินแบบ deterministic และบันทึกผลการประเมินแต่ละเงื่อนไขใน `automation_runs`
- **Acceptance criteria:**
  1. **Given** automation มีเงื่อนไข Keyword **When** บทความชื่อ `ประกาศผล` กับเงื่อนไข Keyword `รับสมัคร` **Then** เงื่อนไขเป็นเท็จ action ไม่ทำงาน และ run บันทึกว่า `conditions_not_met` พร้อมเงื่อนไขที่ไม่ผ่าน

#### FR-AUTO-017 · Condition: Date

- **ที่มา:** "Condition: Date" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** condition `Date`: วันที่ (วันในสัปดาห์ ช่วงวันที่ ก่อน/หลังวันที่) ตาม timezone ของแบรนด์ ประเมินแบบ deterministic และบันทึกผลการประเมินแต่ละเงื่อนไขใน `automation_runs`
- **Acceptance criteria:**
  1. **Given** automation มีเงื่อนไข Date **When** เหตุการณ์วันเสาร์กับเงื่อนไข Date = จันทร์-ศุกร์ **Then** เงื่อนไขเป็นเท็จ action ไม่ทำงาน และ run บันทึกว่า `conditions_not_met` พร้อมเงื่อนไขที่ไม่ผ่าน

#### FR-AUTO-018 · Condition: Time

- **ที่มา:** "Condition: Time" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** condition `Time`: ช่วงเวลาในวัน ตาม timezone ของแบรนด์ ประเมินแบบ deterministic และบันทึกผลการประเมินแต่ละเงื่อนไขใน `automation_runs`
- **Acceptance criteria:**
  1. **Given** automation มีเงื่อนไข Time **When** เหตุการณ์ 23:30 กับเงื่อนไข Time 08:00-20:00 **Then** เงื่อนไขเป็นเท็จ action ไม่ทำงาน และ run บันทึกว่า `conditions_not_met` พร้อมเงื่อนไขที่ไม่ผ่าน

#### FR-AUTO-019 · Condition: Approval Status

- **ที่มา:** "Condition: Approval Status" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** condition `Approval Status`: สถานะการอนุมัติของโพสต์ที่เกี่ยวข้อง ประเมินแบบ deterministic และบันทึกผลการประเมินแต่ละเงื่อนไขใน `automation_runs`
- **Acceptance criteria:**
  1. **Given** automation มีเงื่อนไข Approval Status **When** โพสต์ `PENDING_REVIEW` กับเงื่อนไข Approval Status = APPROVED **Then** เงื่อนไขเป็นเท็จ action ไม่ทำงาน และ run บันทึกว่า `conditions_not_met` พร้อมเงื่อนไขที่ไม่ผ่าน

#### FR-AUTO-020 · Condition: Content Status

- **ที่มา:** "Condition: Content Status" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** condition `Content Status`: สถานะ content/โพสต์ (14 สถานะ) หรือสถานะบทความใน CMS ประเมินแบบ deterministic และบันทึกผลการประเมินแต่ละเงื่อนไขใน `automation_runs`
- **Acceptance criteria:**
  1. **Given** automation มีเงื่อนไข Content Status **When** โพสต์ `CANCELLED` กับเงื่อนไข Content Status ∈ {SCHEDULED} **Then** เงื่อนไขเป็นเท็จ action ไม่ทำงาน และ run บันทึกว่า `conditions_not_met` พร้อมเงื่อนไขที่ไม่ผ่าน

#### FR-AUTO-021 · Condition: Media Availability

- **ที่มา:** "Condition: Media Availability" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** condition `Media Availability`: มีสื่อที่ใช้ได้ตาม spec ของปลายทางหรือไม่ (เช่น มี feature image ≥ 1080 px) ประเมินแบบ deterministic และบันทึกผลการประเมินแต่ละเงื่อนไขใน `automation_runs`
- **Acceptance criteria:**
  1. **Given** automation มีเงื่อนไข Media Availability **When** บทความไม่มี feature image กับเงื่อนไข Media Availability = has_image **Then** เงื่อนไขเป็นเท็จ action ไม่ทำงาน และ run บันทึกว่า `conditions_not_met` พร้อมเงื่อนไขที่ไม่ผ่าน

#### FR-AUTO-022 · Condition: Verification Status

- **ที่มา:** "Condition: Verification Status" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** condition `Verification Status`: สถานะ verify ของข้อมูล (เช่น TCAS `verified`) ประเมินแบบ deterministic และบันทึกผลการประเมินแต่ละเงื่อนไขใน `automation_runs`
- **Acceptance criteria:**
  1. **Given** automation มีเงื่อนไข Verification Status **When** รายการ TCAS `unverified` กับเงื่อนไข Verification Status = verified **Then** เงื่อนไขเป็นเท็จ action ไม่ทำงาน และ run บันทึกว่า `conditions_not_met` พร้อมเงื่อนไขที่ไม่ผ่าน

#### FR-AUTO-023 · Condition: Budget Remaining

- **ที่มา:** "Condition: Budget Remaining" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** condition `Budget Remaining`: งบคงเหลือของแบรนด์ (AI USD/เดือน หรือ API ที่คิดเงิน เช่น X/LINE) ประเมินแบบ deterministic และบันทึกผลการประเมินแต่ละเงื่อนไขใน `automation_runs`
- **Acceptance criteria:**
  1. **Given** automation มีเงื่อนไข Budget Remaining **When** งบ AI คงเหลือ 0 THB กับเงื่อนไข Budget Remaining > 0 **Then** เงื่อนไขเป็นเท็จ action ไม่ทำงาน และ run บันทึกว่า `conditions_not_met` พร้อมเงื่อนไขที่ไม่ผ่าน

#### FR-AUTO-024 · Action: Create Draft

- **ที่มา:** "Action: Create Draft" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** action `Create Draft`: สร้าง draft จาก template/ตัวแปรของเหตุการณ์ (ผู้สร้าง = system ของ automation) ทุก action ตรวจสิทธิ์ของ automation owner และ brand isolation ทำงานผ่าน outbox และมี idempotency key ต่อ (run, step)
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled และเงื่อนไขผ่าน: trigger Article Published ผ่านเงื่อนไข **When** action `Create Draft` ทำงาน **Then** มี draft ใหม่ผูกกับบทความ และเป็น idempotent (run ซ้ำไม่สร้างซ้ำ)

#### FR-AUTO-025 · Action: Generate Caption

- **ที่มา:** "Action: Generate Caption" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** action `Generate Caption`: เรียก AI สร้างแคปชันตาม brand voice ให้ draft (ต้องมีงบและ provider) ทุก action ตรวจสิทธิ์ของ automation owner และ brand isolation ทำงานผ่าน outbox และมี idempotency key ต่อ (run, step)
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled และเงื่อนไขผ่าน: draft จาก action ก่อนหน้า **When** action `Generate Caption` ทำงาน **Then** แคปชันถูกเติมพร้อมป้าย AI-generated และ `ai_usage` บันทึกต้นทุน

#### FR-AUTO-026 · Action: Generate Media

- **ที่มา:** "Action: Generate Media" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** action `Generate Media`: เลือก/resize สื่อ หรือสร้างโปสเตอร์จาก template ทุก action ตรวจสิทธิ์ของ automation owner และ brand isolation ทำงานผ่าน outbox และมี idempotency key ต่อ (run, step)
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled และเงื่อนไขผ่าน: บทความมี feature image **When** action `Generate Media` ทำงาน **Then** ได้สื่อขนาดตาม preset ใน media library ของแบรนด์

#### FR-AUTO-027 · Action: Schedule Post

- **ที่มา:** "Action: Schedule Post" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** action `Schedule Post`: ตั้งเวลา (เวลาที่ระบุ/slot ถัดไป/offset จาก deadline) — ใช้ได้เฉพาะโพสต์ที่อนุมัติแล้วหรือแบรนด์ automatic approval ทุก action ตรวจสิทธิ์ของ automation owner และ brand isolation ทำงานผ่าน outbox และมี idempotency key ต่อ (run, step)
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled และเงื่อนไขผ่าน: draft ยังไม่อนุมัติในแบรนด์ manual **When** action `Schedule Post` ทำงาน **Then** action ไม่ตั้งเวลาและบันทึกว่า `requires_approval` (ไม่ข้าม approval)

#### FR-AUTO-028 · Action: Request Approval

- **ที่มา:** "Action: Request Approval" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** action `Request Approval`: ส่ง draft เข้า approval workflow ทุก action ตรวจสิทธิ์ของ automation owner และ brand isolation ทำงานผ่าน outbox และมี idempotency key ต่อ (run, step)
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled และเงื่อนไขผ่าน: draft ถูกสร้าง **When** action `Request Approval` ทำงาน **Then** สถานะ `PENDING_REVIEW` และ reviewer ได้รับแจ้ง

#### FR-AUTO-029 · Action: Send Notification

- **ที่มา:** "Action: Send Notification" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** action `Send Notification`: ส่งแจ้งเตือนถึงผู้ใช้/role (in-app, e-mail) ด้วยข้อความ template ทุก action ตรวจสิทธิ์ของ automation owner และ brand isolation ทำงานผ่าน outbox และมี idempotency key ต่อ (run, step)
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled และเงื่อนไขผ่าน: Post Failed **When** action `Send Notification` ทำงาน **Then** ผู้รับที่มีสิทธิ์ในแบรนด์ได้รับแจ้งเตือน (ผู้ไม่มีสิทธิ์แบรนด์ไม่ได้รับ)

#### FR-AUTO-030 · Action: Cancel Post

- **ที่มา:** "Action: Cancel Post" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** action `Cancel Post`: ยกเลิกโพสต์ที่ยังไม่เผยแพร่ตามตัวกรอง (เช่น ทุกโพสต์ของบทความนี้) ทุก action ตรวจสิทธิ์ของ automation owner และ brand isolation ทำงานผ่าน outbox และมี idempotency key ต่อ (run, step)
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled และเงื่อนไขผ่าน: Article Unpublished **When** action `Cancel Post` ทำงาน **Then** โพสต์ที่ยังไม่เผยแพร่ของบทความนั้นเป็น `CANCELLED`

#### FR-AUTO-031 · Action: Update Post

- **ที่มา:** "Action: Update Post" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** action `Update Post`: แก้ไขโพสต์ที่ยังไม่เผยแพร่ (สร้างเวอร์ชันใหม่และ invalidate การอนุมัติตาม policy) ทุก action ตรวจสิทธิ์ของ automation owner และ brand isolation ทำงานผ่าน outbox และมี idempotency key ต่อ (run, step)
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled และเงื่อนไขผ่าน: Article Updated **When** action `Update Post` ทำงาน **Then** โพสต์ได้เวอร์ชันใหม่และกลับไป `PENDING_REVIEW`

#### FR-AUTO-032 · Action: Create Reminder

- **ที่มา:** "Action: Create Reminder" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** action `Create Reminder`: สร้างโพสต์เตือนตาม offset จาก deadline (ใช้กลไก FR-TCAS) ทุก action ตรวจสิทธิ์ของ automation owner และ brand isolation ทำงานผ่าน outbox และมี idempotency key ต่อ (run, step)
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled และเงื่อนไขผ่าน: Deadline Approaching / รายการ TCAS ใหม่ **When** action `Create Reminder` ทำงาน **Then** ได้ reminder ที่ไม่ซ้ำตาม unique key

#### FR-AUTO-033 · Action: Update Google Sheets

- **ที่มา:** "Action: Update Google Sheets" · **Priority:** Later · **Phase:** 4-5
- **สถานะ:** ⏳ Planned (Phase 4-5)
- **รายละเอียด:** action `Update Google Sheets`: เขียนสถานะ/ลิงก์กลับไปยังแถวใน Google Sheets ที่เชื่อมไว้ ทุก action ตรวจสิทธิ์ของ automation owner และ brand isolation ทำงานผ่าน outbox และมี idempotency key ต่อ (run, step)
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled และเงื่อนไขผ่าน: Post Published **When** action `Update Google Sheets` ทำงาน **Then** แถวที่ตรงกันได้ permalink และสถานะ ภายในโควตาของ Google API

#### FR-AUTO-034 · Action: Call Webhook

- **ที่มา:** "Action: Call Webhook" · **Priority:** Later · **Phase:** 4-5
- **สถานะ:** ⏳ Planned (Phase 4-5)
- **รายละเอียด:** action `Call Webhook`: เรียก webhook ขาออก (HTTPS เท่านั้น, ลงลายเซ็น HMAC, timeout, retry, ป้องกัน SSRF) ทุก action ตรวจสิทธิ์ของ automation owner และ brand isolation ทำงานผ่าน outbox และมี idempotency key ต่อ (run, step)
- **Acceptance criteria:**
  1. **Given** automation ที่ enabled และเงื่อนไขผ่าน: Post Published **When** action `Call Webhook` ทำงาน **Then** ปลายทางได้รับ payload พร้อม header ลายเซ็น และ URL ไปยัง private IP ถูกปฏิเสธ

#### FR-AUTO-035 · Automation execution history

- **ที่มา:** "ต้องมี Automation Execution History" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** ทุกการทำงานบันทึกใน `automation_runs`: trigger event, เวลา, ผลการประเมินเงื่อนไข, ผลแต่ละ action (สำเร็จ/ข้าม/ล้มเหลว + เหตุผล), entity ที่สร้าง/แก้ (ลิงก์ได้), ระยะเวลา ดูได้ในหน้า Automation และ retry run ที่ล้มเหลวได้
- **Acceptance criteria:**
  1. **Given** automation ทำงาน 3 ครั้ง (สำเร็จ 2 ข้าม 1) **When** เปิด history **Then** เห็น 3 run พร้อมเหตุผลของ run ที่ข้าม และลิงก์ไปยัง draft ที่สร้าง

#### FR-AUTO-036 · Infinite loop prevention

- **ที่มา:** "ป้องกัน Infinite Loop" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** ทุกเหตุการณ์มี causation chain (`correlation_id`, depth) action ที่เกิดจาก automation ส่งต่อ chain; จำกัดความลึก (ค่าเริ่มต้น 3) และจำนวน run ต่อ automation ต่อช่วงเวลา (rate limit) automation ไม่ trigger ตัวเองจากผลของตัวเอง (เช่น Update Post → Article Updated ของ source เดียวกัน) ตรวจวงจรตอนบันทึก (static check) เมื่อทำได้
- **Acceptance criteria:**
  1. **Given** automation A: Post Published → Update Post ที่ทำให้เกิดเหตุการณ์ที่ trigger A อีก **When** เกิดเหตุการณ์แรก **Then** หยุดเมื่อถึงความลึกสูงสุด run สุดท้ายบันทึก `loop_detected` และ automation ถูก auto-pause พร้อมแจ้งเตือน

#### FR-AUTO-037 · Duplicate execution prevention

- **ที่มา:** "ป้องกัน Duplicate Execution" · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** dedupe ระดับ (automation_id, trigger event dedupe key) ด้วย unique constraint ใน `automation_runs`; เหตุการณ์ที่ส่งซ้ำ (webhook ซ้ำ, outbox redelivery, scheduler หลาย instance) ไม่ทำให้ action ทำงานซ้ำ และ action ภายนอกใช้ idempotency key
- **Acceptance criteria:**
  1. **Given** webhook `post.published` เดียวกันส่งมา 3 ครั้ง **When** automation ประมวลผล **Then** มี run เดียวที่ทำ action และอีก 2 ครั้งบันทึกเป็น duplicate (หรือถูกตัดทิ้งด้วย unique constraint)

<a id="fr-noti"></a>

### 4.16 FR-NOTI — Notifications (§6.9/§11/§12 (ข้ามโมดูล))

#### FR-NOTI-001 · Notification center and channels

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2) (อีเมลผ่าน outbox ✅ Phase 1 สำหรับ auth)
- **รายละเอียด:** ระบบแจ้งเตือนในแอป (กระดิ่ง + หน้า รายการ อ่าน/ยังไม่อ่าน) และอีเมล (ผ่าน outbox ที่เข้ารหัส) เก็บใน `notifications` ต่อผู้ใช้ ผู้รับต้องมีสิทธิ์ในแบรนด์ของเหตุการณ์
- **Acceptance criteria:**
  1. **Given** เหตุการณ์ของแบรนด์ A **When** ระบบสร้างแจ้งเตือน **Then** เฉพาะผู้ใช้ที่เข้าถึง แบรนด์ A ได้รับ และ editor ที่จำกัดเฉพาะ แบรนด์ B ไม่ได้รับ

#### FR-NOTI-002 · Pending approval notifications

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** MVP · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** แจ้ง reviewer ของแบรนด์เมื่อมีโพสต์รออนุมัติ และแจ้งผู้เขียนเมื่อถูกอนุมัติ/ขอแก้/ปฏิเสธ/ถอนการอนุมัติ
- **Acceptance criteria:**
  1. **Given** Content Creator ส่งโพสต์ให้ตรวจ **When** submit **Then** reviewer ทุกคนของแบรนด์ได้รับแจ้งภายใน 1 นาที

#### FR-NOTI-003 · Failed / UNKNOWN publishing alerts

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** MVP · **Phase:** 2-3
- **สถานะ:** ⏳ Planned (Phase 2-3)
- **รายละเอียด:** แจ้งผู้สร้างโพสต์และผู้มี `posts.publish` เมื่อ target เป็น `FAILED` หรือ `UNKNOWN` พร้อมเหตุผลภาษาไทยและลิงก์ไปหน้า Failed Posts
- **Acceptance criteria:**
  1. **Given** target IG เป็น `FAILED` **When** ระบบประมวลผล **Then** ผู้เกี่ยวข้องได้รับแจ้งพร้อมเหตุผลและปุ่ม retry

#### FR-NOTI-004 · Token expiring and account health alerts

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** แจ้งผู้มี `social_accounts.manage` เมื่อ token ใกล้หมดอายุ/ต้องเชื่อมใหม่ หรือ health ของบัญชีเป็น error
- **Acceptance criteria:**
  1. **Given** บัญชีเป็น `reauth_required` **When** health check **Then** ผู้ดูแลได้รับแจ้งพร้อมปุ่ม `เชื่อมต่อใหม่`

#### FR-NOTI-005 · Operational alerts (emergency stop, queue paused, source changed, budget)

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** Should · **Phase:** 2-5
- **สถานะ:** ⏳ Planned (Phase 2-5)
- **รายละเอียด:** แจ้ง owner/admin เมื่อมี emergency stop, คิวถูก pause นานเกินกำหนด, source บทความ/TCAS เปลี่ยนจนโพสต์ถูก pause, งบ AI/API ใกล้หมด (80%, 100%), automation ถูก auto-pause
- **Acceptance criteria:**
  1. **Given** มีการกด Emergency Stop **When** ระบบประมวลผล **Then** owner/admin ทุกคนได้รับแจ้งทั้ง in-app และอีเมล

#### FR-NOTI-006 · Notification preferences

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** Should · **Phase:** 2
- **สถานะ:** ⏳ Planned (Phase 2)
- **รายละเอียด:** ผู้ใช้เลือกช่องทาง (in-app, e-mail) ต่อประเภทแจ้งเตือน แจ้งเตือนด้านความปลอดภัยปิดไม่ได้
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ปิดอีเมลของ `pending approval` **When** มีโพสต์รออนุมัติ **Then** ได้รับเฉพาะ in-app
  2. **Given** ผู้ใช้พยายามปิดอีเมลแจ้งเปลี่ยนรหัสผ่าน **When** บันทึก **Then** ระบบไม่อนุญาต

#### FR-NOTI-007 · Daily digest

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** Later · **Phase:** 5
- **สถานะ:** ⏳ Planned (Phase 5)
- **รายละเอียด:** สรุปรายวัน (อีเมล) ของโพสต์ที่จะเผยแพร่วันนี้ รออนุมัติ และล้มเหลว ส่งตามเวลาที่ผู้ใช้เลือกใน timezone ของผู้ใช้
- **Acceptance criteria:**
  1. **Given** ผู้ใช้เปิด digest 08:00 **When** ถึง 08:00 เวลาไทย **Then** ได้อีเมลสรุปเฉพาะแบรนด์ที่มีสิทธิ์

<a id="fr-ui"></a>

### 4.17 FR-UI — UI/UX Requirements (§12)

#### FR-UI-001 · Responsive, accessible, themed Thai-first UI

- **ที่มา:** "Modern SaaS", "Clean", "Minimal", "Professional", "Light Mode", "Dark Mode", "Responsive", "Accessible", "รองรับภาษาไทยอย่างสมบูรณ์", "รองรับ Desktop, Tablet และ Mobile" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ⏳ Planned (Phase 1) — apps/web กำลังพัฒนา
- **รายละเอียด:** UI สไตล์ modern SaaS ที่ clean/minimal/professional รองรับ Light/Dark mode, responsive (mobile ≥ 360px, tablet, desktop), accessible ตาม WCAG 2.2 AA (NFR-A11Y) และภาษาไทยสมบูรณ์ (ฟอนต์ไทย, การตัดบรรทัด, ข้อความทั้งหมดผ่าน i18n) ภาษาอังกฤษเป็นภาษารอง
- **Acceptance criteria:**
  1. **Given** ผู้ใช้เปิดบนมือถือกว้าง 360px **When** ใช้ทุกเมนู **Then** ไม่มี horizontal scroll ของทั้งหน้าและทุก action ใช้งานได้
  2. **Given** ผู้ใช้สลับ Dark mode **When** ดูทุกหน้า **Then** contrast ผ่าน AA และค่าที่เลือกถูกจำไว้
  3. **Given** ผู้ใช้ตั้งภาษา `en` **When** เปิดหน้า **Then** ข้อความ UI เปลี่ยนเป็นภาษาอังกฤษ (ไม่มีข้อความไทย hard-code ค้าง)

#### FR-UI-002 · Dashboard widgets

- **ที่มา:** "Dashboard ต้องแสดง" · **Priority:** MVP · **Phase:** 1-6
- **สถานะ:** ⏳ Planned (Phase 1 layout · widget ข้อมูลจริงตาม Phase 2/3/6) — Phase 1 แสดงจำนวนแบรนด์/สมาชิก/สถานะ 2FA/กิจกรรมล่าสุด
- **รายละเอียด:** Dashboard แสดง: โพสต์วันนี้, โพสต์รออนุมัติ, โพสต์ที่ตั้งเวลาไว้, โพสต์ที่ล้มเหลว, โพสต์ถัดไป, ปฏิทินย่อ, Social Account Health, Token Expiration, Engagement Overview, API Usage และค่าใช้จ่าย — widget ที่ข้อมูลยังไม่มีใน phase ปัจจุบันแสดง empty state ที่บอก phase ไม่ใช่ตัวเลขปลอม
- **Acceptance criteria:**
  1. **Given** Phase 1 ยังไม่มีโมดูลโพสต์ **When** เปิด Dashboard **Then** widget โพสต์/ปฏิทิน/social/cost แสดง empty state ที่ระบุว่าจะมาใน Phase ใด ไม่มีตัวเลขจำลอง
  2. **Given** Phase 2 มีโพสต์ล้มเหลว 2 รายการ **When** เปิด Dashboard **Then** widget `โพสต์ที่ล้มเหลว` แสดง 2 พร้อมลิงก์

#### FR-UI-003 · Loading, empty, error and success states

- **ที่มา:** "ทุกหน้าต้องมี Loading State, Empty State, Error State และ Success Feedback" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ⏳ Planned (Phase 1) — apps/web กำลังพัฒนา (backend คืน error code + request id แล้ว ✅ `TestWriteErrorHidesInternalErrors`)
- **รายละเอียด:** ทุกหน้า/ทุก data view มี loading (skeleton), empty state (คำอธิบาย + action ถัดไป), error state (ข้อความภาษาไทยที่เข้าใจได้ + request id + ปุ่มลองใหม่ ไม่โชว์ stack trace) และ success feedback (toast/inline) ที่ประกาศผ่าน live region สำหรับ screen reader
- **Acceptance criteria:**
  1. **Given** API ตอบ 500 **When** ผู้ใช้เปิดหน้า Brands **Then** เห็นข้อความ error ภาษาไทย ปุ่มลองใหม่ และ request id ไม่มีรายละเอียดภายใน
  2. **Given** workspace ยังไม่มีแบรนด์ **When** เปิดหน้า Brands **Then** เห็น empty state พร้อมปุ่ม `สร้างแบรนด์` (ถ้ามีสิทธิ์)

#### FR-UI-004 · Main navigation (20 items)

- **ที่มา:** "Main Navigation" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ⏳ Planned (Phase 1) — apps/web กำลังพัฒนา
- **รายละเอียด:** เมนูหลักตามลำดับ: Dashboard, Create Post, Calendar, Queue, Drafts, Approvals, Published, Failed Posts, Media Library, Campaigns, Analytics, AI Assistant, Automation, Social Accounts, Brands, Team, Integrations, API & MCP, Activity Logs, Settings — แสดง/ซ่อนตาม permission ของผู้ใช้ และเมนูของ phase ที่ยังไม่พร้อมแสดง empty state ที่ระบุ phase (route ดู [USER_FLOWS.md §10](requirements/USER_FLOWS.md#10-screen-inventory))
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ role viewer **When** เปิด sidebar **Then** ไม่เห็นเมนู Team, API & MCP, Activity Logs (ไม่มี permission)
  2. **Given** owner **When** เปิดเมนู Analytics ใน Phase 1 **Then** เห็น empty state `จะพร้อมใน Phase 6`

#### FR-UI-005 · Brand colors as design tokens

- **ที่มา:** "Primary: #354FCC", "Secondary: #1B2138", "Background: #F8FAFC" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ⏳ Planned (Phase 1) — apps/web กำลังพัฒนา
- **รายละเอียด:** สีหลัก Primary `#354FCC`, Secondary `#1B2138`, Background `#F8FAFC` เป็น design token (CSS variables/Tailwind theme) ไม่ hard-code ในคอมโพเนนต์ เพื่อรองรับ dark mode และ white label ในอนาคต
- **Acceptance criteria:**
  1. **Given** ตรวจโค้ด apps/web **When** ค้นหาค่าสี hex ในคอมโพเนนต์ **Then** สีแบรนด์ถูกอ้างผ่าน token เท่านั้น และข้อความบน Primary ผ่าน contrast 4.5:1

<a id="fr-set"></a>

### 4.18 FR-SET — Settings (§12 เมนู Settings / §15)

#### FR-SET-001 · User profile settings

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) API · รหัสผ่าน/2FA มี test (`TestSessionsDeviceManagement`, `TestTwoFactorFlow`) · การแก้ชื่อ/ภาษา/timezone ยังไม่มี test เฉพาะ (gap) · ⏳ UI
- **รายละเอียด:** ผู้ใช้แก้ชื่อที่แสดง ภาษา (`th`/`en`) และ IANA timezone ของตัวเอง (`PATCH /api/v1/me`) เปลี่ยนรหัสผ่านและจัดการ 2FA ในหน้า Settings > Security
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ล็อกอินแล้ว **When** PATCH `/api/v1/me` ด้วย timezone `Asia/Tokyo` **Then** ค่าถูกบันทึกและเวลาใน UI แสดงตาม timezone ใหม่
  2. **Given** timezone ไม่ใช่ IANA ที่ถูกต้อง **When** บันทึก **Then** ได้ 422

#### FR-SET-002 · Workspace settings

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) API `PATCH /api/v1/workspaces/{id}` · ยังไม่มี test เฉพาะ (gap) · ⏳ UI
- **รายละเอียด:** ผู้มี `workspace.manage` แก้ชื่อ timezone ภาษา และสกุลเงิน (ISO 4217 เช่น `THB`) ของ workspace
- **Acceptance criteria:**
  1. **Given** owner **When** แก้ currency เป็น `thb` **Then** ได้ 422 (ต้องเป็นตัวพิมพ์ใหญ่ 3 ตัว)
  2. **Given** viewer **When** แก้ชื่อ workspace **Then** ได้ 403

#### FR-SET-003 · Integration and platform app settings

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** MVP · **Phase:** 3-4
- **สถานะ:** ⏳ Planned (Phase 3-4)
- **รายละเอียด:** หน้าตั้งค่า integration (Ghost/WordPress/Sheets/webhooks) และ platform app credentials (FR-SOC-036) ต่อ workspace ภายใต้ `integrations.manage`/`settings.manage` secret แสดงแบบ masked และ rotate ได้
- **Acceptance criteria:**
  1. **Given** บันทึก Ghost Admin API key แล้ว **When** เปิดหน้าตั้งค่าอีกครั้ง **Then** เห็นเฉพาะ 4 ตัวท้าย และกด rotate ได้

#### FR-SET-004 · Feature flags and plan (SaaS-ready)

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** Later · **Phase:** 1 / 8
- **สถานะ:** ✅ Implemented (Phase 1) คอลัมน์ในฐานข้อมูล · ⏳ Planned (Phase 8) UI และการบังคับใช้
- **รายละเอียด:** อ่าน/แก้ `workspaces.feature_flags` และ `plan_code` (super admin/ระบบเท่านั้นในอนาคต) เพื่อเปิด/ปิดฟีเจอร์ต่อ workspace เช่น provider ที่ยังทดลอง
- **Acceptance criteria:**
  1. **Given** feature flag `provider_x = false` **When** ผู้ใช้เปิดหน้าเชื่อมบัญชี **Then** ไม่เห็นตัวเลือก X

#### FR-SET-005 · Instance system settings

- **ที่มา:** เพิ่มโดยทีม (ไม่มี bullet ตรงใน MASTER_PROMPT) · **Priority:** Later · **Phase:** 7
- **สถานะ:** ⏳ Planned (Phase 7) (ตาราง `system_settings` ✅ มีแล้ว)
- **รายละเอียด:** ค่าตั้งระดับ instance ใน `system_settings` (เช่น ประกาศระบบ, ค่า default retention) แก้ได้เฉพาะ super admin บันทึก audit
- **Acceptance criteria:**
  1. **Given** ผู้ใช้ที่ไม่ใช่ super admin **When** เรียก API แก้ system settings **Then** ได้ 403/404

## 5. Coverage Self-check: MASTER_PROMPT §6.1-§11 → FR

ตารางนี้สร้างจากการไล่ทุก bullet (และขั้นตอนที่เป็นตัวเลขใน §8, คำสั่งตัวอย่างใน §10) ของ MASTER_PROMPT ตั้งแต่ §6.1 ถึง §11 แล้ว map กับรหัส FR — ไม่มี bullet ใดที่ไม่มี FR รองรับ (bullet ที่ซ้ำความหมายกันถูก map ไป FR เดียวกัน) ประโยคกำกับที่ไม่ใช่ bullet (เช่น "ห้ามสมมติว่า API รองรับทุกฟังก์ชัน") ถูก map ไว้ในส่วน 5.2

### 5.1 Bullet → FR

| Section | จำนวน bullet | bullet ที่ไม่มี FR |
| - | -: | -: |
| §7 AI Content Management | 28 | 0 |
| §8 CMS Integration | 22 | 0 |
| §9 TCAS Automation (โมดูลเสริม) | 19 | 0 |
| §10 MCP Server for ChatGPT | 61 | 0 |
| §11 Automation Rule Engine | 33 | 0 |
| §6.1 Authentication & Authorization | 20 | 0 |
| §6.2 Workspace & Brand Management | 11 | 0 |
| §6.3 Social Media Integration | 30 | 0 |
| §6.4 Post Composer | 34 | 0 |
| §6.5 Content Calendar | 16 | 0 |
| §6.6 Smart Scheduling Engine | 24 | 0 |
| §6.7 Publishing Engine | 29 | 0 |
| §6.8 Media Library | 27 | 0 |
| §6.9 Approval Workflow | 12 | 0 |
| §6.10 Analytics Dashboard | 32 | 0 |
| **รวม** | **398** | **0** |

#### §7 AI Content Management

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| Generate Caption | FR-AI-002 |
| Rewrite Caption | FR-AI-003 |
| Shorten Caption | FR-AI-004 |
| Expand Caption | FR-AI-005 |
| Generate Hashtags | FR-AI-006 |
| Generate CTA | FR-AI-007 |
| Generate First Comment | FR-AI-008 |
| Generate Image Prompt | FR-AI-009 |
| Generate Poster | FR-AI-010 |
| Generate Reel Script | FR-AI-011 |
| Generate Content Calendar | FR-AI-012 |
| Repurpose Article | FR-AI-013 |
| Analyze Content Performance | FR-AI-014 |
| Suggest Posting Time | FR-AI-015 |
| Detect Duplicate Content | FR-AI-016 |
| Detect Expired Content | FR-AI-017 |
| Brand Voice Customization | FR-AI-018 |
| AI Cost Tracking | FR-AI-019 |
| System Prompt | FR-AI-020 |
| Tone of Voice | FR-AI-021 |
| Target Audience | FR-AI-022 |
| Forbidden Words | FR-AI-023 |
| Hashtag Rules | FR-AI-024 |
| CTA Rules | FR-AI-025 |
| Logo Rules | FR-AI-026 |
| Content Guidelines | FR-AI-027 |
| AI Model | FR-AI-028 |
| Monthly AI Budget | FR-AI-029 |

#### §8 CMS Integration

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| Ghost Admin API | FR-CMS-001 |
| WordPress REST API | FR-CMS-002 |
| Custom CMS API | FR-CMS-003 |
| RSS Feed | FR-CMS-004 |
| Webhook | FR-CMS-005 |
| Google Sheets | FR-CMS-006 |
| Manual URL Import | FR-CMS-007 |
| ขั้นที่ 1: รับ Webhook | FR-CMS-008 |
| ขั้นที่ 2: ตรวจสอบ Brand | FR-CMS-009 |
| ขั้นที่ 3: ดึงรายละเอียดบทความ | FR-CMS-010 |
| ขั้นที่ 4: ตรวจสอบบทความซ้ำ | FR-CMS-011 |
| ขั้นที่ 5: ตรวจสอบวันหมดอายุ | FR-CMS-012 |
| ขั้นที่ 6: สร้าง Caption แยกแต่ละ Platform | FR-CMS-013 |
| ขั้นที่ 7: สร้างหรือเลือก Media | FR-CMS-014 |
| ขั้นที่ 8: สร้าง Draft | FR-CMS-015 |
| ขั้นที่ 9: ส่งเข้าสู่ Approval Workflow | FR-CMS-016 |
| ขั้นที่ 10: เลือกเวลาที่เหมาะสม | FR-CMS-017 |
| ขั้นที่ 11: สร้าง Scheduled Post | FR-CMS-018 |
| ขั้นที่ 12: เผยแพร่เมื่อถึงเวลา | FR-CMS-019 |
| ขั้นที่ 13: บันทึก Post ID และ URL | FR-CMS-020 |
| ขั้นที่ 14: อัปเดตสถานะกลับไปยัง CMS | FR-CMS-021 |
| ขั้นที่ 15: เก็บ Analytics | FR-CMS-022 |

#### §9 TCAS Automation (โมดูลเสริม)

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| University | FR-TCAS-001 |
| Faculty | FR-TCAS-001 |
| Program | FR-TCAS-001 |
| TCAS Year | FR-TCAS-001 |
| TCAS Round | FR-TCAS-001 |
| Application Start Date | FR-TCAS-001 |
| Application End Date | FR-TCAS-001 |
| Application End Time | FR-TCAS-001 |
| Announcement URL | FR-TCAS-001 |
| Article URL | FR-TCAS-001 |
| Verification Status | FR-TCAS-001 |
| Source Updated At | FR-TCAS-001 |
| วันที่เผยแพร่บทความ | FR-TCAS-004 |
| ก่อนเปิดรับสมัคร 3 วัน | FR-TCAS-005 |
| วันเปิดรับสมัคร | FR-TCAS-006 |
| ก่อนปิดรับสมัคร 7 วัน | FR-TCAS-007 |
| ก่อนปิดรับสมัคร 3 วัน | FR-TCAS-008 |
| ก่อนปิดรับสมัคร 1 วัน | FR-TCAS-009 |
| วันสุดท้ายของการสมัคร | FR-TCAS-010 |

#### §10 MCP Server for ChatGPT

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| list_workspaces | FR-MCP-003 |
| list_brands | FR-MCP-004 |
| get_brand | FR-MCP-005 |
| list_social_accounts | FR-MCP-006 |
| get_account_status | FR-MCP-007 |
| list_posts | FR-MCP-008 |
| get_post | FR-MCP-009 |
| create_draft | FR-MCP-010 |
| update_draft | FR-MCP-011 |
| duplicate_post | FR-MCP-012 |
| preview_post | FR-MCP-013 |
| schedule_post | FR-MCP-014 |
| reschedule_post | FR-MCP-015 |
| cancel_post | FR-MCP-016 |
| publish_post | FR-MCP-017 |
| retry_failed_post | FR-MCP-018 |
| get_calendar | FR-MCP-019 |
| get_queue | FR-MCP-020 |
| get_available_slots | FR-MCP-021 |
| get_next_available_slot | FR-MCP-022 |
| pause_queue | FR-MCP-023 |
| resume_queue | FR-MCP-024 |
| list_media | FR-MCP-025 |
| upload_media | FR-MCP-026 |
| get_media | FR-MCP-027 |
| validate_media | FR-MCP-028 |
| list_pending_approvals | FR-MCP-029 |
| submit_for_approval | FR-MCP-030 |
| approve_post | FR-MCP-031 |
| reject_post | FR-MCP-032 |
| request_changes | FR-MCP-033 |
| get_post_analytics | FR-MCP-034 |
| get_account_analytics | FR-MCP-035 |
| get_brand_analytics | FR-MCP-036 |
| get_top_posts | FR-MCP-037 |
| get_best_posting_times | FR-MCP-038 |
| get_performance_report | FR-MCP-039 |
| get_api_costs | FR-MCP-040 |
| create_automation | FR-MCP-041 |
| list_automations | FR-MCP-042 |
| update_automation | FR-MCP-043 |
| pause_automation | FR-MCP-044 |
| import_article | FR-MCP-045 |
| generate_social_posts | FR-MCP-046 |
| Input Schema | FR-MCP-048 |
| Output Schema | FR-MCP-049 |
| Validation | FR-MCP-050 |
| Authentication | FR-MCP-051 |
| Authorization | FR-MCP-052 |
| Brand Isolation | FR-MCP-053 |
| Error Handling | FR-MCP-054 |
| Audit Log | FR-MCP-055 |
| Idempotency สำหรับคำสั่งที่เปลี่ยนข้อมูล | FR-MCP-056 |
| Dry Run สำหรับคำสั่งสำคัญ | FR-MCP-057 |
| ดูโพสต์ที่ตั้งเวลาไว้วันนี้ | FR-MCP-060 |
| สร้างโพสต์จากบทความนี้ลง Facebook และ Instagram | FR-MCP-061 |
| ตั้งเวลาโพสต์พรุ่งนี้เวลา 09:00 น. | FR-MCP-062 |
| หาเวลาว่างสำหรับโพสต์อีก 5 เรื่อง | FR-MCP-063 |
| หยุดโพสต์ของ แบรนด์ A ทั้งหมดชั่วคราว | FR-MCP-064 |
| สรุป Engagement ย้อนหลัง 7 วัน | FR-MCP-065 |
| สร้างโพสต์เตือนก่อนหมดเขตรับสมัคร 3 วัน | FR-MCP-066 |

#### §11 Automation Rule Engine

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| Trigger: Article Published | FR-AUTO-002 |
| Trigger: Article Updated | FR-AUTO-003 |
| Trigger: Article Unpublished | FR-AUTO-004 |
| Trigger: Webhook Received | FR-AUTO-005 |
| Trigger: Scheduled Time | FR-AUTO-006 |
| Trigger: Deadline Approaching | FR-AUTO-007 |
| Trigger: Post Published | FR-AUTO-008 |
| Trigger: Post Failed | FR-AUTO-009 |
| Trigger: Token Expiring | FR-AUTO-010 |
| Trigger: Engagement Threshold | FR-AUTO-011 |
| Condition: Brand | FR-AUTO-012 |
| Condition: Platform | FR-AUTO-013 |
| Condition: Category | FR-AUTO-014 |
| Condition: Tag | FR-AUTO-015 |
| Condition: Keyword | FR-AUTO-016 |
| Condition: Date | FR-AUTO-017 |
| Condition: Time | FR-AUTO-018 |
| Condition: Approval Status | FR-AUTO-019 |
| Condition: Content Status | FR-AUTO-020 |
| Condition: Media Availability | FR-AUTO-021 |
| Condition: Verification Status | FR-AUTO-022 |
| Condition: Budget Remaining | FR-AUTO-023 |
| Action: Create Draft | FR-AUTO-024 |
| Action: Generate Caption | FR-AUTO-025 |
| Action: Generate Media | FR-AUTO-026 |
| Action: Schedule Post | FR-AUTO-027 |
| Action: Request Approval | FR-AUTO-028 |
| Action: Send Notification | FR-AUTO-029 |
| Action: Cancel Post | FR-AUTO-030 |
| Action: Update Post | FR-AUTO-031 |
| Action: Create Reminder | FR-AUTO-032 |
| Action: Update Google Sheets | FR-AUTO-033 |
| Action: Call Webhook | FR-AUTO-034 |

#### §6.1 Authentication & Authorization

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| Email และ Password | FR-AUTH-001 |
| Google OAuth | FR-AUTH-002 |
| Two-Factor Authentication | FR-AUTH-003 |
| Session Management | FR-AUTH-004 |
| Password Reset | FR-AUTH-005 |
| Device Management | FR-AUTH-006 |
| Role-Based Access Control | FR-AUTH-007 |
| API Key Management | FR-AUTH-009 |
| OAuth 2.0 | FR-AUTH-011 |
| Audit Logs | FR-AUTH-010 |
| Super Admin | FR-AUTH-015 |
| Owner | FR-AUTH-016 |
| Admin | FR-AUTH-017 |
| Manager | FR-AUTH-018 |
| Editor | FR-AUTH-019 |
| Content Creator | FR-AUTH-020 |
| Reviewer | FR-AUTH-021 |
| Analyst | FR-AUTH-022 |
| Viewer | FR-AUTH-023 |
| AI Agent | FR-AUTH-024 |

#### §6.2 Workspace & Brand Management

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| Multiple Workspaces | FR-WS-001 |
| Multiple Brands | FR-WS-002 |
| Multiple Websites | FR-WS-003 |
| Multiple Social Accounts | FR-WS-004 |
| Team Management | FR-WS-005 |
| Brand-specific Settings | FR-WS-006 |
| Brand-specific AI Instructions | FR-WS-007 |
| Brand Guidelines | FR-WS-008 |
| Brand Assets | FR-WS-009 |
| Brand-specific Publishing Rules | FR-WS-010 |
| Brand-specific Approval Workflow | FR-WS-011 |

#### §6.3 Social Media Integration

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| Facebook Pages | FR-SOC-001 |
| Instagram Business / Creator | FR-SOC-002 |
| Threads | FR-SOC-003 |
| X (Twitter) | FR-SOC-004 |
| TikTok | FR-SOC-005 |
| YouTube | FR-SOC-006 |
| YouTube Shorts | FR-SOC-007 |
| LinkedIn | FR-SOC-008 |
| Pinterest | FR-SOC-009 |
| LINE Official Account | FR-SOC-010 |
| Google Business Profile | FR-SOC-011 |
| Bluesky | FR-SOC-012 |
| Mastodon | FR-SOC-013 |
| OAuth Connection | FR-SOC-014 |
| Token Refresh | FR-SOC-015 |
| Token Expiration | FR-SOC-016 |
| Account Validation | FR-SOC-017 |
| Text Publishing | FR-SOC-023 |
| Image Publishing | FR-SOC-024 |
| Video Publishing | FR-SOC-025 |
| Carousel Publishing | FR-SOC-026 |
| Reels Publishing | FR-SOC-027 |
| Stories Publishing | FR-SOC-028 |
| First Comment | FR-SOC-029 |
| Analytics | FR-SOC-030 |
| Post Deletion | FR-SOC-031 |
| Post Editing | FR-SOC-032 |
| Rate Limits | FR-SOC-033 |
| API Pricing | FR-SOC-034 |
| App Review Requirements | FR-SOC-035 |

#### §6.4 Post Composer

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| เลือกหลาย Social Accounts | FR-CMP-001 |
| เขียนแคปชันกลาง | FR-CMP-002 |
| แยกแคปชันรายแพลตฟอร์ม | FR-CMP-003 |
| Character Counter | FR-CMP-004 |
| Emoji Picker | FR-CMP-005 |
| Hashtag Manager | FR-CMP-006 |
| Mention เมื่อ API รองรับ | FR-CMP-007 |
| URL Preview | FR-CMP-008 |
| UTM Builder | FR-CMP-009 |
| Image Upload | FR-CMP-010 |
| Video Upload | FR-CMP-011 |
| Multiple Images | FR-CMP-012 |
| Carousel | FR-CMP-013 |
| Reels | FR-CMP-014 |
| Stories | FR-CMP-015 |
| First Comment | FR-CMP-016 |
| Alt Text | FR-CMP-017 |
| Auto Save | FR-CMP-018 |
| Draft | FR-CMP-019 |
| Duplicate Post | FR-CMP-020 |
| Post Version History | FR-CMP-021 |
| Content Templates | FR-CMP-022 |
| Live Preview | FR-CMP-023 |
| Mobile Preview | FR-CMP-024 |
| Desktop Preview | FR-CMP-025 |
| AI Caption Generator | FR-CMP-026 |
| Publish Now | FR-CMP-027 |
| Schedule Post | FR-CMP-028 |
| Add to Queue | FR-CMP-029 |
| Add to Next Available Slot | FR-CMP-030 |
| Save Draft | FR-CMP-031 |
| Submit for Approval | FR-CMP-032 |
| Recurring Post | FR-CMP-033 |
| Schedule Multiple Dates | FR-CMP-034 |

#### §6.5 Content Calendar

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| Monthly View | FR-CAL-001 |
| Weekly View | FR-CAL-002 |
| Daily View | FR-CAL-003 |
| List View | FR-CAL-004 |
| Queue View | FR-CAL-005 |
| Drag and Drop | FR-CAL-006 |
| Reschedule | FR-CAL-007 |
| Duplicate | FR-CAL-008 |
| Bulk Schedule | FR-CAL-009 |
| Bulk Cancel | FR-CAL-010 |
| Filter by Brand | FR-CAL-011 |
| Filter by Platform | FR-CAL-012 |
| Filter by Status | FR-CAL-013 |
| Filter by Campaign | FR-CAL-014 |
| Color Coding | FR-CAL-015 |
| Calendar Search | FR-CAL-016 |

#### §6.6 Smart Scheduling Engine

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| Custom Posting Schedule | FR-SCH-001 |
| Best Time to Post | FR-SCH-002 |
| Auto Scheduling | FR-SCH-003 |
| Minimum Post Interval | FR-SCH-004 |
| Daily Post Limit | FR-SCH-005 |
| Blackout Period | FR-SCH-006 |
| Holiday Settings | FR-SCH-007 |
| Priority Queue | FR-SCH-008 |
| Recurring Schedule | FR-SCH-009 |
| Campaign Schedule | FR-SCH-010 |
| Deadline-based Schedule | FR-SCH-011 |
| Queue Shuffle | FR-SCH-012 |
| Pause Queue | FR-SCH-013 |
| Resume Queue | FR-SCH-014 |
| Emergency Stop | FR-SCH-015 |
| เว้นระยะห่างโพสต์อย่างน้อย 2 ชั่วโมงต่อบัญชี | FR-SCH-017 |
| ตั้งเวลา Reels ล่วงหน้าอย่างน้อย 45 นาที | FR-SCH-018 |
| ตรวจสอบโพสต์ซ้ำ | FR-SCH-019 |
| ตรวจสอบวันหมดอายุของเนื้อหา | FR-SCH-020 |
| ห้ามเผยแพร่ข่าวรับสมัครที่พ้นกำหนดแล้ว | FR-SCH-021 |
| รองรับการหยุดเฉพาะ Social Media | FR-SCH-022 |
| รองรับการหยุดเฉพาะ Reel | FR-SCH-023 |
| รองรับการหยุดเฉพาะโปสเตอร์ | FR-SCH-024 |
| รองรับการยกเลิกโพสต์ทั้งหมดของบทความเดียวกัน | FR-SCH-025 |

#### §6.7 Publishing Engine

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| Persistent Queue | FR-PUB-001 |
| Distributed Lock | FR-PUB-002 |
| Idempotency Key | FR-PUB-003 |
| Transactional Outbox | FR-PUB-004 |
| Retry with Exponential Backoff | FR-PUB-005 |
| Dead Letter Queue | FR-PUB-006 |
| Rate Limit Handling | FR-PUB-007 |
| Token Refresh | FR-PUB-008 |
| Timeout Handling | FR-PUB-009 |
| Partial Success | FR-PUB-010 |
| Job Recovery | FR-PUB-012 |
| Worker Health Check | FR-PUB-013 |
| Publishing History | FR-PUB-014 |
| Manual Retry | FR-PUB-015 |
| Reconciliation | FR-PUB-016 |
| DRAFT | FR-PUB-018 |
| PENDING_REVIEW | FR-PUB-019 |
| APPROVED | FR-PUB-020 |
| REJECTED | FR-PUB-021 |
| SCHEDULED | FR-PUB-022 |
| QUEUED | FR-PUB-023 |
| PROCESSING | FR-PUB-024 |
| PUBLISHED | FR-PUB-025 |
| PARTIALLY_PUBLISHED | FR-PUB-026 |
| FAILED | FR-PUB-027 |
| UNKNOWN | FR-PUB-028 |
| CANCELLED | FR-PUB-029 |
| EXPIRED | FR-PUB-030 |
| PAUSED | FR-PUB-031 |

#### §6.8 Media Library

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| AWS S3 | FR-MED-001 |
| S3 Compatible Storage | FR-MED-002 |
| Cloudflare R2 | FR-MED-003 |
| Local Storage สำหรับ Development | FR-MED-004 |
| Folder Management | FR-MED-005 |
| Tags | FR-MED-006 |
| Search | FR-MED-007 |
| Image Preview | FR-MED-008 |
| Video Preview | FR-MED-009 |
| Thumbnail Generation | FR-MED-010 |
| Image Compression | FR-MED-011 |
| Image Resize | FR-MED-012 |
| Video Transcoding | FR-MED-013 |
| Duplicate Detection | FR-MED-015 |
| Metadata | FR-MED-016 |
| Media Usage History | FR-MED-017 |
| Brand-specific Media Library | FR-MED-018 |
| 1080 × 1350 | FR-MED-019 |
| 1080 × 1080 | FR-MED-020 |
| 1080 × 1920 | FR-MED-021 |
| 1600 × 900 | FR-MED-022 |
| Custom Resolution | FR-MED-023 |
| posters/YYYY-MM/ | FR-MED-024 |
| reels/YYYY-MM/ | FR-MED-024 |
| images/YYYY-MM/ | FR-MED-024 |
| videos/YYYY-MM/ | FR-MED-024 |
| thumbnails/YYYY-MM/ | FR-MED-024 |

#### §6.9 Approval Workflow

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| Manual Approval | FR-APR-001 |
| Automatic Approval | FR-APR-002 |
| Multi-level Approval | FR-APR-003 |
| Risk-based Approval | FR-APR-004 |
| Approval by Brand | FR-APR-005 |
| Approval by Platform | FR-APR-006 |
| Approval via ChatGPT | FR-APR-007 |
| Approval History | FR-APR-008 |
| Approval Comments | FR-APR-009 |
| Request Changes | FR-APR-010 |
| Reject | FR-APR-011 |
| Revoke Approval | FR-APR-012 |

#### §6.10 Analytics Dashboard

| Bullet ใน MASTER_PROMPT | FR |
| - | - |
| Total Posts | FR-ANL-001 |
| Reach | FR-ANL-002 |
| Impressions | FR-ANL-003 |
| Engagement | FR-ANL-004 |
| Engagement Rate | FR-ANL-005 |
| Likes | FR-ANL-006 |
| Comments | FR-ANL-007 |
| Shares | FR-ANL-008 |
| Saves | FR-ANL-009 |
| Link Clicks | FR-ANL-010 |
| Video Views | FR-ANL-011 |
| Watch Time | FR-ANL-012 |
| Followers | FR-ANL-013 |
| Follower Growth | FR-ANL-014 |
| Best Performing Posts | FR-ANL-015 |
| Best Posting Time | FR-ANL-016 |
| Platform Comparison | FR-ANL-017 |
| Brand Comparison | FR-ANL-018 |
| Campaign Performance | FR-ANL-019 |
| Content Performance | FR-ANL-020 |
| API Usage | FR-ANL-021 |
| API Cost | FR-ANL-022 |
| Today | FR-ANL-023 |
| Yesterday | FR-ANL-023 |
| Last 7 Days | FR-ANL-023 |
| Last 28 Days | FR-ANL-023 |
| Last 30 Days | FR-ANL-023 |
| Last 90 Days | FR-ANL-023 |
| Custom Date Range | FR-ANL-023 |
| CSV | FR-ANL-024 |
| Excel | FR-ANL-024 |
| PDF | FR-ANL-024 |

### 5.2 ประโยคกำกับ (ไม่ใช่ bullet) → FR

| ประโยคใน MASTER_PROMPT | FR |
| - | - |
| สามารถกำหนด Custom Role และ Permission ได้ | FR-AUTH-008 |
| ทุกข้อมูลต้องแยกตาม Workspace และ Brand | FR-WS-012 |
| ห้ามนำ Content ของ แบรนด์ B ไปเผยแพร่ใน Social Media ของ แบรนด์ A | FR-WS-013 |
| ต้องตรวจสอบ Brand Ownership ที่ Backend ก่อนสร้างคิวและก่อนส่งโพสต์จริงทุกครั้ง | FR-WS-014 |
| สร้าง Capability Matrix สำหรับแต่ละ Platform | FR-SOC-018 |
| หาก API ไม่รองรับฟีเจอร์ใด ให้ปิดฟีเจอร์นั้นใน UI พร้อมแสดงเหตุผล | FR-SOC-019 |
| ห้ามสมมติว่า API รองรับทุกฟังก์ชัน | FR-SOC-020 |
| ใช้ Official API เท่านั้น / ห้ามใช้ Browser Automation เพื่อหลีกเลี่ยงข้อจำกัดของ API | FR-SOC-021 |
| ออกแบบ Provider Adapter สำหรับแต่ละแพลตฟอร์ม | FR-SOC-022 |
| ตรวจสอบข้อจำกัดของแต่ละแพลตฟอร์มก่อนอนุญาตให้ตั้งเวลา | FR-CMP-035 |
| แสดงเวลาท้องถิ่นของผู้ใช้งาน และแปลงตาม IANA Timezone เมื่อแสดงผล | FR-CAL-017 |
| เก็บ Timestamp ใน Database เป็น UTC | FR-CAL-018 |
| ตั้งค่าราย Brand และราย Social Account ได้ | FR-SCH-016 |
| หากมีการเปลี่ยนแปลงประกาศต้นฉบับ ให้ตรวจสอบโพสต์ที่รอเผยแพร่ใหม่อีกครั้ง | FR-SCH-026 |
| หาก Facebook สำเร็จ แต่ Instagram ล้มเหลว ให้ Retry เฉพาะ Instagram | FR-PUB-011 |
| ห้ามรับประกัน Exactly-once หาก Provider ไม่รองรับ | FR-PUB-017 |
| ใช้ FFmpeg สำหรับประมวลผลวิดีโอ | FR-MED-014 |
| รองรับโครงสร้าง Storage เดิมของเจ้าของ | FR-MED-024 |
| ใช้ Signed URL ตามความเหมาะสม | FR-MED-025 |
| ตรวจสอบว่า URL มีอายุเพียงพอสำหรับ Provider ดึงไฟล์ | FR-MED-026 |
| Approval ต้องผูกกับ Content Version | FR-APR-013 |
| หากมีการเปลี่ยนแปลงข้อความ รูปภาพ บัญชีปลายทาง หรือข้อมูลสำคัญหลังอนุมัติ ให้ตรวจสอบสิทธิ์อนุมัติใหม่ตาม Policy | FR-APR-014 |
| AI Agent ไม่สามารถอนุมัติงานของตัวเองได้โดยค่าเริ่มต้น | FR-APR-015 |
| ห้ามสร้างตัวเลขจำลองใน Production / ข้อมูลที่ API ไม่สามารถให้ได้ต้องแสดงเป็น N/A | FR-ANL-025 |
| สร้าง AI Provider Interface ที่เปลี่ยน Model ได้ | FR-AI-001 |
| ห้าม AI สร้างข้อเท็จจริงที่ไม่มีหลักฐานรองรับ โดยเฉพาะวันที่ จำนวนรับ คุณสมบัติ ค่าใช้จ่าย และรายละเอียดการสมัครมหาวิทยาลัย | FR-AI-030 |
| ต้องรองรับ Article Update | FR-CMS-023 |
| ต้องรองรับ Article Unpublish | FR-CMS-024 |
| สร้างเฉพาะรายการที่ยังไม่พ้นกำหนด | FR-TCAS-011 |
| ไม่สร้างโพสต์ซ้ำเมื่อมีการ Sync ข้อมูลใหม่ | FR-TCAS-012 |
| หากไม่ทราบเวลาปิดรับสมัคร ห้ามเดาเวลาเอง ให้ส่งเข้าตรวจสอบ | FR-TCAS-013 |
| หากประกาศเปลี่ยนวันปิดรับสมัคร ให้ระงับคิวที่เกี่ยวข้องและคำนวณเวลาใหม่ | FR-TCAS-014 |
| หากประกาศถูกยกเลิก ให้ยกเลิกโพสต์ที่เกี่ยวข้องทันที | FR-TCAS-015 |
| ใช้ Streamable HTTP ตามมาตรฐาน MCP ที่ตรวจสอบล่าสุด | FR-MCP-001 |
| สร้าง MCP Server ที่รองรับการเชื่อมต่อกับ ChatGPT, Claude และ AI Agent ที่รองรับ MCP | FR-MCP-002 |
| delete (permission Delete) | FR-MCP-047 |
| แยก Permission ระหว่าง Read, Draft, Schedule, Approve, Publish และ Delete | FR-MCP-058 |
| Tool annotations | FR-MCP-059 |
| สร้าง Automation Builder แบบ Trigger / Condition / Action | FR-AUTO-001 |
| ต้องมี Automation Execution History | FR-AUTO-035 |
| ป้องกัน Infinite Loop | FR-AUTO-036 |
| ป้องกัน Duplicate Execution | FR-AUTO-037 |
| Modern SaaS / Clean / Minimal / Professional / Light Mode / Dark Mode / Responsive / Accessible / รองรับภาษาไทยอย่างสมบูรณ์ / รองรับ Desktop, Tablet และ Mobile | FR-UI-001 |
| Dashboard ต้องแสดง | FR-UI-002 |
| ทุกหน้าต้องมี Loading State, Empty State, Error State และ Success Feedback | FR-UI-003 |
| Main Navigation | FR-UI-004 |
| Primary: #354FCC / Secondary: #1B2138 / Background: #F8FAFC | FR-UI-005 |

### 5.3 FR ที่ทีมเพิ่ม (ไม่มี bullet ตรง แต่จำเป็นต่อการทำงานครบวงจร)

FR-AUTH-012 Security notification e-mails · FR-AUTH-013 Authentication rate limiting · FR-AUTH-014 Bootstrap and invitation-only onboarding · FR-WS-015 Add brands, websites and accounts without code changes · FR-SOC-036 Bring-your-own platform app credentials per workspace · FR-MED-027 Media upload security (type & size limits) · FR-TCAS-002 TCAS data sync (import) with change detection · FR-TCAS-003 Verification gate before planning · FR-TCAS-016 Reminder content grounded in verified TCAS data · FR-NOTI-001 Notification center and channels · FR-NOTI-002 Pending approval notifications · FR-NOTI-003 Failed / UNKNOWN publishing alerts · FR-NOTI-004 Token expiring and account health alerts · FR-NOTI-005 Operational alerts (emergency stop, queue paused, source changed, budget) · FR-NOTI-006 Notification preferences · FR-NOTI-007 Daily digest · FR-SET-001 User profile settings · FR-SET-002 Workspace settings · FR-SET-003 Integration and platform app settings · FR-SET-004 Feature flags and plan (SaaS-ready) · FR-SET-005 Instance system settings

