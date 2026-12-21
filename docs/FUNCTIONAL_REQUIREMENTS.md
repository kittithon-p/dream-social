# Functional Requirements — Dream Social

> เอกสารความต้องการเชิงฟังก์ชัน · อัปเดต 2026-12-21 (Asia/Bangkok) · ที่มา [MASTER_PROMPT.md](requirements/MASTER_PROMPT.md) §6.1-§12 · เกี่ยวข้อง: [PRD.md](PRD.md), [NON_FUNCTIONAL_REQUIREMENTS.md](NON_FUNCTIONAL_REQUIREMENTS.md), [requirements/USER_FLOWS.md](requirements/USER_FLOWS.md), [TEST_PLAN.md](TEST_PLAN.md), [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md), [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md)

## 1. วิธีอ่านเอกสาร

| หัวข้อ | ความหมาย |
| - | - |
| รหัส | `FR-<MODULE>-NNN` เช่น `FR-SCH-004` รหัสคงที่ ห้ามนำกลับมาใช้ใหม่เมื่อยกเลิก (ให้ทำเครื่องหมาย Deprecated แทน) |
| ที่มา | ข้อความ bullet/ประโยคใน MASTER_PROMPT ที่ requirement นี้ครอบคลุม (ถ้าว่าง = requirement ที่ทีมเพิ่มเพื่อให้ครบวงจร) |
| Priority | **MVP** = ต้องมีก่อน go-live ของ MVP (Phase 1-4 core path ของ SunnyBooks) · **Should** = สำคัญ ทำต่อทันทีหลัง MVP หรือแทรกใน MVP ถ้ามีเวลา · **Later** = หลัง MVP ตาม roadmap |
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
| [APR](#fr-apr) | Approval Workflow | §6.9 | 15 | 10 | 2 | 3 | 1 | 0 |
| [ANL](#fr-anl) | Analytics Dashboard | §6.10 | 25 | 2 | 2 | 21 | 0 | 0 |
| [AI](#fr-ai) | AI Content Management | §7 | 30 | 1 | 22 | 7 | 10 | 0 |
| [CMS](#fr-cms) | CMS Integration | §8 | 24 | 19 | 3 | 2 | 0 | 0 |
| [TCAS](#fr-tcas) | Special Automation for SunnyBooks (TCAS) | §9 | 16 | 0 | 16 | 0 | 0 | 0 |
| [MCP](#fr-mcp) | MCP Server for ChatGPT | §10 | 66 | 47 | 4 | 15 | 0 | 0 |
| [AUTO](#fr-auto) | Automation Rule Engine | §11 | 37 | 0 | 0 | 37 | 0 | 0 |
| [NOTI](#fr-noti) | Notifications | §6.9/§11/§12 (ข้ามโมดูล) | 7 | 4 | 2 | 1 | 0 | 0 |
| [UI](#fr-ui) | UI/UX Requirements | §12 | 5 | 5 | 0 | 0 | 0 | 0 |
| [SET](#fr-set) | Settings | §12 เมนู Settings / §15 | 5 | 3 | 0 | 2 | 3 | 0 |
| **รวม** | | | **442** | **254** | **85** | **103** | **60** | **28** |

```mermaid
pie showData
  title FR by priority
  "MVP" : 254
  "Should" : 85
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
  2. **Given** `editor` ที่ถูกจำกัดให้เห็นเฉพาะ Green4Living **When** เรียกข้อมูลแบรนด์ SunnyBooks **Then** ได้ 404 และรายการแบรนด์มีเฉพาะ Green4Living
  3. **Given** สมาชิกถูก suspend **When** เรียกข้อมูล workspace **Then** ได้ 404 ทันที

#### FR-AUTH-008 · Custom roles & permissions

- **ที่มา:** "สามารถกำหนด Custom Role และ Permission ได้" · **Priority:** Should · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestPrivilegeEscalationBlocked`, `TestCoversPreventsEscalation`
- **รายละเอียด:** สร้าง custom role ต่อ workspace จาก permission catalog โดยไม่มีใครมอบสิทธิ์ที่ตัวเองไม่มีได้ (`role_escalation`) system role แก้ไขไม่ได้ และมี last-owner protection
- **Acceptance criteria:**
  1. **Given** Owner **When** สร้าง role `team_lead` ที่มี `members.manage` **Then** ได้ 201
  2. **Given** สมาชิก `team_lead` **When** เชิญผู้อื่นเป็น `admin` หรือพยายามลบ owner **Then** ได้ 403 `role_escalation`
  3. **Given** system role `viewer` **When** แก้ไขชื่อ **Then** ได้ 403 `system_role`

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
  1. **Given** ฐานข้อมูลว่าง **When** รัน `api bootstrap` ด้วย `BOOTSTRAP_EMAIL`/`BOOTSTRAP_PASSWORD` **Then** ได้ owner, workspace และแบรนด์ SunnyBooks, Green4Living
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
  1. **Given** Owner **When** สร้างแบรนด์ชื่อ SunnyBooks **Then** ได้ 201 slug `sunnybooks` timezone `Asia/Bangkok`
  2. **Given** มีแบรนด์ slug เดียวกันอยู่แล้ว **When** สร้างซ้ำ **Then** ได้ 422 `validation_failed`
  3. **Given** แบรนด์ถูกลบ **When** เรียก `GET` แบรนด์นั้น **Then** ได้ 404

#### FR-WS-003 · Multiple websites per brand

- **ที่มา:** "Multiple Websites" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestBrandCRUDAndValidation`
- **รายละเอียด:** แบรนด์มีหลายเว็บไซต์ แต่ละเว็บระบุ `cms_type` (`none`, `ghost`, `wordpress`, `custom`, `rss`) URL ต้องเป็น http(s) เท่านั้น
- **Acceptance criteria:**
  1. **Given** แบรนด์ SunnyBooks **When** เพิ่มเว็บไซต์ `https://sunnybooks.com` cms_type `ghost` **Then** ได้ 201
  2. **Given** URL เป็น `javascript:alert(1)` **When** เพิ่มเว็บไซต์ **Then** ได้ 422 `validation_failed`

#### FR-WS-004 · Multiple social accounts per brand

- **ที่มา:** "Multiple Social Accounts" · **Priority:** MVP · **Phase:** 3
- **สถานะ:** ⏳ Planned (Phase 3)
- **รายละเอียด:** แบรนด์เชื่อมได้หลายบัญชีต่อแพลตฟอร์ม (เช่น หลาย Facebook Page) บัญชีหนึ่งผูกกับแบรนด์เดียวใน workspace (composite FK `(brand_id, workspace_id)`)
- **Acceptance criteria:**
  1. **Given** บัญชี Facebook Page ที่เชื่อมกับ SunnyBooks แล้ว **When** พยายามผูกบัญชีเดียวกันกับ Green4Living ใน workspace เดียวกัน **Then** ระบบปฏิเสธพร้อมเหตุผล เว้นแต่ผู้ดูแลยืนยันการย้ายแบรนด์ (และบันทึก audit)
  2. **Given** แบรนด์มี IG 2 บัญชี **When** เปิด composer **Then** เลือกได้ทีละบัญชีหรือทั้งสองบัญชี

#### FR-WS-005 · Team management

- **ที่มา:** "Team Management" · **Priority:** MVP · **Phase:** 1
- **สถานะ:** ✅ Implemented (Phase 1) · `TestRBACAndBrandScopedMembers`, `TestPrivilegeEscalationBlocked`, `TestSuspendedMemberLosesAccess`
- **รายละเอียด:** เชิญสมาชิกทางอีเมล (กำหนด role และ brand restriction) ยกเลิกคำเชิญ เปลี่ยน role, suspend, นำออก ทั้งหมดอยู่ภายใต้ `members.manage` และกฎ role escalation
- **Acceptance criteria:**
  1. **Given** Owner เชิญ editor@example.com เป็น editor จำกัดแบรนด์ Green4Living **When** ผู้รับเปิดลิงก์และตั้งรหัสผ่าน **Then** เข้าระบบได้และเห็นเฉพาะ Green4Living
  2. **Given** สมาชิกถูก suspend **When** สมาชิกเรียก API ของ workspace **Then** ได้ 404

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
- **รายละเอียด:** เก็บ `ai_settings` ต่อแบรนด์ (system prompt, tone, audience, forbidden words, hashtag/CTA/logo rules, content guidelines, model, งบ THB/เดือน) รายละเอียดการใช้งานดู FR-AI-020..FR-AI-029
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
  1. **Given** แบรนด์ SunnyBooks มีโลโก้ใน brand assets **When** ผู้ใช้ที่จำกัดเฉพาะ Green4Living ค้นหาสื่อ **Then** ไม่เห็นโลโก้ SunnyBooks
  2. **Given** ผู้ใช้เลือกโลโก้จาก brand assets **When** แทรกในโพสต์ **Then** บันทึก usage history ของ asset

#### FR-WS-010 · Brand-specific publishing rules

- **ที่มา:** "Brand-specific Publishing Rules" · **Priority:** MVP · **Phase:** 1 / 2
