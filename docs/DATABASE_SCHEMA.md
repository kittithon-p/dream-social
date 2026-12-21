# DATABASE_SCHEMA — โครงสร้างฐานข้อมูล Dream Social

> ปรับปรุงล่าสุด 2026-12-21 (Asia/Bangkok) · ผู้รับผิดชอบ: Database Architect (doc-arch)
> ฐานข้อมูล: **PostgreSQL 18** · migration: **goose** (embed ใน binary, `db/migrations`) · query: **sqlc** (`db/queries` → `internal/store`)
> เอกสารที่เกี่ยวข้อง: [ARCHITECTURE.md](ARCHITECTURE.md) · [SECURITY.md](SECURITY.md) · [TEST_PLAN.md](TEST_PLAN.md)

## สถานะ

| สัญลักษณ์ | ความหมาย |
|---|---|
| ✅ Implemented (Phase 1) | ตารางมีอยู่จริงใน `db/migrations/00001_foundation.sql` / `00002_rbac_seed.sql` คอลัมน์ในเอกสารนี้คัดลอกตรงจาก migration |
| ⏳ Planned (Phase N) | ออกแบบแล้ว ยังไม่มี migration ชื่อ migration ที่ระบุเป็นแผน อาจแยก/รวมไฟล์ตอนลงมือได้ แต่ต้องเป็น migration ใหม่เสมอ |

> **คำเตือน:** ตาราง ⏳ ทั้งหมดเป็นแบบร่างสำหรับลงมือทำ ไม่ใช่ schema ที่ใช้งานได้แล้ว ก่อนเขียน migration จริงให้ตรวจกับ requirement และ [SOCIAL_API_MATRIX.md](SOCIAL_API_MATRIX.md) อีกครั้ง

## สารบัญ

1. [หลักการออกแบบ](#1-หลักการออกแบบ)
2. [ภาพรวมตารางทั้งหมด](#2-ภาพรวมตารางทั้งหมด)
3. [ER Diagram](#3-er-diagram)
4. [ตารางที่ใช้งานแล้ว (Phase 1)](#4-ตารางที่ใช้งานแล้ว-phase-1)
5. [ตารางที่วางแผน: Social และ Publishing](#5-ตารางที่วางแผน-social-และ-publishing)
6. [ตารางที่วางแผน: Media, Campaign, Approval, Scheduling](#6-ตารางที่วางแผน-media-campaign-approval-scheduling)
7. [ตารางที่วางแผน: CMS, Automation, AI, Analytics, Integration, Notification, OAuth](#7-ตารางที่วางแผน-cms-automation-ai-analytics-integration-notification-oauth)
8. [Tenant isolation](#8-tenant-isolation)
9. [Data retention policy](#9-data-retention-policy)
10. [Backup และ Restore](#10-backup-และ-restore)
11. [Migration conventions](#11-migration-conventions)

---

## 1. หลักการออกแบบ

| หลักการ | รายละเอียด | สถานะ |
|---|---|---|
| Primary key | `uuid PRIMARY KEY DEFAULT uuidv7()` (ฟังก์ชันในตัวของ PostgreSQL 18) ยกเว้นตาราง lookup (`permissions.key`, `system_settings.key`) และตารางเชื่อม (`role_permissions`, `workspace_member_brands`) ที่ใช้ natural/composite key | ✅ |
| เวลา | `timestamptz` ทุกคอลัมน์ เก็บเป็น UTC (connection ตั้ง `timezone=UTC`) และ pgx scan เป็น UTC; เวลาแบบนาฬิกาของกฎ scheduling ใช้ `time`/`date` + IANA zone | ✅ / ⏳ |
| `created_at` / `updated_at` | `created_at timestamptz NOT NULL DEFAULT now()`; ตารางที่แก้ไขได้มี `updated_at` + trigger `set_updated_at()` (ฟังก์ชันสร้างใน 00001) | ✅ |
| Soft delete | `deleted_at timestamptz` เฉพาะข้อมูลที่ผู้ใช้อาจต้องกู้หรืออ้างอิงย้อนหลัง: `users`, `workspaces`, `brands`, `websites` (✅) และ `social_accounts`, `posts`, `media_assets`, `media_folders`, `campaigns`, `content_templates`, `automations`, `integrations`, `webhooks`, `ai_providers`, `tcas_programs` (⏳) unique key ที่เกี่ยวข้องเป็น partial index `WHERE deleted_at IS NULL` | ✅ / ⏳ |
| ตาราง append-only | `audit_logs`, `post_versions`, `approval_history`, `publishing_attempts`, `publishing_logs`, `ai_usage`, `api_usage` ไม่มี `updated_at` (และ `post_versions`/`approval_history` มี trigger ห้าม UPDATE) | ✅ / ⏳ |
| Tenant key | ทุกแถวที่เป็นข้อมูลของลูกค้ามี `workspace_id`; ข้อมูลระดับแบรนด์มี `brand_id` และ composite FK `(brand_id, workspace_id) → brands (id, workspace_id)` | ✅ / ⏳ |
| Enum | ใช้ `text` + `CHECK (col IN (...))` แทน PostgreSQL enum type เพื่อให้เพิ่มค่าได้ใน migration แบบย้อนกลับได้ | ✅ |
| JSON | `jsonb` + `CHECK (jsonb_typeof(col) = 'object')` สำหรับค่าตั้งที่โครงสร้างยืดหยุ่น (โครงสร้างจริงกำหนดและ validate ใน Go) | ✅ |
| Secret | ไม่เก็บ secret แบบ plaintext: token สุ่มเก็บเป็น SHA-256 (`bytea`), รหัสผ่าน/recovery code เป็น argon2id PHC, ค่าที่ต้องถอดได้ (TOTP, social token, API key ของ AI, secret ของ webhook) เป็น ciphertext ของ keyring `<keyID>:<base64>` ในคอลัมน์ที่ลงท้าย `_enc` | ✅ / ⏳ |
| ชื่อ | snake_case, ชื่อตารางพหูพจน์, FK ชื่อ `<entity>_id`, index `<table>_<cols>_idx`, unique `<table>_<cols>_key` | ✅ |

---

## 2. ภาพรวมตารางทั้งหมด

ตารางที่ MASTER_PROMPT §13 กำหนดมีครบทั้ง 38 ตาราง (คอลัมน์ "§13") ตารางเพิ่มเติมคือของที่ระบบต้องใช้จริง

| # | ตาราง | §13 | Domain | สถานะ | Migration |
|---|---|---|---|---|---|
| 1 | `users` | ✓ | identity | ✅ | 00001_foundation |
| 2 | `user_recovery_codes` | | identity | ✅ | 00001_foundation |
| 3 | `oauth_identities` | | identity | ✅ | 00001_foundation |
| 4 | `sessions` | ✓ | identity | ✅ | 00001_foundation |
| 5 | `password_reset_tokens` | | identity | ✅ | 00001_foundation |
| 6 | `workspaces` | ✓ | tenancy | ✅ | 00001_foundation |
| 7 | `permissions` | ✓ | rbac | ✅ (seed 30 แถว) | 00001 + 00002_rbac_seed |
| 8 | `roles` | ✓ | rbac | ✅ (seed 9 system roles) | 00001 + 00002_rbac_seed |
| 9 | `role_permissions` | | rbac | ✅ | 00001 + 00002_rbac_seed |
| 10 | `brands` | ✓ | tenancy | ✅ | 00001_foundation |
| 11 | `websites` | | tenancy | ✅ | 00001_foundation |
| 12 | `workspace_members` | ✓ | tenancy | ✅ | 00001_foundation |
| 13 | `workspace_member_brands` | | tenancy | ✅ | 00001_foundation |
| 14 | `invitations` | | tenancy | ✅ | 00001_foundation |
| 15 | `api_keys` | | identity | ✅ | 00001_foundation |
| 16 | `audit_logs` | ✓ | audit | ✅ | 00001_foundation |
| 17 | `idempotency_keys` | ✓ | platform | ✅ | 00001_foundation |
| 18 | `outbox_events` | ✓ | platform | ✅ | 00001_foundation |
| 19 | `system_settings` | ✓ | platform | ✅ (ยังไม่มี endpoint) | 00001_foundation |
| 20 | `social_accounts` | ✓ | social | ⏳ Phase 2 | 00003_social_accounts |
| 21 | `social_credentials` | ✓ | social | ⏳ Phase 2 (mock) / 3 | 00003_social_accounts |
| 22 | `social_account_locks` | | publishing | ⏳ Phase 2 | 00003_social_accounts |
| 23 | `media_folders` | ✓ | media | ⏳ Phase 2 | 00004_media |
| 24 | `media_assets` | ✓ | media | ⏳ Phase 2 | 00004_media |
| 25 | `campaigns` | ✓ | content | ⏳ Phase 2 | 00005_posts |
| 26 | `content_templates` | ✓ | content | ⏳ Phase 2 | 00005_posts |
| 27 | `posts` | ✓ | content | ⏳ Phase 2 | 00005_posts |
| 28 | `post_versions` | ✓ | content | ⏳ Phase 2 | 00005_posts |
| 29 | `post_targets` | ✓ | content | ⏳ Phase 2 | 00005_posts |
| 30 | `post_media` | ✓ | content | ⏳ Phase 2 | 00005_posts |
| 31 | `post_schedules` | ✓ | scheduling | ⏳ Phase 2 | 00006_scheduling |
| 32 | `posting_rules` | ✓ | scheduling | ⏳ Phase 2 | 00006_scheduling |
| 33 | `posting_slots` | ✓ | scheduling | ⏳ Phase 2 | 00006_scheduling |
| 34 | `queue_pauses` | | scheduling | ⏳ Phase 2 | 00006_scheduling |
| 35 | `publishing_jobs` | ✓ | publishing | ⏳ Phase 2 | 00007_publishing |
| 36 | `publishing_attempts` | ✓ | publishing | ⏳ Phase 2 | 00007_publishing |
| 37 | `publishing_logs` | ✓ | publishing | ⏳ Phase 2 | 00007_publishing |
| 38 | `approval_requests` | ✓ | approval | ⏳ Phase 2 | 00008_approval |
| 39 | `approval_history` | ✓ | approval | ⏳ Phase 2 | 00008_approval |
| 40 | `notifications` | ✓ | notification | ⏳ Phase 2 | 00009_notifications |
| 41 | `integrations` | ✓ | cms | ⏳ Phase 4 | 00010_integrations |
| 42 | `articles` | | cms | ⏳ Phase 4 | 00010_integrations |
| 43 | `webhooks` | ✓ | cms | ⏳ Phase 4 | 00010_integrations |
| 44 | `webhook_deliveries` | | cms | ⏳ Phase 4 | 00010_integrations |
| 45 | `oauth_clients` | | mcp | ⏳ Phase 4 | 00011_oauth_mcp |
| 46 | `oauth_grants` | | mcp | ⏳ Phase 4 | 00011_oauth_mcp |
| 47 | `oauth_authorization_codes` | | mcp | ⏳ Phase 4 | 00011_oauth_mcp |
| 48 | `oauth_refresh_tokens` | | mcp | ⏳ Phase 4 | 00011_oauth_mcp |
| 49 | `ai_providers` | ✓ | ai | ⏳ Phase 5 | 00012_ai |
| 50 | `ai_usage` | ✓ | ai | ⏳ Phase 5 | 00012_ai |
| 51 | `automations` | ✓ | automation | ⏳ Phase 5 | 00013_automation |
| 52 | `automation_runs` | ✓ | automation | ⏳ Phase 5 | 00013_automation |
| 53 | `tcas_programs` | | automation | ⏳ Phase 5 | 00013_automation |
| 54 | `tcas_deadlines` | | automation | ⏳ Phase 5 | 00013_automation |
| 55 | `analytics_snapshots` | ✓ | analytics | ⏳ Phase 6 | 00014_analytics |
| 56 | `account_analytics_snapshots` | | analytics | ⏳ Phase 6 | 00014_analytics |
| 57 | `api_usage` | ✓ | analytics | ⏳ Phase 3 (เริ่มนับเมื่อมี provider จริง) | 00014_analytics หรือเร็วกว่า |

ตรวจความครบของ §13: `users`, `sessions`, `workspaces`, `workspace_members`, `brands`, `roles`, `permissions`, `audit_logs`, `idempotency_keys`, `outbox_events`, `system_settings` (✅ 11 ตาราง) และ `social_accounts`, `social_credentials`, `posts`, `post_versions`, `post_targets`, `post_media`, `post_schedules`, `publishing_jobs`, `publishing_attempts`, `publishing_logs`, `media_assets`, `media_folders`, `campaigns`, `content_templates`, `approval_requests`, `approval_history`, `posting_rules`, `posting_slots`, `automations`, `automation_runs`, `analytics_snapshots`, `ai_providers`, `ai_usage`, `api_usage`, `integrations`, `webhooks`, `notifications` (⏳ 27 ตาราง) รวม 38 ตาราง

---
## 3. ER Diagram

แบ่งเป็น 4 แผนภาพตาม domain แสดงเฉพาะคอลัมน์ที่เป็น key และคอลัมน์สำคัญ (รายละเอียดครบอยู่ในหัวข้อ 4-7)

### 3.1 Identity, Tenancy, RBAC, Platform (✅ Phase 1)

```mermaid
erDiagram
    users ||--o{ user_recovery_codes : "has (2FA backup)"
    users ||--o{ oauth_identities : "links Google"
    users ||--o{ sessions : "signs in"
    users ||--o{ password_reset_tokens : "requests"
    users ||--o{ workspace_members : "is member"
    users ||--o{ api_keys : "creates"
    workspaces ||--o{ workspace_members : "has"
    workspaces ||--o{ brands : "owns"
    workspaces ||--o{ roles : "custom roles"
    workspaces ||--o{ invitations : "sends"
    workspaces ||--o{ api_keys : "scopes"
    workspaces ||--o{ audit_logs : "records"
    workspaces ||--o{ outbox_events : "emits"
    roles ||--o{ role_permissions : "grants"
    permissions ||--o{ role_permissions : "granted by"
    roles ||--o{ workspace_members : "assigned"
    roles ||--o{ invitations : "offered"
    brands ||--o{ websites : "has"
    workspace_members ||--o{ workspace_member_brands : "restricted to"
    brands ||--o{ workspace_member_brands : "visible to"
    users {
        uuid id PK
        text email "unique where not deleted"
        text password_hash "argon2id, nullable"
        text totp_secret_enc "keyring"
        boolean is_super_admin
        timestamptz deleted_at
    }
    sessions {
        uuid id PK
        uuid user_id FK
        bytea token_hash UK "sha256"
        boolean mfa_pending
        timestamptz expires_at
        timestamptz revoked_at
    }
    workspaces {
        uuid id PK
        text slug "unique where not deleted"
        text timezone
        text plan_code
        jsonb feature_flags
    }
    brands {
        uuid id PK
        uuid workspace_id FK
        text slug
        jsonb ai_settings
        jsonb publishing_rules
        jsonb approval_policy
    }
    websites {
        uuid id PK
        uuid workspace_id FK
        uuid brand_id FK
        text cms_type
    }
    roles {
        uuid id PK
        uuid workspace_id FK "null = system role"
        text key
        boolean is_system
    }
    permissions {
        text key PK
        text category
    }
    role_permissions {
        uuid role_id PK
        text permission_key PK
    }
    workspace_members {
        uuid id PK
        uuid workspace_id FK
        uuid user_id FK
        uuid role_id FK
        boolean all_brands
        text status
    }
    workspace_member_brands {
        uuid member_id PK
        uuid brand_id PK
        uuid workspace_id FK
    }
    invitations {
        uuid id PK
        uuid workspace_id FK
        uuid role_id FK
        bytea token_hash UK
        uuid_array brand_ids
    }
    api_keys {
        uuid id PK
        uuid workspace_id FK
        text prefix UK
        bytea secret_hash
        text_array scopes
        boolean is_ai_agent
    }
    audit_logs {
        uuid id PK
        uuid workspace_id FK
        uuid brand_id "no FK, survives brand delete"
        text actor_type
        text action
    }
    outbox_events {
        uuid id PK
        uuid workspace_id FK
        text topic
        text status
        timestamptz available_at
    }
    idempotency_keys {
        uuid id PK
        text scope
        text key
        bytea request_hash
    }
    system_settings {
        text key PK
        jsonb value
    }
    user_recovery_codes {
        uuid id PK
        uuid user_id FK
    }
    oauth_identities {
        uuid id PK
        uuid user_id FK
        text provider
        text subject
    }
    password_reset_tokens {
        uuid id PK
        uuid user_id FK
        bytea token_hash UK
    }
```

ความสัมพันธ์ที่สำคัญ:

- **ผู้ใช้กับ workspace เป็น many-to-many** ผ่าน `workspace_members` (หนึ่งคนหนึ่ง role ต่อ workspace, `UNIQUE (workspace_id, user_id)`)
- **การจำกัดแบรนด์**: สมาชิกที่ `all_brands = false` เห็นเฉพาะแบรนด์ใน `workspace_member_brands` ซึ่งมี composite FK สองตัวที่ใช้ `workspace_id` คอลัมน์เดียวกัน DB จึงรับประกันว่าสมาชิกกับแบรนด์อยู่ workspace เดียวกัน
- **role ระบบ** มี `workspace_id IS NULL` และ `is_system = true` (CHECK บังคับ) ส่วน custom role ผูกกับ workspace เดียว `UNIQUE NULLS NOT DISTINCT (workspace_id, key)` ทำให้ key ของ role ระบบไม่ซ้ำแม้ workspace_id เป็น NULL
- **API key** ผูก workspace เดียวและผู้สร้าง (`created_by`) สิทธิ์จริงคำนวณตอน request (ADR-014)
- **audit_logs.brand_id ไม่มี FK** โดยตั้งใจ เพื่อให้ประวัติอยู่ได้แม้แบรนด์ถูกลบจริงในอนาคต ส่วน `workspace_id` เป็น FK แบบ cascade (ลบ workspace = ลบ log ของ workspace นั้น)

### 3.2 Social, Content, Publishing (⏳ Phase 2-3)

```mermaid
erDiagram
    brands ||--o{ social_accounts : "owns"
    social_accounts ||--|| social_credentials : "encrypted tokens"
    social_accounts ||--o| social_account_locks : "lease"
    brands ||--o{ posts : "owns"
    campaigns ||--o{ posts : "groups"
    articles ||--o{ posts : "source of"
    posts ||--|{ post_versions : "immutable versions"
    post_versions ||--o{ post_targets : "one per account"
    social_accounts ||--o{ post_targets : "publishes"
    post_versions ||--o{ post_media : "attaches"
    media_assets ||--o{ post_media : "used in"
    posts ||--o| post_schedules : "active schedule"
    post_targets ||--o{ publishing_jobs : "queued as"
    publishing_jobs ||--o{ publishing_attempts : "tries"
    publishing_jobs ||--o{ publishing_logs : "logs"
    post_targets ||--o{ analytics_snapshots : "daily metrics"
    social_accounts {
        uuid id PK
        uuid workspace_id FK
        uuid brand_id FK
        text provider
        text external_account_id
        text status
        text publish_mode "validate_only or live"
    }
    social_credentials {
        uuid id PK
        uuid social_account_id FK
        text access_token_enc
        text refresh_token_enc
        timestamptz expires_at
    }
    social_account_locks {
        uuid social_account_id PK
        bigint fencing_token
        timestamptz lease_until
    }
    posts {
        uuid id PK
        uuid workspace_id FK
        uuid brand_id FK
        text status "14 statuses"
        uuid current_version_id FK
        uuid approved_version_id FK
        timestamptz expires_at
    }
    post_versions {
        uuid id PK
        uuid post_id FK
        int version_no
        bytea content_hash
    }
    post_targets {
        uuid id PK
        uuid post_version_id FK
        uuid social_account_id FK
        uuid brand_id FK "same brand as post and account"
        text status
        text external_post_id
    }
    post_media {
        uuid id PK
        uuid post_version_id FK
        uuid media_asset_id FK
        smallint position
    }
    post_schedules {
        uuid id PK
        uuid post_id FK
        text mode
        timestamptz next_run_at
    }
    publishing_jobs {
        uuid id PK
        uuid post_target_id FK
        text status
        timestamptz run_at
        text provider_idempotency_key
    }
    publishing_attempts {
        uuid id PK
        uuid publishing_job_id FK
        text idempotency_key UK
        jsonb provider_state
        text outcome
    }
    publishing_logs {
        uuid id PK
        uuid publishing_job_id FK
        text step
    }
    analytics_snapshots {
        uuid id PK
        uuid post_target_id FK
        date metric_date
    }
    brands {
        uuid id PK
    }
    campaigns {
        uuid id PK
    }
    articles {
        uuid id PK
    }
    media_assets {
        uuid id PK
    }
```

ความสัมพันธ์ที่สำคัญ:

- `post_targets` มี composite FK สองตัวที่ใช้ `brand_id` คอลัมน์เดียวกัน: `(post_id, brand_id, workspace_id) → posts` และ `(social_account_id, brand_id, workspace_id) → social_accounts` ผลคือ **DB ไม่ยอมให้โพสต์ของแบรนด์หนึ่งมี target เป็นบัญชีของอีกแบรนด์** (§6.2)
- `post_media` ใช้หลักเดียวกันกับ `media_assets` ทำให้ไฟล์ของ Green4Living แนบในโพสต์ของ SunnyBooks ไม่ได้
- การแก้เนื้อหาสร้าง `post_versions` แถวใหม่เสมอ (ไม่ UPDATE) และ approval ผูกกับ `post_version_id` + `content_hash` (§6.9)
- `publishing_jobs` มี partial unique index "หนึ่งงานที่ยังเปิดต่อ target ต่อชนิด" ป้องกันการเข้าคิวซ้ำ ส่วน `publishing_attempts.idempotency_key` UNIQUE ป้องกันไม่ให้ worker สองตัวสร้าง attempt เดียวกัน

### 3.3 Media, Campaign, Template, Approval, Scheduling, Notification (⏳ Phase 2)

```mermaid
erDiagram
    brands ||--o{ media_folders : "owns"
    media_folders ||--o{ media_folders : "parent of"
    media_folders ||--o{ media_assets : "contains"
    brands ||--o{ media_assets : "owns"
    brands ||--o{ campaigns : "runs"
    workspaces ||--o{ content_templates : "has"
    brands ||--o{ content_templates : "brand templates"
    post_versions ||--o{ approval_requests : "needs approval"
    approval_requests ||--o{ approval_history : "decisions"
    brands ||--o{ posting_rules : "default rules"
    social_accounts ||--o| posting_rules : "override"
    brands ||--o{ posting_slots : "slots"
    social_accounts ||--o{ posting_slots : "account slots"
    workspaces ||--o{ queue_pauses : "pause scope"
    workspace_members ||--o{ notifications : "receives"
    media_assets {
        uuid id PK
        uuid brand_id FK
        uuid folder_id FK
        text purpose "poster reel image video thumbnail"
        text storage_key
        bytea sha256
        text status
    }
    media_folders {
        uuid id PK
        uuid parent_id FK
        text name
    }
    campaigns {
        uuid id PK
        uuid brand_id FK
        text status
    }
    content_templates {
        uuid id PK
        uuid brand_id FK "null = workspace-wide"
    }
    approval_requests {
        uuid id PK
        uuid post_version_id FK
        bytea content_hash
        smallint level_required
        text status
    }
    approval_history {
        uuid id PK
        uuid approval_request_id FK
        text action
        text actor_type
    }
    posting_rules {
        uuid id PK
        uuid brand_id FK
        uuid social_account_id FK "null = brand default"
        int min_interval_minutes
        int reels_min_lead_minutes
    }
    posting_slots {
        uuid id PK
        smallint weekday
        time local_time
        text timezone
    }
    queue_pauses {
        uuid id PK
        uuid brand_id FK
        uuid social_account_id FK
        text content_kind
        timestamptz resumed_at
    }
    notifications {
        uuid id PK
        uuid workspace_id FK
        uuid user_id FK
        timestamptz read_at
    }
    brands {
        uuid id PK
    }
    social_accounts {
        uuid id PK
    }
    post_versions {
        uuid id PK
    }
    workspaces {
        uuid id PK
    }
    workspace_members {
        uuid id PK
    }
```

### 3.4 CMS, Automation, AI, Analytics, Integrations, OAuth/MCP (⏳ Phase 3-6)

```mermaid
erDiagram
    brands ||--o{ integrations : "connects CMS"
    websites ||--o{ integrations : "source site"
    integrations ||--o{ articles : "imports"
    integrations ||--o{ webhook_deliveries : "inbound"
    webhooks ||--o{ webhook_deliveries : "outbound"
    brands ||--o{ automations : "owns"
    automations ||--o{ automation_runs : "executions"
    brands ||--o{ tcas_programs : "tracks"
    articles ||--o{ tcas_programs : "describes"
    tcas_programs ||--o{ tcas_deadlines : "deadlines"
    workspaces ||--o{ ai_providers : "configures"
    ai_providers ||--o{ ai_usage : "billed"
    social_accounts ||--o{ account_analytics_snapshots : "daily"
    social_accounts ||--o{ api_usage : "calls"
    oauth_clients ||--o{ oauth_grants : "consented"
    workspace_members ||--o{ oauth_grants : "grants"
    oauth_grants ||--o{ oauth_authorization_codes : "issues"
    oauth_grants ||--o{ oauth_refresh_tokens : "issues"
    integrations {
        uuid id PK
        uuid brand_id FK
        text type
        text credentials_enc
        text webhook_secret_enc
    }
    articles {
        uuid id PK
        uuid brand_id FK
        text external_id
        bytea content_hash
        timestamptz expires_at
    }
    webhooks {
        uuid id PK
        text url
        text_array events
        text secret_enc
    }
    webhook_deliveries {
        uuid id PK
        text direction
        text dedupe_key
        text status
    }
    automations {
        uuid id PK
        uuid brand_id FK
        text trigger_type
        jsonb conditions
        jsonb actions
    }
    automation_runs {
        uuid id PK
        uuid automation_id FK
        text dedupe_key
        smallint chain_depth
        text status
    }
    tcas_programs {
        uuid id PK
        smallint tcas_year
        text tcas_round
        text verification_status
    }
    tcas_deadlines {
        uuid id PK
        date ends_on
        time end_time "null = unknown, never guessed"
        timestamptz ends_at
    }
    ai_providers {
        uuid id PK
        text provider
        text api_key_enc
    }
    ai_usage {
        uuid id PK
        uuid brand_id FK
        numeric cost_thb
        date usage_month
    }
    api_usage {
        uuid id PK
        text provider
        text operation
        numeric cost_usd
    }
    account_analytics_snapshots {
        uuid id PK
        date metric_date
    }
    oauth_clients {
        uuid id PK
        text client_id UK "CIMD URL or DCR id"
    }
    oauth_grants {
        uuid id PK
        text_array scopes
        uuid_array brand_ids
    }
    oauth_authorization_codes {
        uuid id PK
        bytea code_hash UK
        text code_challenge
    }
    oauth_refresh_tokens {
        uuid id PK
        bytea token_hash UK
        uuid family_id
    }
    brands {
        uuid id PK
    }
    websites {
        uuid id PK
    }
    workspaces {
        uuid id PK
    }
    social_accounts {
        uuid id PK
    }
    workspace_members {
        uuid id PK
    }
```

ความสัมพันธ์ที่สำคัญ:

- `articles` คือบทความที่ดึงจาก CMS (หนึ่งแถวต่อบทความต่อ integration) และ `posts.article_id` ใช้ยกเลิก/หยุดโพสต์ทั้งหมดของบทความเดียวกันเมื่อบทความถูกแก้หรือ unpublish (§6.6, §8)
- `tcas_deadlines.end_time` เป็น NULL ได้เมื่อไม่ทราบเวลาปิดรับ ระบบ **ไม่เดาเวลา** และ automation ส่งเข้าตรวจสอบแทน (§9)
- `automation_runs` มี `UNIQUE (automation_id, dedupe_key)` กันการทำงานซ้ำเมื่อ sync ข้อมูลใหม่ และ `chain_depth` กัน loop (§11)
- `oauth_grants` อ้างอิง `workspace_members (workspace_id, user_id)` แบบ cascade: เมื่อสมาชิกถูกถอดออก consent ของ ChatGPT/Claude หายไปด้วยทันที

---
## 4. ตารางที่ใช้งานแล้ว (Phase 1)

DDL ในหัวข้อนี้คัดลอกตรงจาก `db/migrations/00001_foundation.sql` (บรรทัดที่อ้างอิงตรงกับไฟล์ ณ 2026-12-21) ฟังก์ชัน `set_updated_at()` (บรรทัด 6-11) ตั้ง `updated_at = now()` ก่อน UPDATE ทุกครั้งในตารางที่มี trigger

### 4.1 `users` ✅

บัญชีผู้ใช้ระดับระบบ (ไม่ผูก workspace) อีเมลเก็บตัวพิมพ์เล็กเสมอและ unique เฉพาะแถวที่ไม่ถูกลบ `password_hash` เป็น NULL ได้สำหรับบัญชีที่ใช้ Google อย่างเดียว `totp_secret_enc` เข้ารหัสด้วย keyring (AAD `user:<id>:totp`) `totp_last_step` คือ replay guard ของ TOTP `is_super_admin` ไม่ให้สิทธิ์เข้าถึง tenant (ADR-012)

ที่มา: `db/migrations/00001_foundation.sql:14`

```sql
CREATE TABLE users (
  id                  uuid PRIMARY KEY DEFAULT uuidv7(),
  email               text NOT NULL CHECK (email = lower(email) AND char_length(email) BETWEEN 3 AND 254),
  email_verified_at   timestamptz,
  password_hash       text,
  display_name        text NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 120),
  locale              text NOT NULL DEFAULT 'th' CHECK (locale IN ('th', 'en')),
  timezone            text NOT NULL DEFAULT 'Asia/Bangkok',
  is_super_admin      boolean NOT NULL DEFAULT false,
  status              text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
  totp_secret_enc     text,
  totp_enabled_at     timestamptz,
  totp_last_step      bigint NOT NULL DEFAULT 0,
  password_changed_at timestamptz,
  last_login_at       timestamptz,
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  deleted_at          timestamptz
);
CREATE UNIQUE INDEX users_email_active_key ON users (email) WHERE deleted_at IS NULL;
CREATE TRIGGER users_set_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

### 4.2 `user_recovery_codes` ✅

recovery code ของ 2FA 10 ชุด เก็บเป็น argon2id PHC ใช้ได้ครั้งเดียว (`used_at`) ถูกลบและสร้างใหม่เมื่อ regenerate หรือปิด 2FA

ที่มา: `db/migrations/00001_foundation.sql:36`

```sql
CREATE TABLE user_recovery_codes (
  id         uuid PRIMARY KEY DEFAULT uuidv7(),
  user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  code_hash  text NOT NULL, -- argon2id PHC string
  used_at    timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX user_recovery_codes_user_idx ON user_recovery_codes (user_id) WHERE used_at IS NULL;
```

### 4.3 `oauth_identities` ✅

การเชื่อมบัญชีกับ Google OIDC (`subject` = `sub` ของ Google) หนึ่งผู้ใช้ผูก Google ได้หนึ่งบัญชี

ที่มา: `db/migrations/00001_foundation.sql:45`

```sql
CREATE TABLE oauth_identities (
  id         uuid PRIMARY KEY DEFAULT uuidv7(),
  user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  provider   text NOT NULL CHECK (provider IN ('google')),
  subject    text NOT NULL,
  email      text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (provider, subject),
  UNIQUE (user_id, provider)
);
```

### 4.4 `sessions` ✅

session ของ browser `token_hash` = SHA-256 ของ token ใน cookie `ds_session` `mfa_pending` = ผ่านรหัสผ่านแล้วแต่ยังไม่ผ่าน TOTP (อายุ 10 นาที) idle timeout ตรวจจาก `last_seen_at` ในโค้ด

ที่มา: `db/migrations/00001_foundation.sql:56`

```sql
CREATE TABLE sessions (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  token_hash     bytea NOT NULL UNIQUE,
  mfa_pending    boolean NOT NULL DEFAULT false,
  auth_method    text NOT NULL CHECK (auth_method IN ('password', 'google')),
  user_agent     text NOT NULL DEFAULT '',
  ip             inet,
  created_at     timestamptz NOT NULL DEFAULT now(),
  last_seen_at   timestamptz NOT NULL DEFAULT now(),
  expires_at     timestamptz NOT NULL,
  revoked_at     timestamptz,
  revoked_reason text
);
CREATE INDEX sessions_user_active_idx ON sessions (user_id) WHERE revoked_at IS NULL;
CREATE INDEX sessions_expires_idx ON sessions (expires_at);
```

### 4.5 `password_reset_tokens` ✅

ลิงก์รีเซ็ตรหัสผ่าน อายุ 1 ชั่วโมง ใช้ได้ครั้งเดียว ขอใหม่แล้วของเดิมถูก invalidate

ที่มา: `db/migrations/00001_foundation.sql:73`

```sql
CREATE TABLE password_reset_tokens (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  token_hash   bytea NOT NULL UNIQUE,
  requested_ip inet,
  expires_at   timestamptz NOT NULL,
  used_at      timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX password_reset_tokens_user_idx ON password_reset_tokens (user_id);
```

### 4.6 `workspaces` ✅

tenant หลัก (หน่วยของลูกค้าเมื่อเป็น SaaS) `plan_code` และ `feature_flags` เตรียมไว้สำหรับ §15 (ค่าเริ่มต้น `self_hosted`)

ที่มา: `db/migrations/00001_foundation.sql:84`

```sql
CREATE TABLE workspaces (
  id            uuid PRIMARY KEY DEFAULT uuidv7(),
  name          text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  slug          text NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(slug) <= 60),
  timezone      text NOT NULL DEFAULT 'Asia/Bangkok',
  locale        text NOT NULL DEFAULT 'th' CHECK (locale IN ('th', 'en')),
  currency      text NOT NULL DEFAULT 'THB' CHECK (currency ~ '^[A-Z]{3}$'),
  plan_code     text NOT NULL DEFAULT 'self_hosted',
  feature_flags jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(feature_flags) = 'object'),
  created_by    uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  deleted_at    timestamptz
);
CREATE UNIQUE INDEX workspaces_slug_active_key ON workspaces (slug) WHERE deleted_at IS NULL;
CREATE TRIGGER workspaces_set_updated_at BEFORE UPDATE ON workspaces FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

### 4.7 `permissions` ✅

catalog ของสิทธิ์ 30 รายการ seed ใน 00002 และต้องตรงกับ `internal/rbac/catalog.go` (ตรวจด้วย `TestCatalogMatchesDatabase`)

ที่มา: `db/migrations/00001_foundation.sql:101`

```sql
CREATE TABLE permissions (
  key            text PRIMARY KEY CHECK (key ~ '^[a-z_]+\.[a-z_]+$'),
  category       text NOT NULL,
  description_th text NOT NULL,
  description_en text NOT NULL
);
```

### 4.8 `roles` ✅

role ระบบ 9 ตัว (`owner`, `admin`, `manager`, `editor`, `content_creator`, `reviewer`, `analyst`, `viewer`, `ai_agent`) มี `workspace_id IS NULL` และแก้ไม่ได้; custom role เป็นของ workspace เดียว (Super Admin ไม่ใช่ role ในตารางนี้ แต่เป็น flag `users.is_super_admin`)

ที่มา: `db/migrations/00001_foundation.sql:109`

```sql
CREATE TABLE roles (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid REFERENCES workspaces (id) ON DELETE CASCADE,
  key          text NOT NULL CHECK (key ~ '^[a-z0-9_]{2,40}$'),
  name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
  description  text NOT NULL DEFAULT '',
  is_system    boolean NOT NULL DEFAULT false,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  CHECK ((is_system AND workspace_id IS NULL) OR (NOT is_system AND workspace_id IS NOT NULL)),
  UNIQUE NULLS NOT DISTINCT (workspace_id, key)
);
CREATE TRIGGER roles_set_updated_at BEFORE UPDATE ON roles FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

### 4.9 `role_permissions` ✅

สิทธิ์ของแต่ละ role (many-to-many)

ที่มา: `db/migrations/00001_foundation.sql:123`

```sql
CREATE TABLE role_permissions (
  role_id        uuid NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
  permission_key text NOT NULL REFERENCES permissions (key) ON DELETE CASCADE,
  PRIMARY KEY (role_id, permission_key)
);
```

### 4.10 `brands` ✅

แบรนด์ภายใต้ workspace (SunnyBooks, Green4Living) `UNIQUE (id, workspace_id)` มีไว้ให้ตารางลูกอ้างอิงแบบ composite FK ค่าตั้งของแบรนด์เก็บใน `jsonb`: `ai_settings` (§7), `publishing_rules` (§6.6), `approval_policy` (§6.9) โครงสร้างกำหนดใน `internal/workspace/brands.go` ลบแบบ soft delete และตั้ง `status = archived`

ที่มา: `db/migrations/00001_foundation.sql:129`

```sql
CREATE TABLE brands (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id     uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  name             text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  slug             text NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(slug) <= 60),
  color            text NOT NULL DEFAULT '#354FCC' CHECK (color ~ '^#[0-9A-Fa-f]{6}$'),
  description      text NOT NULL DEFAULT '',
  timezone         text NOT NULL DEFAULT 'Asia/Bangkok',
  default_language text NOT NULL DEFAULT 'th' CHECK (default_language IN ('th', 'en')),
  status           text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
  guidelines       text NOT NULL DEFAULT '',
  ai_settings      jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(ai_settings) = 'object'),
  publishing_rules jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(publishing_rules) = 'object'),
  approval_policy  jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(approval_policy) = 'object'),
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  deleted_at       timestamptz,
  UNIQUE (id, workspace_id)
);
CREATE UNIQUE INDEX brands_workspace_slug_active_key ON brands (workspace_id, slug) WHERE deleted_at IS NULL;
CREATE TRIGGER brands_set_updated_at BEFORE UPDATE ON brands FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

### 4.11 `websites` ✅

เว็บไซต์ของแบรนด์ (เช่น sunnybooks.com บน Ghost) composite FK รับประกันว่าแบรนด์อยู่ใน workspace เดียวกัน

ที่มา: `db/migrations/00001_foundation.sql:151`

```sql
CREATE TABLE websites (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid NOT NULL,
  brand_id     uuid NOT NULL,
  name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  url          text NOT NULL CHECK (url ~ '^https?://'),
  cms_type     text NOT NULL DEFAULT 'none' CHECK (cms_type IN ('none', 'ghost', 'wordpress', 'custom', 'rss')),
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  deleted_at   timestamptz,
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX websites_brand_idx ON websites (workspace_id, brand_id) WHERE deleted_at IS NULL;
CREATE TRIGGER websites_set_updated_at BEFORE UPDATE ON websites FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

### 4.12 `workspace_members` ✅

สมาชิกของ workspace หนึ่งคนหนึ่ง role `all_brands = false` หมายถึงเห็นเฉพาะแบรนด์ใน `workspace_member_brands` `role_id ON DELETE RESTRICT` กันการลบ role ที่ยังมีคนใช้

ที่มา: `db/migrations/00001_foundation.sql:166`

```sql
CREATE TABLE workspace_members (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  role_id      uuid NOT NULL REFERENCES roles (id) ON DELETE RESTRICT,
  all_brands   boolean NOT NULL DEFAULT true,
  status       text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
  invited_by   uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (workspace_id, user_id),
  UNIQUE (id, workspace_id)
);
CREATE INDEX workspace_members_user_idx ON workspace_members (user_id);
CREATE TRIGGER workspace_members_set_updated_at BEFORE UPDATE ON workspace_members FOR EACH ROW EXECUTE FUNCTION set_updated_at();
```

### 4.13 `workspace_member_brands` ✅

แบรนด์ที่สมาชิกแบบจำกัดเข้าถึงได้ composite FK สองตัวใช้ `workspace_id` ร่วมกัน

ที่มา: `db/migrations/00001_foundation.sql:183`

```sql
CREATE TABLE workspace_member_brands (
  member_id    uuid NOT NULL,
  brand_id     uuid NOT NULL,
  workspace_id uuid NOT NULL,
  PRIMARY KEY (member_id, brand_id),
  FOREIGN KEY (member_id, workspace_id) REFERENCES workspace_members (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE
);
```

### 4.14 `invitations` ✅

คำเชิญทาง e-mail อายุ 7 วัน `token_hash` เป็น SHA-256 ของ token ในลิงก์ เปิดได้ครั้งละหนึ่งคำเชิญต่อ e-mail ต่อ workspace `brand_ids` เป็น array (ไม่มี FK) เพราะแบรนด์อาจถูกลบก่อนรับคำเชิญ ตอนรับระบบกรองเฉพาะแบรนด์ที่ยังอยู่

ที่มา: `db/migrations/00001_foundation.sql:192`

```sql
CREATE TABLE invitations (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  email        text NOT NULL CHECK (email = lower(email)),
  role_id      uuid NOT NULL REFERENCES roles (id) ON DELETE CASCADE,
  all_brands   boolean NOT NULL DEFAULT true,
  brand_ids    uuid[] NOT NULL DEFAULT '{}',
  token_hash   bytea NOT NULL UNIQUE,
  invited_by   uuid REFERENCES users (id) ON DELETE SET NULL,
  expires_at   timestamptz NOT NULL,
  accepted_at  timestamptz,
  revoked_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX invitations_open_email_key ON invitations (workspace_id, email) WHERE accepted_at IS NULL AND revoked_at IS NULL;
```

### 4.15 `api_keys` ✅

API key รูปแบบ `dsk_<prefix>_<secret>` เก็บเฉพาะ `prefix` (สำหรับค้นหา) และ SHA-256 ของ secret `brand_ids` NULL = ทุกแบรนด์ (แต่ยังถูกตัดด้วยแบรนด์ของผู้สร้าง) `is_ai_agent` ห้ามมี scope approve/publish/จัดการทีม

ที่มา: `db/migrations/00001_foundation.sql:208`

```sql
CREATE TABLE api_keys (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
  prefix       text NOT NULL UNIQUE,
  secret_hash  bytea NOT NULL,
  scopes       text[] NOT NULL CHECK (cardinality(scopes) > 0),
  brand_ids    uuid[],
  is_ai_agent  boolean NOT NULL DEFAULT false,
  created_by   uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  expires_at   timestamptz,
  last_used_at timestamptz,
  revoked_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX api_keys_workspace_idx ON api_keys (workspace_id);
```

### 4.16 `audit_logs` ✅

Activity log append-only เขียนใน transaction เดียวกับการเปลี่ยนแปลง `metadata` ถูก redact key ที่อ่อนไหว (`internal/audit/audit.go`) `workspace_id` NULL ได้สำหรับเหตุการณ์ระดับบัญชี (login, reset) pagination ใช้ `id` (UUIDv7) เป็น cursor

ที่มา: `db/migrations/00001_foundation.sql:225`

```sql
CREATE TABLE audit_logs (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id     uuid REFERENCES workspaces (id) ON DELETE CASCADE,
  brand_id         uuid,
  actor_type       text NOT NULL CHECK (actor_type IN ('user', 'api_key', 'system')),
  actor_user_id    uuid REFERENCES users (id) ON DELETE SET NULL,
  actor_api_key_id uuid REFERENCES api_keys (id) ON DELETE SET NULL,
  action           text NOT NULL,
  target_type      text NOT NULL DEFAULT '',
  target_id        text NOT NULL DEFAULT '',
  ip               inet,
  user_agent       text NOT NULL DEFAULT '',
  request_id       text NOT NULL DEFAULT '',
  metadata         jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_workspace_created_idx ON audit_logs (workspace_id, created_at DESC, id DESC);
CREATE INDEX audit_logs_actor_user_idx ON audit_logs (actor_user_id, created_at DESC);
CREATE INDEX audit_logs_created_idx ON audit_logs (created_at);
```

### 4.17 `idempotency_keys` ✅

store ของ `Idempotency-Key` (24 ชั่วโมง) `scope` = `user:<id>` หรือ `key:<api_key_id>` `request_hash` = SHA-256 ของ method+path+body response ที่มี secret ไม่ถูกเก็บ (`response_body` = NULL และ `response_headers.sensitive = true`)

ที่มา: `db/migrations/00001_foundation.sql:245`

```sql
CREATE TABLE idempotency_keys (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  scope            text NOT NULL,
  key              text NOT NULL CHECK (char_length(key) BETWEEN 8 AND 255),
  method           text NOT NULL,
  path             text NOT NULL,
  request_hash     bytea NOT NULL,
  state            text NOT NULL DEFAULT 'in_progress' CHECK (state IN ('in_progress', 'completed')),
  status_code      integer,
  response_body    bytea,
  response_headers jsonb,
  created_at       timestamptz NOT NULL DEFAULT now(),
  expires_at       timestamptz NOT NULL,
  UNIQUE (scope, key)
);
CREATE INDEX idempotency_keys_expires_idx ON idempotency_keys (expires_at);
```

### 4.18 `outbox_events` ✅

transactional outbox `payload` ของ e-mail ถูกเข้ารหัสทั้งก้อน (`{"ciphertext": ...}`) สถานะ `pending → dispatched → processed` หรือ `dead`

ที่มา: `db/migrations/00001_foundation.sql:263`

```sql
CREATE TABLE outbox_events (
  id            uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id  uuid REFERENCES workspaces (id) ON DELETE CASCADE,
  topic         text NOT NULL,
  payload       jsonb NOT NULL,
  status        text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'dispatched', 'processed', 'dead')),
  attempts      integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  available_at  timestamptz NOT NULL DEFAULT now(),
  dispatched_at timestamptz,
  processed_at  timestamptz,
  last_error    text,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX outbox_events_pending_idx ON outbox_events (available_at) WHERE status = 'pending';
CREATE INDEX outbox_events_dispatched_idx ON outbox_events (dispatched_at) WHERE status = 'dispatched';
```

### 4.19 `system_settings` ✅

ค่าตั้งระดับระบบแบบ key/value (ยังไม่มี endpoint ใช้ใน Phase 1)

ที่มา: `db/migrations/00001_foundation.sql:279`

```sql
CREATE TABLE system_settings (
  key        text PRIMARY KEY,
  value      jsonb NOT NULL,
  updated_by uuid REFERENCES users (id) ON DELETE SET NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);
```

### 4.20 ข้อมูล seed (`00002_rbac_seed.sql`) ✅

| Role | สิทธิ์ (สรุป) |
|---|---|
| `owner` | ทั้ง 30 สิทธิ์ |
| `admin` | ทั้งหมด ยกเว้น `workspace.delete`, `billing.manage` |
| `manager` | workspace.read, members.read, brands.*, websites.manage, social_accounts.*, posts.* (รวม approve/publish/delete), queue.control, media.*, campaigns.manage, analytics.read, ai.use, automation.*, audit.read |
| `editor` | workspace.read, members.read, brands.read, social_accounts.read, posts.read/draft/schedule/delete, media.*, campaigns.manage, analytics.read, ai.use, automation.read |
| `content_creator` | workspace.read, brands.read, social_accounts.read, posts.read/draft, media.*, ai.use |
| `reviewer` | workspace.read, brands.read, social_accounts.read, posts.read/approve, media.read, analytics.read |
| `analyst` | workspace.read, brands.read, social_accounts.read, posts.read, media.read, analytics.read |
| `viewer` | workspace.read, brands.read, social_accounts.read, posts.read, media.read |
| `ai_agent` | workspace.read, brands.read, social_accounts.read, posts.read/draft, media.read/manage, analytics.read, ai.use, automation.read (ไม่มี approve/publish/delete/queue.control) |

รายการสิทธิ์ 30 รายการ: `workspace.read`, `workspace.manage`, `workspace.delete`, `members.read`, `members.manage`, `roles.manage`, `brands.read`, `brands.manage`, `websites.manage`, `social_accounts.read`, `social_accounts.manage`, `posts.read`, `posts.draft`, `posts.schedule`, `posts.approve`, `posts.publish`, `posts.delete`, `queue.control`, `media.read`, `media.manage`, `campaigns.manage`, `analytics.read`, `ai.use`, `automation.read`, `automation.manage`, `integrations.manage`, `api_keys.manage`, `audit.read`, `settings.manage`, `billing.manage`

> ตารางในเฟสถัดไปจะเพิ่มสิทธิ์ใหม่ผ่าน migration ใหม่เท่านั้น (เช่น `templates.manage`, `notifications.read` ถ้าจำเป็น) และต้องอัปเดต `internal/rbac/catalog.go` ให้ตรงกัน

---
## 5. ตารางที่วางแผน: Social และ Publishing

> ⏳ ทั้งหัวข้อ DDL ด้านล่างเป็นแบบร่างสำหรับ migration ในอนาคต (ยังไม่มีในฐานข้อมูล) ทุกตารางใช้ trigger `set_updated_at()` ที่มีอยู่แล้วถ้ามีคอลัมน์ `updated_at` (ละไว้ในตัวอย่างเพื่อความกระชับ)

### 5.1 `social_accounts` ⏳ Phase 2 (`00003_social_accounts`)

บัญชีโซเชียลที่เชื่อมต่อ หนึ่งบัญชีเป็นของ **แบรนด์เดียว** (unique ต่อ workspace + provider + external id) จึงเอาบัญชีเดียวไปผูกสองแบรนด์ไม่ได้ `publish_mode = validate_only` เป็นค่าเริ่มต้น (ARCHITECTURE ADR-016) provider `mock` ใช้ได้เฉพาะนอก production (บังคับในโค้ด เพราะ CHECK มองไม่เห็น environment)

```sql
CREATE TABLE social_accounts (
  id                  uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id        uuid NOT NULL,
  brand_id            uuid NOT NULL,
  provider            text NOT NULL CHECK (provider IN ('facebook_page', 'instagram', 'threads', 'x', 'tiktok', 'youtube', 'linkedin',
                                                       'pinterest', 'line_oa', 'google_business', 'bluesky', 'mastodon', 'mock')),
  external_account_id text NOT NULL,                 -- page id, ig user id, channel id, DID, acct@instance ...
  instance_url        text CHECK (instance_url IS NULL OR instance_url ~ '^https://'), -- Mastodon instance / Bluesky PDS
  display_name        text NOT NULL CHECK (char_length(display_name) BETWEEN 1 AND 200),
  username            text,
  avatar_url          text,
  account_type        text,                          -- business | creator | page | organization | person (provider specific)
  status              text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'needs_reconnect', 'rate_limited', 'disabled', 'error')),
  publish_mode        text NOT NULL DEFAULT 'validate_only' CHECK (publish_mode IN ('validate_only', 'live')),
  capability_flags    jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(capability_flags) = 'object'), -- e.g. {"tiktok.direct_post_audited": false}
  timezone            text,                          -- optional override of the brand timezone
  rate_limited_until  timestamptz,
  last_validated_at   timestamptz,
  last_error_code     text,
  connected_by        uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  deleted_at          timestamptz,
  UNIQUE (id, workspace_id),
  UNIQUE (id, brand_id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX social_accounts_external_active_key ON social_accounts (workspace_id, provider, external_account_id) WHERE deleted_at IS NULL;
CREATE INDEX social_accounts_brand_idx ON social_accounts (workspace_id, brand_id) WHERE deleted_at IS NULL;
```

### 5.2 `social_credentials` ⏳ Phase 2 (mock) / Phase 3 (จริง 🔑)

token ของแพลตฟอร์ม แยกตารางจาก `social_accounts` เพื่อให้ query ทั่วไปไม่แตะ ciphertext และจำกัดสิทธิ์อ่านได้ ทุกคอลัมน์ `_enc` เป็น ciphertext ของ keyring พร้อม AAD `social_credential:<social_account_id>:<field>` (ARCHITECTURE ADR-007) การ refresh ทำภายใต้ `SELECT ... FOR UPDATE` ของแถวนี้

```sql
CREATE TABLE social_credentials (
  id                 uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id       uuid NOT NULL,
  social_account_id  uuid NOT NULL UNIQUE,
  auth_type          text NOT NULL CHECK (auth_type IN ('oauth2', 'oauth2_dpop', 'channel_token', 'app_password', 'mock')),
  access_token_enc   text,
  refresh_token_enc  text,
  extra_enc          text,                  -- page token, DPoP private key, LINE channel secret, Mastodon client secret
  scopes             text[] NOT NULL DEFAULT '{}',
  expires_at         timestamptz,           -- access token expiry (NULL = does not expire per provider docs)
  refresh_expires_at timestamptz,
  last_refreshed_at  timestamptz,
  refresh_failures   integer NOT NULL DEFAULT 0 CHECK (refresh_failures >= 0),
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (social_account_id, workspace_id) REFERENCES social_accounts (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX social_credentials_expiry_idx ON social_credentials (expires_at) WHERE expires_at IS NOT NULL;
```

### 5.3 `social_account_locks` ⏳ Phase 2

lease lock ต่อบัญชี (ARCHITECTURE ADR-017) ไม่มี `workspace_id` เพราะเป็นข้อมูลภายในของ worker ที่ผูกกับบัญชีผ่าน FK ไม่ถูกอ่านจาก API

```sql
CREATE TABLE social_account_locks (
  social_account_id uuid PRIMARY KEY REFERENCES social_accounts (id) ON DELETE CASCADE,
  holder            text NOT NULL,          -- worker id (hostname:pid:uuid)
  fencing_token     bigint NOT NULL DEFAULT 0,
  lease_until       timestamptz NOT NULL,
  acquired_at       timestamptz NOT NULL DEFAULT now()
);
-- acquire: INSERT ... ON CONFLICT (social_account_id) DO UPDATE
--          SET holder = EXCLUDED.holder, fencing_token = social_account_locks.fencing_token + 1, lease_until = now() + interval '2 minutes'
--          WHERE social_account_locks.lease_until < now() RETURNING fencing_token;
```

### 5.4 `campaigns` และ `content_templates` ⏳ Phase 2 (`00005_posts`)

```sql
CREATE TABLE campaigns (
  id            uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id  uuid NOT NULL,
  brand_id      uuid NOT NULL,
  name          text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  description   text NOT NULL DEFAULT '',
  color         text NOT NULL DEFAULT '#354FCC' CHECK (color ~ '^#[0-9A-Fa-f]{6}$'),
  status        text NOT NULL DEFAULT 'active' CHECK (status IN ('planned', 'active', 'completed', 'archived')),
  starts_on     date,
  ends_on       date,
  utm_campaign  text,
  created_by    uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  deleted_at    timestamptz,
  CHECK (starts_on IS NULL OR ends_on IS NULL OR ends_on >= starts_on),
  UNIQUE (id, brand_id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX campaigns_brand_idx ON campaigns (workspace_id, brand_id) WHERE deleted_at IS NULL;

CREATE TABLE content_templates (
  id                 uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id       uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  brand_id           uuid,                  -- NULL = shared by every brand of the workspace
  name               text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  body               text NOT NULL,         -- may contain {{article_title}}, {{deadline_th}} placeholders
  platform_overrides jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(platform_overrides) = 'object'),
  hashtags           text[] NOT NULL DEFAULT '{}',
  created_by         uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  deleted_at         timestamptz,
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE -- MATCH SIMPLE: skipped when brand_id IS NULL
);
CREATE UNIQUE INDEX content_templates_name_key ON content_templates (workspace_id, brand_id, lower(name)) NULLS NOT DISTINCT WHERE deleted_at IS NULL;
```

### 5.5 `posts` ⏳ Phase 2

สถานะ 14 ค่าตาม MASTER_PROMPT §6.7 (state machine อยู่ใน [ARCHITECTURE.md](ARCHITECTURE.md#82-state-machine-ของโพสต์-14-สถานะตาม-67)) `approved_version_id` ชี้ version ที่ได้รับอนุมัติ ถ้า `current_version_id <> approved_version_id` แปลว่ามีการแก้หลังอนุมัติและต้องอนุมัติใหม่ตาม policy (§6.9) `lock_version` ใช้ optimistic concurrency ของ auto-save

```sql
CREATE TABLE posts (
  id                    uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id          uuid NOT NULL,
  brand_id              uuid NOT NULL,
  campaign_id           uuid,
  article_id            uuid,              -- FK added in 00010_integrations
  title                 text NOT NULL DEFAULT '' CHECK (char_length(title) <= 200), -- internal label
  content_kind          text NOT NULL DEFAULT 'feed' CHECK (content_kind IN ('feed', 'reel', 'story', 'poster', 'carousel', 'video', 'text')),
  status                text NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'PENDING_REVIEW', 'APPROVED', 'REJECTED', 'SCHEDULED', 'QUEUED',
                          'PROCESSING', 'PUBLISHED', 'PARTIALLY_PUBLISHED', 'FAILED', 'UNKNOWN', 'CANCELLED', 'EXPIRED', 'PAUSED')),
  status_reason         text,
  status_changed_at     timestamptz NOT NULL DEFAULT now(),
  current_version_id    uuid,              -- FK added after post_versions (DEFERRABLE INITIALLY DEFERRED)
  approved_version_id   uuid,
  expires_at            timestamptz,       -- content must not be published after this instant (e.g. application closed)
  source                text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'duplicate', 'template', 'cms', 'automation', 'mcp', 'api', 'recurring')),
  duplicated_from       uuid,
  created_by_type       text NOT NULL CHECK (created_by_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  created_by_user_id    uuid REFERENCES users (id) ON DELETE SET NULL,
  created_by_api_key_id uuid REFERENCES api_keys (id) ON DELETE SET NULL,
  first_published_at    timestamptz,
  lock_version          integer NOT NULL DEFAULT 0,
  created_at            timestamptz NOT NULL DEFAULT now(),
  updated_at            timestamptz NOT NULL DEFAULT now(),
  deleted_at            timestamptz,
  UNIQUE (id, workspace_id),
  UNIQUE (id, brand_id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (campaign_id, brand_id, workspace_id) REFERENCES campaigns (id, brand_id, workspace_id) ON DELETE SET NULL (campaign_id),
  FOREIGN KEY (duplicated_from, workspace_id) REFERENCES posts (id, workspace_id) ON DELETE SET NULL (duplicated_from)
);
CREATE INDEX posts_brand_status_idx ON posts (workspace_id, brand_id, status, status_changed_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX posts_campaign_idx ON posts (campaign_id) WHERE campaign_id IS NOT NULL;
CREATE INDEX posts_article_idx ON posts (article_id) WHERE article_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX posts_expiring_idx ON posts (expires_at) WHERE expires_at IS NOT NULL AND status IN ('SCHEDULED', 'QUEUED', 'PAUSED');
```

### 5.6 `post_versions` ⏳ Phase 2 (append-only)

ทุกการแก้เนื้อหา สื่อ ลิงก์ first comment หรือบัญชีปลายทาง สร้าง version ใหม่ `content_hash` = SHA-256 ของ canonical JSON (แคปชันกลาง, override รายแพลตฟอร์ม, media id ตามลำดับ, รายการบัญชีปลายทาง, ลิงก์, first comment) ใช้ผูก approval และตรวจโพสต์ซ้ำ

```sql
CREATE TABLE post_versions (
  id                    uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id          uuid NOT NULL,
  brand_id              uuid NOT NULL,
  post_id               uuid NOT NULL,
  version_no            integer NOT NULL CHECK (version_no >= 1),
  caption               text NOT NULL DEFAULT '' CHECK (char_length(caption) <= 70000),
  first_comment         text NOT NULL DEFAULT '',
  link_url              text CHECK (link_url IS NULL OR link_url ~ '^https?://'),
  utm                   jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(utm) = 'object'),
  hashtags              text[] NOT NULL DEFAULT '{}',
  platform_overrides    jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(platform_overrides) = 'object'), -- {"instagram":{"caption":"..."}}
  content_hash          bytea NOT NULL,
  change_note           text NOT NULL DEFAULT '',
  created_by_type       text NOT NULL CHECK (created_by_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  created_by_user_id    uuid REFERENCES users (id) ON DELETE SET NULL,
  created_by_api_key_id uuid REFERENCES api_keys (id) ON DELETE SET NULL,
  created_at            timestamptz NOT NULL DEFAULT now(),
  UNIQUE (post_id, version_no),
  UNIQUE (id, brand_id, workspace_id),
  UNIQUE (id, post_id, brand_id, workspace_id),
  FOREIGN KEY (post_id, brand_id, workspace_id) REFERENCES posts (id, brand_id, workspace_id) ON DELETE CASCADE
);
-- Immutability: a BEFORE UPDATE trigger raises an exception (versions are never edited).
ALTER TABLE posts ADD FOREIGN KEY (current_version_id, id, brand_id, workspace_id)
  REFERENCES post_versions (id, post_id, brand_id, workspace_id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE posts ADD FOREIGN KEY (approved_version_id, id, brand_id, workspace_id)
  REFERENCES post_versions (id, post_id, brand_id, workspace_id) DEFERRABLE INITIALLY DEFERRED;
```

### 5.7 `post_targets` ⏳ Phase 2

หนึ่งแถวต่อ (version, บัญชีปลายทาง) เก็บสถานะแยกตามบัญชี (§6.7) ใช้สถานะชุดเดียวกับโพสต์ยกเว้น `PARTIALLY_PUBLISHED` composite FK ทั้งสามตัวใช้ `brand_id` คอลัมน์เดียวกัน DB จึงรับประกันว่า **โพสต์ เวอร์ชัน และบัญชีปลายทางเป็นของแบรนด์เดียวกัน**

```sql
CREATE TABLE post_targets (
  id                     uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id           uuid NOT NULL,
  brand_id               uuid NOT NULL,
  post_id                uuid NOT NULL,
  post_version_id        uuid NOT NULL,
  social_account_id      uuid NOT NULL,
  provider               text NOT NULL,     -- denormalized from social_accounts for filtering
  content_format         text NOT NULL DEFAULT 'feed' CHECK (content_format IN ('feed', 'reel', 'story', 'carousel', 'video', 'short', 'text', 'pin', 'broadcast')),
  caption_override       text,
  first_comment_override text,
  options                jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(options) = 'object'), -- board_id, privacy_level, title ...
  status                 text NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'PENDING_REVIEW', 'APPROVED', 'REJECTED', 'SCHEDULED', 'QUEUED',
                           'PROCESSING', 'PUBLISHED', 'FAILED', 'UNKNOWN', 'CANCELLED', 'EXPIRED', 'PAUSED')),
  status_reason          text,
  scheduled_at           timestamptz,
  external_post_id       text,
  external_url           text,
  published_at           timestamptz,
  attempt_count          integer NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
  last_error_code        text,
  last_error_message     text,              -- platform message, redacted
  created_at             timestamptz NOT NULL DEFAULT now(),
  updated_at             timestamptz NOT NULL DEFAULT now(),
  UNIQUE (post_version_id, social_account_id),
  UNIQUE (id, workspace_id),
  UNIQUE (id, social_account_id, brand_id, workspace_id),
  CHECK (status <> 'PUBLISHED' OR external_post_id IS NOT NULL OR external_url IS NOT NULL),
  FOREIGN KEY (post_version_id, post_id, brand_id, workspace_id) REFERENCES post_versions (id, post_id, brand_id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (social_account_id, brand_id, workspace_id) REFERENCES social_accounts (id, brand_id, workspace_id) ON DELETE RESTRICT
);
CREATE INDEX post_targets_post_idx ON post_targets (post_id);
CREATE INDEX post_targets_account_active_idx ON post_targets (social_account_id, scheduled_at) WHERE status IN ('SCHEDULED', 'QUEUED', 'PROCESSING', 'PAUSED');
CREATE INDEX post_targets_failed_idx ON post_targets (workspace_id, updated_at DESC) WHERE status IN ('FAILED', 'UNKNOWN');
CREATE UNIQUE INDEX post_targets_external_key ON post_targets (social_account_id, external_post_id) WHERE external_post_id IS NOT NULL;
```

### 5.8 `post_media` ⏳ Phase 2

```sql
CREATE TABLE post_media (
  id                       uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id             uuid NOT NULL,
  brand_id                 uuid NOT NULL,
  post_version_id          uuid NOT NULL,
  media_asset_id           uuid NOT NULL,
  target_social_account_id uuid,             -- NULL = used by every target of the version
  position                 smallint NOT NULL CHECK (position BETWEEN 0 AND 34),
  alt_text                 text NOT NULL DEFAULT '',
  crop                     jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(crop) = 'object'), -- {"preset":"1080x1350"}
  created_at               timestamptz NOT NULL DEFAULT now(),
  UNIQUE NULLS NOT DISTINCT (post_version_id, target_social_account_id, position),
  FOREIGN KEY (post_version_id, brand_id, workspace_id) REFERENCES post_versions (id, brand_id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (media_asset_id, brand_id, workspace_id) REFERENCES media_assets (id, brand_id, workspace_id) ON DELETE RESTRICT
);
CREATE INDEX post_media_asset_idx ON post_media (media_asset_id); -- media usage history
```

### 5.9 `publishing_jobs` ⏳ Phase 2 (`00007_publishing`)

คิวถาวร (persistent queue) ของการเผยแพร่ เป็นความจริงของสถานะงาน Redis เป็นแค่ตัวส่ง (§6.7) `provider_idempotency_key` คงที่ตลอดทุก attempt ของเจตนาเดียวกัน ใช้ส่งเป็น `Idempotency-Key` (X, Mastodon) / `X-Line-Retry-Key` (LINE) หรือเป็น seed ของ `rkey` (Bluesky)

```sql
CREATE TABLE publishing_jobs (
  id                       uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id             uuid NOT NULL,
  brand_id                 uuid NOT NULL,
  post_target_id           uuid NOT NULL,
  social_account_id        uuid NOT NULL,
  kind                     text NOT NULL DEFAULT 'publish' CHECK (kind IN ('publish', 'first_comment', 'delete', 'reconcile', 'metrics')),
  status                   text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'dispatched', 'running', 'retry_wait', 'reconciling',
                             'succeeded', 'failed', 'dead', 'cancelled')),
  run_at                   timestamptz NOT NULL,
  priority                 smallint NOT NULL DEFAULT 0 CHECK (priority BETWEEN -10 AND 10),
  attempt_count            integer NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
  max_attempts             integer NOT NULL DEFAULT 6 CHECK (max_attempts >= 1),
  provider_idempotency_key text NOT NULL,
  locked_by                text,
  locked_until             timestamptz,
  fencing_token            bigint,
  dispatched_at            timestamptz,
  started_at               timestamptz,
  finished_at              timestamptz,
  last_error_kind          text CHECK (last_error_kind IN ('retryable', 'rate_limited', 'auth_expired', 'permanent', 'unknown')),
  last_error_code          text,
  last_error_message       text,
  created_by_type          text NOT NULL CHECK (created_by_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  created_by_user_id       uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at               timestamptz NOT NULL DEFAULT now(),
  updated_at               timestamptz NOT NULL DEFAULT now(),
  UNIQUE (id, workspace_id),
  FOREIGN KEY (post_target_id, social_account_id, brand_id, workspace_id)
    REFERENCES post_targets (id, social_account_id, brand_id, workspace_id) ON DELETE CASCADE
);
-- due jobs (the dispatcher claims with FOR UPDATE SKIP LOCKED)
CREATE INDEX publishing_jobs_due_idx ON publishing_jobs (run_at, priority DESC) WHERE status IN ('queued', 'retry_wait');
-- recovery of jobs whose worker died (lease expired)
CREATE INDEX publishing_jobs_stale_idx ON publishing_jobs (locked_until) WHERE status IN ('dispatched', 'running', 'reconciling');
-- at most one open job per target and kind
CREATE UNIQUE INDEX publishing_jobs_open_key ON publishing_jobs (post_target_id, kind)
  WHERE status NOT IN ('succeeded', 'failed', 'dead', 'cancelled');
CREATE UNIQUE INDEX publishing_jobs_provider_key ON publishing_jobs (social_account_id, provider_idempotency_key);
-- dead letter view
CREATE INDEX publishing_jobs_dead_idx ON publishing_jobs (workspace_id, finished_at DESC) WHERE status = 'dead';
```

### 5.10 `publishing_attempts` ⏳ Phase 2 (append-only ยกเว้นผลลัพธ์)

insert **ก่อน** เรียก provider (write-ahead) แล้วอัปเดตผลเมื่อจบ `idempotency_key` UNIQUE (`<job_id>:<attempt_no>`) กันไม่ให้ worker สองตัวเริ่ม attempt เดียวกัน `provider_state` เก็บ checkpoint (container id, upload session URI, publish_id, rkey) สำหรับ reconcile

```sql
CREATE TABLE publishing_attempts (
  id                  uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id        uuid NOT NULL,
  publishing_job_id   uuid NOT NULL,
  attempt_no          integer NOT NULL CHECK (attempt_no >= 1),
  idempotency_key     text NOT NULL UNIQUE,
  worker_id           text NOT NULL,
  fencing_token       bigint NOT NULL,
  request_hash        bytea NOT NULL,          -- sha256 of the normalized payload sent to the provider
  provider_state      jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(provider_state) = 'object'),
  outcome             text NOT NULL DEFAULT 'in_flight' CHECK (outcome IN ('in_flight', 'succeeded', 'retryable', 'rate_limited', 'auth_expired',
                        'permanent', 'unknown', 'reconciled_published', 'reconciled_not_found', 'resolved_manually', 'abandoned')),
  http_status         integer,
  error_code          text,
  error_message       text,                    -- redacted, never contains tokens
  retry_after_seconds integer CHECK (retry_after_seconds IS NULL OR retry_after_seconds >= 0),
  external_post_id    text,
  external_url        text,
  started_at          timestamptz NOT NULL DEFAULT now(),
  finished_at         timestamptz,
  UNIQUE (publishing_job_id, attempt_no),
  FOREIGN KEY (publishing_job_id, workspace_id) REFERENCES publishing_jobs (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX publishing_attempts_open_idx ON publishing_attempts (started_at) WHERE outcome IN ('in_flight', 'unknown');
```

### 5.11 `publishing_logs` ⏳ Phase 2 (append-only)

```sql
CREATE TABLE publishing_logs (
  id                    uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id          uuid NOT NULL,
  publishing_job_id     uuid NOT NULL,
  publishing_attempt_id uuid REFERENCES publishing_attempts (id) ON DELETE CASCADE,
  level                 text NOT NULL CHECK (level IN ('debug', 'info', 'warn', 'error')),
  step                  text NOT NULL CHECK (step IN ('claim', 'lock', 'recheck', 'token_refresh', 'rate_check', 'upload', 'container',
                          'publish', 'first_comment', 'reconcile', 'release')),
  message               text NOT NULL,
  data                  jsonb NOT NULL DEFAULT '{}'::jsonb,  -- redacted; tokens are never written here
  created_at            timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (publishing_job_id, workspace_id) REFERENCES publishing_jobs (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX publishing_logs_job_idx ON publishing_logs (publishing_job_id, created_at);
CREATE INDEX publishing_logs_created_idx ON publishing_logs (created_at); -- retention
```

---
## 6. ตารางที่วางแผน: Media, Campaign, Approval, Scheduling

### 6.1 `media_folders` ⏳ Phase 2 (`00004_media`)

```sql
CREATE TABLE media_folders (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid NOT NULL,
  brand_id     uuid NOT NULL,
  parent_id    uuid,
  name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120 AND name !~ '[/\\]'),
  created_by   uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  deleted_at   timestamptz,
  UNIQUE (id, brand_id, workspace_id),
  CHECK (parent_id IS NULL OR parent_id <> id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (parent_id, brand_id, workspace_id) REFERENCES media_folders (id, brand_id, workspace_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX media_folders_name_key ON media_folders (brand_id, parent_id, lower(name)) NULLS NOT DISTINCT WHERE deleted_at IS NULL;
-- cycle prevention (A -> B -> A) is checked in Go before re-parenting
```

### 6.2 `media_assets` ⏳ Phase 2

ไฟล์สื่อของแบรนด์ (Brand-specific Media Library §6.8) `storage_key` เป็น object key ใน bucket (`posters/YYYY-MM/...` ฯลฯ) ไม่เก็บ URL ที่เซ็นแล้ว `variants` เก็บ key ของขนาดต่าง ๆ (1080×1350, 1080×1080, 1080×1920, 1600×900, custom) และ thumbnail

```sql
CREATE TABLE media_assets (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id     uuid NOT NULL,
  brand_id         uuid NOT NULL,
  folder_id        uuid,
  kind             text NOT NULL CHECK (kind IN ('image', 'video', 'gif')),
  purpose          text NOT NULL DEFAULT 'image' CHECK (purpose IN ('poster', 'reel', 'image', 'video', 'thumbnail')),
  status           text NOT NULL DEFAULT 'uploading' CHECK (status IN ('uploading', 'processing', 'ready', 'failed', 'quarantined')),
  storage_driver   text NOT NULL CHECK (storage_driver IN ('s3', 'r2', 'local')),
  bucket           text NOT NULL,
  storage_key      text NOT NULL,
  original_name    text NOT NULL DEFAULT '',
  mime_type        text NOT NULL,            -- detected from magic bytes, not from the client
  size_bytes       bigint NOT NULL CHECK (size_bytes > 0),
  width            integer CHECK (width IS NULL OR width > 0),
  height           integer CHECK (height IS NULL OR height > 0),
  duration_ms      integer CHECK (duration_ms IS NULL OR duration_ms >= 0),
  sha256           bytea,
  phash            bigint,                   -- perceptual hash for near-duplicate detection
  duplicate_of     uuid,
  alt_text         text NOT NULL DEFAULT '',
  tags             text[] NOT NULL DEFAULT '{}',
  metadata         jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(metadata) = 'object'), -- ffprobe summary, EXIF removed
  variants         jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(variants) = 'object'),
  processing_error text,
  uploaded_by      uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  deleted_at       timestamptz,
  UNIQUE (id, brand_id, workspace_id),
  UNIQUE (bucket, storage_key),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (folder_id, brand_id, workspace_id) REFERENCES media_folders (id, brand_id, workspace_id) ON DELETE SET NULL (folder_id),
  FOREIGN KEY (duplicate_of, brand_id, workspace_id) REFERENCES media_assets (id, brand_id, workspace_id) ON DELETE SET NULL (duplicate_of)
);
CREATE INDEX media_assets_brand_idx ON media_assets (workspace_id, brand_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX media_assets_sha_idx ON media_assets (brand_id, sha256) WHERE sha256 IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX media_assets_tags_idx ON media_assets USING gin (tags);
CREATE INDEX media_assets_search_idx ON media_assets USING gin (to_tsvector('simple', original_name || ' ' || alt_text));
```

### 6.3 `approval_requests` ⏳ Phase 2 (`00008_approval`)

คำขออนุมัติผูกกับ **version** และ `content_hash` (§6.9 "Approval ต้องผูกกับ Content Version") ถ้าโพสต์ถูกแก้หลังอนุมัติ ระบบสร้าง version ใหม่และ request ใหม่ตาม policy ส่วน request เดิมเปลี่ยนเป็น `superseded` `submitted_by_*` ใช้ตรวจกฎ "AI Agent ไม่สามารถอนุมัติงานของตัวเอง"

```sql
CREATE TABLE approval_requests (
  id                      uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id            uuid NOT NULL,
  brand_id                uuid NOT NULL,
  post_id                 uuid NOT NULL,
  post_version_id         uuid NOT NULL,
  content_hash            bytea NOT NULL,
  policy_snapshot         jsonb NOT NULL CHECK (jsonb_typeof(policy_snapshot) = 'object'), -- brands.approval_policy at submit time
  risk_level              text NOT NULL DEFAULT 'normal' CHECK (risk_level IN ('low', 'normal', 'high')),
  levels_required         smallint NOT NULL DEFAULT 1 CHECK (levels_required BETWEEN 0 AND 5),
  levels_approved         smallint NOT NULL DEFAULT 0 CHECK (levels_approved >= 0),
  status                  text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'changes_requested', 'superseded', 'revoked', 'cancelled')),
  submitted_by_type       text NOT NULL CHECK (submitted_by_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  submitted_by_user_id    uuid REFERENCES users (id) ON DELETE SET NULL,
  submitted_by_api_key_id uuid REFERENCES api_keys (id) ON DELETE SET NULL,
  submitted_at            timestamptz NOT NULL DEFAULT now(),
  due_at                  timestamptz,
  decided_at              timestamptz,
  created_at              timestamptz NOT NULL DEFAULT now(),
  updated_at              timestamptz NOT NULL DEFAULT now(),
  UNIQUE (id, workspace_id),
  CHECK (levels_approved <= levels_required),
  FOREIGN KEY (post_version_id, post_id, brand_id, workspace_id) REFERENCES post_versions (id, post_id, brand_id, workspace_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX approval_requests_open_key ON approval_requests (post_id) WHERE status = 'pending';
CREATE INDEX approval_requests_pending_idx ON approval_requests (workspace_id, brand_id, submitted_at) WHERE status = 'pending';
```

### 6.4 `approval_history` ⏳ Phase 2 (append-only)

```sql
CREATE TABLE approval_history (
  id                  uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id        uuid NOT NULL,
  approval_request_id uuid NOT NULL,
  level               smallint NOT NULL DEFAULT 1 CHECK (level BETWEEN 1 AND 5),
  action              text NOT NULL CHECK (action IN ('submitted', 'approved', 'rejected', 'changes_requested', 'commented', 'revoked', 'auto_approved', 'superseded')),
  comment             text NOT NULL DEFAULT '' CHECK (char_length(comment) <= 4000),
  actor_type          text NOT NULL CHECK (actor_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  actor_user_id       uuid REFERENCES users (id) ON DELETE SET NULL,
  actor_api_key_id    uuid REFERENCES api_keys (id) ON DELETE SET NULL,
  via                 text NOT NULL DEFAULT 'web' CHECK (via IN ('web', 'api', 'mcp', 'automation')), -- "Approval via ChatGPT" = mcp
  content_hash        bytea NOT NULL,      -- the exact content the actor saw
  created_at          timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (approval_request_id, workspace_id) REFERENCES approval_requests (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX approval_history_request_idx ON approval_history (approval_request_id, created_at);
-- One actor cannot approve the same level twice: enforced in Go; a self-approval check rejects
-- approved_by = submitted_by when submitted_by_type is api_key/mcp_oauth flagged as AI agent (policy allow_ai_self_approval=false by default).
```

### 6.5 `posting_rules` ⏳ Phase 2 (`00006_scheduling`)

กฎการตั้งเวลาต่อแบรนด์ (`social_account_id IS NULL`) หรือต่อบัญชี (override) ค่าเริ่มต้นมาจาก `brands.publishing_rules` (✅ มีแล้ว) เมื่อสร้างตารางนี้ migration จะคัดลอกค่าจาก jsonb เข้ามาเป็นแถว default ของแต่ละแบรนด์

```sql
CREATE TABLE posting_rules (
  id                     uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id           uuid NOT NULL,
  brand_id               uuid NOT NULL,
  social_account_id      uuid,               -- NULL = brand default
  timezone               text NOT NULL DEFAULT 'Asia/Bangkok', -- IANA, validated in Go
  min_interval_minutes   integer NOT NULL DEFAULT 120 CHECK (min_interval_minutes BETWEEN 0 AND 10080),
  daily_post_limit       integer NOT NULL DEFAULT 0 CHECK (daily_post_limit BETWEEN 0 AND 1000), -- 0 = unlimited
  reels_min_lead_minutes integer NOT NULL DEFAULT 45 CHECK (reels_min_lead_minutes BETWEEN 0 AND 10080),
  duplicate_window_days  integer NOT NULL DEFAULT 30 CHECK (duplicate_window_days BETWEEN 0 AND 365),
  block_expired_content  boolean NOT NULL DEFAULT true,
  blackouts              jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(blackouts) = 'array'),  -- [{"weekday":[0,6],"from":"22:00","to":"07:00"}]
  holidays               date[] NOT NULL DEFAULT '{}',
  created_at             timestamptz NOT NULL DEFAULT now(),
  updated_at             timestamptz NOT NULL DEFAULT now(),
  UNIQUE NULLS NOT DISTINCT (brand_id, social_account_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (social_account_id, brand_id, workspace_id) REFERENCES social_accounts (id, brand_id, workspace_id) ON DELETE CASCADE
);
```

### 6.6 `posting_slots` ⏳ Phase 2

slot แบบ "นาฬิกา" (Custom Posting Schedule / Queue) เวลาเป็นเวลาท้องถิ่น + zone แปลงเป็น UTC ตอนคำนวณ (DST-safe ตาม ARCHITECTURE หัวข้อ 12)

```sql
CREATE TABLE posting_slots (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL,
  brand_id          uuid NOT NULL,
  social_account_id uuid,                    -- NULL = applies to every account of the brand
  weekday           smallint NOT NULL CHECK (weekday BETWEEN 0 AND 6), -- 0 = Sunday (Go time.Weekday)
  local_time        time NOT NULL,
  timezone          text NOT NULL DEFAULT 'Asia/Bangkok',
  content_kind      text CHECK (content_kind IS NULL OR content_kind IN ('feed', 'reel', 'story', 'poster', 'carousel', 'video', 'text')),
  source            text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'best_time')),
  enabled           boolean NOT NULL DEFAULT true,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  UNIQUE NULLS NOT DISTINCT (brand_id, social_account_id, weekday, local_time, content_kind),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (social_account_id, brand_id, workspace_id) REFERENCES social_accounts (id, brand_id, workspace_id) ON DELETE CASCADE
);
```

### 6.7 `post_schedules` ⏳ Phase 2

การตั้งเวลาของโพสต์ หนึ่งโพสต์มี schedule ที่ active ได้หนึ่งอัน รองรับ Schedule Post, Add to Queue, Next Available Slot, Recurring และ Schedule Multiple Dates (หลาย schedule ที่ไม่ active พร้อมกันจะถูกแตกเป็นโพสต์ duplicate)

```sql
CREATE TABLE post_schedules (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id     uuid NOT NULL,
  brand_id         uuid NOT NULL,
  post_id          uuid NOT NULL,
  mode             text NOT NULL CHECK (mode IN ('at', 'queue', 'next_slot', 'recurring')),
  scheduled_at     timestamptz,             -- resolved UTC instant
  local_date       date,                    -- what the user picked, kept for DST-safe recomputation
  local_time       time,
  timezone         text NOT NULL DEFAULT 'Asia/Bangkok',
  recurrence_rule  text,                    -- RFC 5545 RRULE subset, only for mode = recurring
  recurrence_until timestamptz,
  next_run_at      timestamptz,
  priority         smallint NOT NULL DEFAULT 0 CHECK (priority BETWEEN -10 AND 10),
  active           boolean NOT NULL DEFAULT true,
  created_by       uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  CHECK (mode <> 'at' OR scheduled_at IS NOT NULL),
  CHECK (mode <> 'recurring' OR recurrence_rule IS NOT NULL),
  FOREIGN KEY (post_id, brand_id, workspace_id) REFERENCES posts (id, brand_id, workspace_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX post_schedules_active_key ON post_schedules (post_id) WHERE active;
CREATE INDEX post_schedules_due_idx ON post_schedules (next_run_at) WHERE active AND next_run_at IS NOT NULL;
```

### 6.8 `queue_pauses` ⏳ Phase 2

Pause Queue / Resume / Emergency Stop และการหยุดเฉพาะส่วน (§6.6: เฉพาะ Social Media, เฉพาะ Reel, เฉพาะโปสเตอร์, ทั้งแบรนด์) แถวที่ `resumed_at IS NULL` คือการหยุดที่มีผลอยู่ worker ตรวจตารางนี้ทุกครั้งก่อนเรียก provider

```sql
CREATE TABLE queue_pauses (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  brand_id          uuid,                    -- NULL = whole workspace (emergency stop)
  social_account_id uuid,
  content_kind      text CHECK (content_kind IS NULL OR content_kind IN ('feed', 'reel', 'story', 'poster', 'carousel', 'video', 'text')),
  reason            text NOT NULL DEFAULT '',
  is_emergency      boolean NOT NULL DEFAULT false,
  paused_by_type    text NOT NULL CHECK (paused_by_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  paused_by_user_id uuid REFERENCES users (id) ON DELETE SET NULL,
  paused_at         timestamptz NOT NULL DEFAULT now(),
  resume_at         timestamptz,             -- optional automatic resume
  resumed_at        timestamptz,
  resumed_by        uuid REFERENCES users (id) ON DELETE SET NULL,
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (social_account_id, brand_id, workspace_id) REFERENCES social_accounts (id, brand_id, workspace_id) ON DELETE CASCADE,
  CHECK (social_account_id IS NULL OR brand_id IS NOT NULL)
);
CREATE INDEX queue_pauses_active_idx ON queue_pauses (workspace_id, brand_id) WHERE resumed_at IS NULL;
```

### 6.9 `notifications` ⏳ Phase 2 (`00009_notifications`)

```sql
CREATE TABLE notifications (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  brand_id     uuid,                          -- filtered by the recipient's brand access when listed
  type         text NOT NULL CHECK (type IN ('approval_requested', 'approval_decided', 'post_published', 'post_failed', 'post_unknown',
                 'token_expiring', 'account_disconnected', 'automation_failed', 'ai_budget', 'security', 'system')),
  severity     text NOT NULL DEFAULT 'info' CHECK (severity IN ('info', 'warning', 'critical')),
  title        text NOT NULL,
  body         text NOT NULL DEFAULT '',
  link_path    text CHECK (link_path IS NULL OR link_path ~ '^/'), -- same-site path only
  data         jsonb NOT NULL DEFAULT '{}'::jsonb,
  channels     text[] NOT NULL DEFAULT '{in_app}',
  read_at      timestamptz,
  emailed_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (workspace_id, user_id) REFERENCES workspace_members (workspace_id, user_id) ON DELETE CASCADE
);
CREATE INDEX notifications_unread_idx ON notifications (user_id, created_at DESC) WHERE read_at IS NULL;
CREATE INDEX notifications_created_idx ON notifications (created_at); -- retention
```

---
## 7. ตารางที่วางแผน: CMS, Automation, AI, Analytics, Integration, Notification, OAuth

### 7.1 `integrations` ⏳ Phase 4 (`00010_integrations`)

การเชื่อมต่อ CMS และแหล่งข้อมูล (§8) ต่อแบรนด์ ข้อมูลลับเข้ารหัสด้วย keyring (AAD `integration:<id>:<field>`)

```sql
CREATE TABLE integrations (
  id                 uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id       uuid NOT NULL,
  brand_id           uuid NOT NULL,
  website_id         uuid REFERENCES websites (id) ON DELETE SET NULL,
  type               text NOT NULL CHECK (type IN ('ghost', 'wordpress', 'custom_cms', 'rss', 'google_sheets', 'generic_webhook')),
  name               text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  base_url           text CHECK (base_url IS NULL OR base_url ~ '^https://'),
  config             jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(config) = 'object'), -- poll interval, sheet id, tag filters
  credentials_enc    text,                    -- Ghost Admin API key, WordPress app password, Google service credentials
  webhook_secret_enc text,                    -- inbound HMAC secret
  status             text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'error')),
  last_synced_at     timestamptz,
  last_error         text,
  created_by         uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  deleted_at         timestamptz,
  UNIQUE (id, workspace_id),
  UNIQUE (id, brand_id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE
);
```

### 7.2 `articles` ⏳ Phase 4

บทความที่ดึงจาก CMS หรือ URL import (content source) `content_hash` ใช้ตรวจการแก้ไขที่มีผลต่อโพสต์ (§6.6 "หากมีการเปลี่ยนแปลงประกาศต้นฉบับ ให้ตรวจสอบโพสต์ที่รอเผยแพร่ใหม่")

```sql
CREATE TABLE articles (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL,
  brand_id          uuid NOT NULL,
  integration_id    uuid,                    -- NULL = manual URL import
  external_id       text,                    -- Ghost post id, WordPress post id, RSS guid
  url               text NOT NULL CHECK (url ~ '^https?://'),
  title             text NOT NULL,
  excerpt           text NOT NULL DEFAULT '',
  body_text         text NOT NULL DEFAULT '', -- plain text extracted for AI sources (HTML stripped)
  feature_image_url text,
  tags              text[] NOT NULL DEFAULT '{}',
  status            text NOT NULL CHECK (status IN ('published', 'scheduled', 'draft', 'unpublished', 'deleted')),
  published_at      timestamptz,
  source_updated_at timestamptz,
  expires_at        timestamptz,             -- e.g. application deadline; derived or set by reviewer, never guessed
  content_hash      bytea NOT NULL,
  social_status     text NOT NULL DEFAULT 'none' CHECK (social_status IN ('none', 'drafted', 'scheduled', 'published', 'partial', 'failed')),
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  UNIQUE (id, brand_id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (integration_id, brand_id, workspace_id) REFERENCES integrations (id, brand_id, workspace_id) ON DELETE SET NULL (integration_id)
);
CREATE UNIQUE INDEX articles_external_key ON articles (integration_id, external_id) WHERE integration_id IS NOT NULL AND external_id IS NOT NULL;
CREATE UNIQUE INDEX articles_url_key ON articles (brand_id, url);
ALTER TABLE posts ADD FOREIGN KEY (article_id, brand_id, workspace_id) REFERENCES articles (id, brand_id, workspace_id) ON DELETE SET NULL (article_id);
```

### 7.3 `webhooks` ⏳ Phase 4

webhook ขาออก (เช่น แจ้งระบบอื่นเมื่อโพสต์เผยแพร่ หรือ action "Call Webhook" ของ automation §11) ปลายทางต้องผ่าน SSRF guard เดียวกับ URL import

```sql
CREATE TABLE webhooks (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  brand_id     uuid,                          -- NULL = every brand
  name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  url          text NOT NULL CHECK (url ~ '^https://'),
  events       text[] NOT NULL CHECK (cardinality(events) > 0), -- post.published, post.failed, approval.requested ...
  secret_enc   text NOT NULL,                 -- used to sign X-DS-Signature
  active       boolean NOT NULL DEFAULT true,
  failure_count integer NOT NULL DEFAULT 0,
  created_by   uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  deleted_at   timestamptz,
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE
);
```

### 7.4 `webhook_deliveries` ⏳ Phase 4

บันทึก webhook ทั้งขาเข้า (dedupe เมื่อ Ghost/แหล่งอื่นส่งซ้ำ: critical scenario #12) และขาออก (สถานะการส่ง/retry) ไม่เก็บ header ที่เป็นความลับ

```sql
CREATE TABLE webhook_deliveries (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id     uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  direction        text NOT NULL CHECK (direction IN ('inbound', 'outbound')),
  integration_id   uuid REFERENCES integrations (id) ON DELETE CASCADE,  -- inbound
  webhook_id       uuid REFERENCES webhooks (id) ON DELETE CASCADE,      -- outbound
  event            text NOT NULL,
  dedupe_key       text NOT NULL,           -- inbound: provider delivery id or (event, object id, updated_at)
  signature_valid  boolean,
  payload_hash     bytea NOT NULL,
  payload          jsonb,                   -- inbound body after verification (size-capped); outbound body
  status           text NOT NULL CHECK (status IN ('received', 'processed', 'ignored', 'rejected', 'pending', 'delivered', 'failed', 'dead')),
  attempts         integer NOT NULL DEFAULT 0,
  response_status  integer,
  next_attempt_at  timestamptz,
  received_at      timestamptz NOT NULL DEFAULT now(),
  processed_at     timestamptz,
  CHECK ((direction = 'inbound' AND integration_id IS NOT NULL) OR (direction = 'outbound' AND webhook_id IS NOT NULL))
);
CREATE UNIQUE INDEX webhook_deliveries_inbound_key ON webhook_deliveries (integration_id, dedupe_key) WHERE direction = 'inbound';
CREATE INDEX webhook_deliveries_outbound_due_idx ON webhook_deliveries (next_attempt_at) WHERE direction = 'outbound' AND status = 'pending';
CREATE INDEX webhook_deliveries_received_idx ON webhook_deliveries (received_at); -- retention
```

### 7.5 `automations` ⏳ Phase 5 (`00013_automation`)

```sql
CREATE TABLE automations (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL,
  brand_id          uuid NOT NULL,
  name              text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
  description       text NOT NULL DEFAULT '',
  trigger_type      text NOT NULL CHECK (trigger_type IN ('article_published', 'article_updated', 'article_unpublished', 'webhook_received',
                      'scheduled_time', 'deadline_approaching', 'post_published', 'post_failed', 'token_expiring', 'engagement_threshold')),
  trigger_config    jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(trigger_config) = 'object'), -- cron, integration id, offsets
  conditions        jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(conditions) = 'array'),
  actions           jsonb NOT NULL CHECK (jsonb_typeof(actions) = 'array' AND jsonb_array_length(actions) > 0),
  status            text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'error')),
  max_runs_per_hour integer NOT NULL DEFAULT 60 CHECK (max_runs_per_hour BETWEEN 1 AND 10000),
  version           integer NOT NULL DEFAULT 1,
  created_by_type   text NOT NULL CHECK (created_by_type IN ('user', 'api_key', 'mcp_oauth', 'system')),
  created_by_user_id uuid REFERENCES users (id) ON DELETE SET NULL,
  last_run_at       timestamptz,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  deleted_at        timestamptz,
  UNIQUE (id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX automations_trigger_idx ON automations (workspace_id, trigger_type) WHERE status = 'active' AND deleted_at IS NULL;
```

### 7.6 `automation_runs` ⏳ Phase 5

Automation Execution History (§11) `UNIQUE (automation_id, dedupe_key)` คือกลไกกัน duplicate execution และ `chain_depth` + `chain` กัน infinite loop

```sql
CREATE TABLE automation_runs (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id     uuid NOT NULL,
  automation_id    uuid NOT NULL,
  automation_version integer NOT NULL,
  trigger_event    text NOT NULL,
  dedupe_key       text NOT NULL,
  chain            uuid[] NOT NULL DEFAULT '{}',  -- automation ids that led to this run
  chain_depth      smallint NOT NULL DEFAULT 0 CHECK (chain_depth BETWEEN 0 AND 10),
  status           text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'succeeded', 'failed', 'condition_false', 'skipped_loop', 'skipped_rate', 'needs_review')),
  input            jsonb NOT NULL DEFAULT '{}'::jsonb,
  output           jsonb NOT NULL DEFAULT '{}'::jsonb,  -- created post ids, notifications ...
  error            text,
  started_at       timestamptz NOT NULL DEFAULT now(),
  finished_at      timestamptz,
  UNIQUE (automation_id, dedupe_key),
  FOREIGN KEY (automation_id, workspace_id) REFERENCES automations (id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX automation_runs_history_idx ON automation_runs (automation_id, started_at DESC);
```

### 7.7 `tcas_programs` และ `tcas_deadlines` ⏳ Phase 5

ข้อมูล TCAS ของ SunnyBooks (§9) ข้อมูลทุกช่องต้องมาจากแหล่ง (`announcement_url`) และ `verification_status` ต้องเป็น `verified` ก่อน automation สร้างโพสต์ เวลาปิดรับที่ไม่ทราบเก็บเป็น NULL และห้ามเดา

```sql
CREATE TABLE tcas_programs (
  id                  uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id        uuid NOT NULL,
  brand_id            uuid NOT NULL,
  article_id          uuid,
  university          text NOT NULL,
  faculty             text NOT NULL DEFAULT '',
  program             text NOT NULL DEFAULT '',
  tcas_year           smallint NOT NULL CHECK (tcas_year BETWEEN 2560 AND 2700), -- Buddhist Era year as published, e.g. 2570
  tcas_round          text NOT NULL CHECK (tcas_round IN ('1', '2', '3', '4', 'other')),
  announcement_url    text NOT NULL CHECK (announcement_url ~ '^https?://'),
  article_url         text,
  verification_status text NOT NULL DEFAULT 'unverified' CHECK (verification_status IN ('unverified', 'verified', 'changed', 'cancelled')),
  source_updated_at   timestamptz,
  source_hash         bytea,
  created_at          timestamptz NOT NULL DEFAULT now(),
  updated_at          timestamptz NOT NULL DEFAULT now(),
  deleted_at          timestamptz,
  UNIQUE (id, brand_id, workspace_id),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE CASCADE,
  FOREIGN KEY (article_id, brand_id, workspace_id) REFERENCES articles (id, brand_id, workspace_id) ON DELETE SET NULL (article_id)
);
CREATE UNIQUE INDEX tcas_programs_identity_key ON tcas_programs (brand_id, tcas_year, tcas_round, university, faculty, program) WHERE deleted_at IS NULL;

CREATE TABLE tcas_deadlines (
  id               uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id     uuid NOT NULL,
  brand_id         uuid NOT NULL,
  tcas_program_id  uuid NOT NULL,
  kind             text NOT NULL CHECK (kind IN ('application', 'payment', 'interview', 'announcement', 'other')),
  starts_on        date,
  start_time       time,
  ends_on          date NOT NULL,
  end_time         time,                     -- NULL = unknown: automation must send to review, never guess
  timezone         text NOT NULL DEFAULT 'Asia/Bangkok',
  ends_at          timestamptz,              -- computed only when end_time is known
  revision         integer NOT NULL DEFAULT 1,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  CHECK (starts_on IS NULL OR ends_on >= starts_on),
  CHECK ((end_time IS NULL) = (ends_at IS NULL)),
  UNIQUE (tcas_program_id, kind),
  FOREIGN KEY (tcas_program_id, brand_id, workspace_id) REFERENCES tcas_programs (id, brand_id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX tcas_deadlines_upcoming_idx ON tcas_deadlines (ends_on);
```

### 7.8 `ai_providers` ⏳ Phase 5 (`00012_ai`)

```sql
CREATE TABLE ai_providers (
  id            uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id  uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  provider      text NOT NULL CHECK (provider IN ('openai', 'anthropic', 'gemini', 'openai_compatible', 'local')),
  name          text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
  base_url      text CHECK (base_url IS NULL OR base_url ~ '^https?://'), -- compatible/local endpoints (SSRF-guarded unless explicitly local)
  api_key_enc   text,                         -- AAD ai_provider:<id>
  models        jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(models) = 'array'), -- [{"id":"...","input_usd_per_mtok":..,"output_usd_per_mtok":..}]
  is_default    boolean NOT NULL DEFAULT false,
  enabled       boolean NOT NULL DEFAULT true,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  deleted_at    timestamptz,
  UNIQUE (id, workspace_id)
);
CREATE UNIQUE INDEX ai_providers_default_key ON ai_providers (workspace_id) WHERE is_default AND deleted_at IS NULL;
```

### 7.9 `ai_usage` ⏳ Phase 5 (append-only)

AI Cost Tracking (§7) `usage_month` คิดตามเวลา Asia/Bangkok ของแบรนด์ ใช้รวมเทียบ `brands.ai_settings.monthly_budget_thb`

```sql
CREATE TABLE ai_usage (
  id             uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id   uuid NOT NULL,
  brand_id       uuid,
  ai_provider_id uuid,
  model          text NOT NULL,
  task           text NOT NULL,             -- caption, rewrite, hashtags, reel_script, repurpose_article ...
  actor_type     text NOT NULL CHECK (actor_type IN ('user', 'api_key', 'mcp_oauth', 'automation', 'system')),
  actor_user_id  uuid REFERENCES users (id) ON DELETE SET NULL,
  input_tokens   integer NOT NULL DEFAULT 0 CHECK (input_tokens >= 0),
  output_tokens  integer NOT NULL DEFAULT 0 CHECK (output_tokens >= 0),
  cost_usd       numeric(12,6) NOT NULL DEFAULT 0 CHECK (cost_usd >= 0),
  fx_usd_thb     numeric(10,4),
  cost_thb       numeric(12,4) NOT NULL DEFAULT 0 CHECK (cost_thb >= 0),
  usage_month    date NOT NULL,             -- first day of the month in the brand timezone
  status         text NOT NULL CHECK (status IN ('succeeded', 'failed', 'blocked_budget', 'blocked_policy')),
  request_id     text NOT NULL DEFAULT '',
  created_at     timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (brand_id, workspace_id) REFERENCES brands (id, workspace_id) ON DELETE SET NULL (brand_id),
  FOREIGN KEY (ai_provider_id, workspace_id) REFERENCES ai_providers (id, workspace_id) ON DELETE SET NULL (ai_provider_id)
);
CREATE INDEX ai_usage_budget_idx ON ai_usage (brand_id, usage_month);
CREATE INDEX ai_usage_workspace_idx ON ai_usage (workspace_id, created_at DESC);
```

### 7.10 `api_usage` ⏳ Phase 3 (append-only)

API Usage / API Cost ของแพลตฟอร์มโซเชียล (§6.10) เช่น X คิดเงินต่อ request ($0.015 ต่อโพสต์, $0.20 เมื่อมี URL ตาม research 2026-12-21) ใช้ทั้งแสดงค่าใช้จ่ายและคุม quota (YouTube 100 uploads/วัน/project)

```sql
CREATE TABLE api_usage (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
  social_account_id uuid REFERENCES social_accounts (id) ON DELETE SET NULL,
  provider          text NOT NULL,
  operation         text NOT NULL,          -- post_create, post_create_with_url, media_upload, read, analytics, delete
  units             integer NOT NULL DEFAULT 1 CHECK (units >= 0),
  cost_usd          numeric(12,6) NOT NULL DEFAULT 0 CHECK (cost_usd >= 0), -- from configured price table, 0 when free
  publishing_attempt_id uuid REFERENCES publishing_attempts (id) ON DELETE SET NULL,
  http_status       integer,
  occurred_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX api_usage_workspace_idx ON api_usage (workspace_id, occurred_at DESC);
CREATE INDEX api_usage_quota_idx ON api_usage (provider, operation, occurred_at);
```

### 7.11 `analytics_snapshots` และ `account_analytics_snapshots` ⏳ Phase 6 (`00014_analytics`)

ค่าที่ API ไม่ให้เก็บเป็น NULL และแสดงเป็น N/A ห้ามสร้างตัวเลขจำลองใน production (§6.10) ตัวเลขเป็นค่าสะสม ณ วันที่ (cumulative) ตาม timezone ของแบรนด์

```sql
CREATE TABLE analytics_snapshots (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL,
  brand_id          uuid NOT NULL,
  post_target_id    uuid NOT NULL,
  social_account_id uuid NOT NULL,
  metric_date       date NOT NULL,
  impressions       bigint,
  reach             bigint,
  views             bigint,
  likes             bigint,
  comments          bigint,
  shares            bigint,
  saves             bigint,
  link_clicks       bigint,
  video_views       bigint,
  watch_time_ms     bigint,
  engagements       bigint,
  raw               jsonb NOT NULL DEFAULT '{}'::jsonb, -- provider metric names as returned
  fetched_at        timestamptz NOT NULL DEFAULT now(),
  is_simulated      boolean NOT NULL DEFAULT false,   -- mock provider data; must be false in production
  UNIQUE (post_target_id, metric_date),
  FOREIGN KEY (post_target_id, social_account_id, brand_id, workspace_id)
    REFERENCES post_targets (id, social_account_id, brand_id, workspace_id) ON DELETE CASCADE
);
CREATE INDEX analytics_snapshots_brand_date_idx ON analytics_snapshots (workspace_id, brand_id, metric_date);

CREATE TABLE account_analytics_snapshots (
  id                uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id      uuid NOT NULL,
  brand_id          uuid NOT NULL,
  social_account_id uuid NOT NULL,
  metric_date       date NOT NULL,
  followers         bigint,
  follower_delta    bigint,
  reach             bigint,
  impressions       bigint,
  profile_views     bigint,
  raw               jsonb NOT NULL DEFAULT '{}'::jsonb,
  fetched_at        timestamptz NOT NULL DEFAULT now(),
  is_simulated      boolean NOT NULL DEFAULT false,
  UNIQUE (social_account_id, metric_date),
  FOREIGN KEY (social_account_id, brand_id, workspace_id) REFERENCES social_accounts (id, brand_id, workspace_id) ON DELETE CASCADE
);
```

### 7.12 OAuth สำหรับ MCP: `oauth_clients`, `oauth_grants`, `oauth_authorization_codes`, `oauth_refresh_tokens` ⏳ Phase 4 (`00011_oauth_mcp`)

Authorization Server ในตัว (ARCHITECTURE ADR-018, [MCP_SPECIFICATION.md](MCP_SPECIFICATION.md#3-authentication-และ-authorization)) access token เป็น JWT อายุสั้นไม่เก็บใน DB ส่วน code และ refresh token เก็บเป็น SHA-256

```sql
CREATE TABLE oauth_clients (
  id                 uuid PRIMARY KEY DEFAULT uuidv7(),
  client_id          text NOT NULL UNIQUE,    -- CIMD URL (https://chatgpt.com/oauth/client.json) or generated id for DCR
  registration_type  text NOT NULL CHECK (registration_type IN ('cimd', 'dcr', 'preregistered')),
  client_name        text NOT NULL,
  redirect_uris      text[] NOT NULL CHECK (cardinality(redirect_uris) > 0),
  token_endpoint_auth_method text NOT NULL DEFAULT 'none' CHECK (token_endpoint_auth_method IN ('none', 'private_key_jwt')),
  jwks_uri           text,
  metadata           jsonb NOT NULL DEFAULT '{}'::jsonb,   -- cached CIMD document
  metadata_fetched_at timestamptz,
  disabled_at        timestamptz,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE oauth_grants (
  id            uuid PRIMARY KEY DEFAULT uuidv7(),
  workspace_id  uuid NOT NULL,
  user_id       uuid NOT NULL,
  client_id     uuid NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
  scopes        text[] NOT NULL CHECK (cardinality(scopes) > 0), -- social:read, social:draft, ...
  brand_ids     uuid[],                     -- NULL = all brands the user can access (still intersected at runtime)
  resource      text NOT NULL,              -- https://social.sunnybooks.com/mcp
  created_at    timestamptz NOT NULL DEFAULT now(),
  last_used_at  timestamptz,
  revoked_at    timestamptz,
  UNIQUE (id, workspace_id),
  FOREIGN KEY (workspace_id, user_id) REFERENCES workspace_members (workspace_id, user_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX oauth_grants_active_key ON oauth_grants (workspace_id, user_id, client_id) WHERE revoked_at IS NULL;

CREATE TABLE oauth_authorization_codes (
  id                    uuid PRIMARY KEY DEFAULT uuidv7(),
  grant_id              uuid NOT NULL REFERENCES oauth_grants (id) ON DELETE CASCADE,
  code_hash             bytea NOT NULL UNIQUE,
  redirect_uri          text NOT NULL,
  code_challenge        text NOT NULL,
  code_challenge_method text NOT NULL CHECK (code_challenge_method = 'S256'),
  scopes                text[] NOT NULL,
  expires_at            timestamptz NOT NULL,   -- 60 seconds
  used_at               timestamptz,
  created_at            timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE oauth_refresh_tokens (
  id           uuid PRIMARY KEY DEFAULT uuidv7(),
  grant_id     uuid NOT NULL REFERENCES oauth_grants (id) ON DELETE CASCADE,
  family_id    uuid NOT NULL,                -- reuse of a rotated token revokes the whole family
  token_hash   bytea NOT NULL UNIQUE,
  expires_at   timestamptz NOT NULL,
  rotated_at   timestamptz,
  revoked_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX oauth_refresh_tokens_family_idx ON oauth_refresh_tokens (family_id);
```

---
## 8. Tenant isolation

```mermaid
flowchart TB
    req["request"] --> resolve["workspace.Resolve:<br/>membership active? API key workspace matches?"]
    resolve -->|no| nf["404 not_found"]
    resolve -->|yes| access["rbac.Access<br/>(permissions, AllBrands, BrandIDs)"]
    access --> brandcheck{"Access.CanAccessBrand(brand_id)?"}
    brandcheck -->|no| nf
    brandcheck -->|yes| query["SQL with WHERE workspace_id = $1<br/>(and brand_id = ANY($2) for lists)"]
    query --> fk["composite FKs (brand_id, workspace_id)<br/>reject cross-tenant rows"]
    fk --> rls["(optional later) PostgreSQL RLS<br/>app.workspace_id GUC"]
```

| ชั้น | กลไก | สถานะ |
|---|---|---|
| 1. Routing | ทุก endpoint ข้อมูล tenant อยู่ใต้ `/api/v1/workspaces/{workspaceID}` และผ่าน `workspace.Resolve` (`internal/workspace/middleware.go:38`) | ✅ |
| 2. Brand scope | `Access.CanAccessBrand` และ `Access.BrandFilter` (`internal/rbac/access.go:51`) สมาชิกที่ถูกจำกัดแบรนด์ได้ 404 สำหรับแบรนด์อื่น และ activity log กรองตามแบรนด์ | ✅ |
| 3. Query | ทุก sqlc query ของข้อมูล tenant มี `workspace_id` ใน `WHERE` (เช่น `GetBrand`, `UpdateBrand`, `RevokeAPIKey`, `GetMember`) ตรวจใน code review และ test `TestTenantIsolation` | ✅ |
| 4. Schema | `UNIQUE (id, workspace_id)` บนตารางแม่ และ composite FK ในตารางลูก (`websites`, `workspace_member_brands` ✅; ตาราง ⏳ ทั้งหมดในหัวข้อ 5-7 ใช้ `(…, brand_id, workspace_id)`) | ✅ / ⏳ |
| 5. 404 แทน 403 | ทรัพยากรที่มองไม่เห็นตอบ 404 เสมอ เพื่อไม่ให้เดา id ข้าม tenant ได้ | ✅ |
| 6. Worker | job ทุกตัวพก `workspace_id` + `brand_id` และ worker ตรวจความเป็นเจ้าของซ้ำก่อนเรียก provider (ARCHITECTURE 8.7) | ⏳ Phase 2 |
| 7. RLS (ทางเลือก) | เมื่อเป็น SaaS: เปิด `ROW LEVEL SECURITY` บนตาราง tenant ด้วย policy `workspace_id = current_setting('app.workspace_id')::uuid` ตั้งค่าใน `db.InTx` ด้วย `SET LOCAL` และใช้ role ฐานข้อมูลที่ไม่ใช่ owner สำหรับแอป worker/scheduler ใช้ role แยกที่ BYPASSRLS เฉพาะงาน cross-tenant (relay, retention) | ⏳ Phase 8 |

ข้อควรระวังที่ทีมต้องรู้:

- ตารางระดับระบบที่ **ไม่มี** `workspace_id` โดยตั้งใจ: `users`, `user_recovery_codes`, `oauth_identities`, `sessions`, `password_reset_tokens`, `permissions`, `role_permissions`, `idempotency_keys` (scope ต่อ principal), `system_settings`, `oauth_clients`, `social_account_locks` (เข้าถึงผ่าน FK เท่านั้น)
- `roles` มี `workspace_id` เป็น NULL ได้ (role ระบบ) query ต้องใช้ `workspace_id IS NULL OR workspace_id = $1` เสมอ (`GetRoleForWorkspace`) ✅
- `invitations.brand_ids` และ `api_keys.brand_ids` เป็น array ไม่มี FK ต้องตรวจกับ `CountBrandsInWorkspace` ทุกครั้งที่ใช้ (ทำแล้วใน `validBrandIDs` และตอนรับคำเชิญ) ✅

---

## 9. Data retention policy

งาน `retention_cleanup` ใน scheduler รันทุก 1 ชั่วโมงภายใต้ advisory lock (`internal/scheduler/scheduler.go:99`) ค่าในตารางที่เป็น ✅ คือค่าที่โค้ดใช้จริง

| ข้อมูล | เก็บนาน | วิธีลบ | สถานะ |
|---|---|---|---|
| `sessions` | ลบเมื่อหมดอายุหรือถูก revoke มาแล้ว 7 วัน | `DeleteExpiredSessions(now-7d)` | ✅ |
| `password_reset_tokens` | ลบเมื่อหมดอายุเกิน 24 ชั่วโมง (token ใช้ได้ 1 ชั่วโมง) | `DeleteExpiredResetTokens(now-24h)` | ✅ |
| `idempotency_keys` | 24 ชั่วโมง (`expires_at`) | `DeleteExpiredIdempotencyKeys(now)` | ✅ |
| `outbox_events` (processed) | 7 วันหลัง `processed_at` | `DeleteProcessedOutboxBefore(now-7d)` | ✅ |
| `outbox_events` (dead) | เก็บจนกว่าผู้ดูแลจะจัดการ (ใช้ตรวจปัญหา) | manual / หน้า dead letter (⏳) | ✅ (ไม่ถูกลบอัตโนมัติ) |
| `audit_logs` | 365 วัน ปรับได้ด้วย `AUDIT_RETENTION` (ค่าเริ่มต้น `8760h`) | `DeleteAuditLogsBefore(now-AUDIT_RETENTION)` | ✅ |
| `invitations` (accepted/revoked/expired) | 90 วัน | เพิ่ม query ในงาน retention | ⏳ Phase 2 |
| `user_recovery_codes` ที่ใช้แล้ว | ลบเมื่อ regenerate/ปิด 2FA | โค้ดปัจจุบัน | ✅ |
| `publishing_logs` | 90 วัน | partition รายเดือนเมื่อปริมาณมาก หรือ `DELETE ... WHERE created_at < now()-90d` เป็น batch | ⏳ Phase 2 |
| `publishing_attempts`, `publishing_jobs` (จบแล้ว) | 400 วัน (ใช้ทำ Publishing History และตรวจข้อพิพาท) | batch delete | ⏳ Phase 2 |
| `webhook_deliveries` | 30 วัน (payload) / 90 วัน (แถว) | batch: ล้าง `payload` ก่อน แล้วลบแถว | ⏳ Phase 4 |
| `automation_runs` | 180 วัน (คงแถวที่ `dedupe_key` ยังจำเป็น เช่น TCAS ปีปัจจุบัน) | batch delete | ⏳ Phase 5 |
| `notifications` | 90 วันหลังอ่าน / 180 วันถ้าไม่อ่าน | batch delete | ⏳ Phase 2 |
| `oauth_authorization_codes` | 1 วันหลังหมดอายุ | batch delete | ⏳ Phase 4 |
| `oauth_refresh_tokens` ที่หมุนแล้ว/หมดอายุ | 30 วัน (เผื่อตรวจ reuse) | batch delete | ⏳ Phase 4 |
| `ai_usage`, `api_usage` | 25 เดือน (เทียบปีต่อปี) แล้วสรุปเป็นยอดรายเดือน | batch + rollup | ⏳ Phase 5/3 |
| `analytics_snapshots` รายวัน | 25 เดือน แล้ว rollup เป็นรายเดือน | batch + rollup | ⏳ Phase 6 |
| `media_assets` ที่ soft delete | 30 วัน แล้วลบ object ใน S3 และแถว (ยกเว้นยังถูกอ้างอิงในโพสต์ที่เผยแพร่แล้ว: เก็บ metadata ลบแค่ไฟล์ derivative) | worker job | ⏳ Phase 2 |
| `social_credentials` ของบัญชีที่ตัดการเชื่อมต่อ | ลบ ciphertext ทันทีเมื่อ disconnect (แถวบัญชีเป็น soft delete) | โค้ด disconnect | ⏳ Phase 3 |
| `users`/`workspaces`/`brands` ที่ soft delete | ลบจริงหลัง 30 วันตามคำขอของเจ้าของ (กระบวนการ manual ใน Phase 7, เก็บ audit ไว้ตามรอบ audit) | manual | ⏳ Phase 7 |

Retention ทั้งหมดต้องปรับได้ผ่าน env หรือ `system_settings` ก่อนเปิดเป็น SaaS และงานลบต้องทำเป็น batch (`LIMIT` + loop) เพื่อไม่ล็อกตารางนาน

---

## 10. Backup และ Restore

รายละเอียดคำสั่งของการติดตั้งอยู่ใน [DEPLOYMENT.md](DEPLOYMENT.md#backup--restore) (เอกสารของ lead) ส่วนนี้สรุปมุมของฐานข้อมูล

| สิ่งที่ backup | วิธี | ความถี่ / เก็บ | สถานะ |
|---|---|---|---|
| PostgreSQL (logical) | `pg_dump -Fc` จาก container แล้วอัปโหลดขึ้น S3 bucket แยกจาก media (SSE, versioning, lifecycle) | ทุกวัน + ก่อน deploy / เก็บ 30 วัน | ⏳ ทำตามขั้นตอนใน DEPLOYMENT แบบ manual; สคริปต์อัตโนมัติ Phase 7 |
| PostgreSQL (PITR, ทางเลือก) | WAL archiving ไป S3 ด้วยเครื่องมือเช่น pgBackRest หรือ WAL-G + base backup รายสัปดาห์ ทำให้กู้ถึงจุดเวลาใดก็ได้ภายใน retention | ต่อเนื่อง / 14 วัน | ⏳ Phase 7 (ต้องตัดสินใจเรื่องค่า storage) |
| `ENCRYPTION_KEYS` และ `.env` | password manager / secret store แยกจาก backup DB **ห้ามอยู่ใน bucket เดียวกัน** | ทุกครั้งที่เปลี่ยน | ✅ (นโยบาย) |
| Redis | ไม่ backup (เป็น transport; outbox ใน PostgreSQL กู้งานได้ ตามที่ทดสอบใน `scripts/smoke/recovery.sh`) | - | ✅ |
| Media (S3) | versioning + lifecycle ของ bucket `dream-social-media` | ตามนโยบาย bucket | ⏳ Phase 2 |

ข้อควรรู้เรื่อง restore:

1. backup ของ DB **ใช้ไม่ได้ถ้าไม่มี key ที่ถูกต้อง** เพราะ TOTP secret, social token และ e-mail ใน outbox เข้ารหัสด้วย keyring ต้องเก็บทุก key id ที่ยังมี ciphertext อ้างอิงอยู่
2. หลัง restore ให้รัน `api migrate status` ตรวจเวอร์ชัน แล้ว `api migrate up` ถ้า backup เก่ากว่าโค้ด
3. outbox ที่ restore มาอาจมี event `dispatched` ที่ไม่มีใน Redis แล้ว งาน `outbox_requeue_stale` จะนำกลับมาเองหลัง 30 นาที (หรือ UPDATE เป็น `pending` ด้วยมือ) ✅
4. สำหรับ publishing (⏳): หลัง restore ห้าม replay job ที่ `PROCESSING`/`UNKNOWN` ทันที ต้อง reconcile กับแพลตฟอร์มก่อน เพราะโพสต์อาจถูกเผยแพร่ไปแล้วหลังเวลาที่ backup
5. ทดสอบ restore ลงเครื่องอื่นอย่างน้อยเดือนละครั้ง และวัด RTO/RPO จริง (เป้าหมายเบื้องต้น RPO ≤ 24 ชั่วโมงแบบ pg_dump, ≤ 15 นาทีถ้าเปิด PITR; RTO ≤ 2 ชั่วโมง)

---

## 11. Migration conventions

| กติกา | รายละเอียด | ตรวจโดย |
|---|---|---|
| เครื่องมือ | goose v3 ไฟล์ `db/migrations/NNNNN_name.sql` ลำดับเลข 5 หลัก embed ด้วย `//go:embed *.sql` (`db/migrations/embed.go`) | build |
| การรัน | `api migrate up` / `down` (ทีละ 1) / `status`; compose มี service `migrate` ที่ต้องสำเร็จก่อน api/worker/scheduler เริ่ม; `AUTO_MIGRATE=true` ใช้ได้ใน dev | `docker-compose.yml` |
| ย้อนกลับได้ | ทุกไฟล์ต้องมี `-- +goose Down` ที่ย้อนได้จริง | `TestMigrationsRoundTrip` (down จนถึง 0 แล้ว up ใหม่) ✅ |
| ห้ามแก้ไฟล์ที่ apply แล้ว | เปลี่ยน schema = migration ใหม่เสมอ (AGENTS.md กฎข้อ 1, MASTER_PROMPT กฎข้อ 9) | code review |
| sqlc | หลังแก้ migration หรือ `db/queries` ต้อง `make sqlc` และ commit `internal/store` | CI `sqlc diff` ✅ |
| Seed | ข้อมูลอ้างอิงที่ระบบต้องมี (permissions, system roles) อยู่ใน migration; ข้อมูลตัวอย่าง/แบรนด์เริ่มต้นสร้างด้วย `api bootstrap` ไม่ใช่ migration | `TestCatalogMatchesDatabase` ✅ |
| Function / trigger | ใช้ `-- +goose StatementBegin/End` ครอบ (เช่น `set_updated_at()`) | goose |
| Online-safe | ตารางที่มีข้อมูลมาก: `CREATE INDEX CONCURRENTLY` ในไฟล์ที่ใส่ `-- +goose NO TRANSACTION`, เพิ่มคอลัมน์ NOT NULL แบบ 3 ขั้น (เพิ่มแบบ nullable → backfill เป็น batch → ตั้ง NOT NULL), เปลี่ยนชื่อคอลัมน์แบบ expand/contract ข้ามสอง release | code review (Phase 2+) |
| ลำดับ deploy | migration ต้องเข้ากันได้กับโค้ดเวอร์ชันก่อนหน้า (rolling deploy ได้) การลบคอลัมน์ทำหลังโค้ดเลิกใช้แล้วหนึ่ง release | release checklist ใน [TEST_PLAN.md](TEST_PLAN.md#release-gate-checklist) |
| ก่อน down ใน production | backup ก่อนทุกครั้ง (ดู DEPLOYMENT) | runbook |

แผน migration ถัดไป (ชื่อเป็นแผน อาจรวม/แยกได้ แต่เลขต้องเรียงต่อ):

| Migration | เนื้อหา | Phase |
|---|---|---|
| `00003_social_accounts` | `social_accounts`, `social_credentials`, `social_account_locks` | 2 |
| `00004_media` | `media_folders`, `media_assets` | 2 |
| `00005_posts` | `campaigns`, `content_templates`, `posts`, `post_versions`, `post_targets`, `post_media` | 2 |
| `00006_scheduling` | `posting_rules` (+ backfill จาก `brands.publishing_rules`), `posting_slots`, `post_schedules`, `queue_pauses` | 2 |
| `00007_publishing` | `publishing_jobs`, `publishing_attempts`, `publishing_logs` | 2 |
| `00008_approval` | `approval_requests`, `approval_history` | 2 |
| `00009_notifications` | `notifications` | 2 |
| `00010_integrations` | `integrations`, `articles`, `webhooks`, `webhook_deliveries`, FK `posts.article_id` | 4 |
| `00011_oauth_mcp` | `oauth_clients`, `oauth_grants`, `oauth_authorization_codes`, `oauth_refresh_tokens` | 4 |
| `00012_ai` | `ai_providers`, `ai_usage` | 5 |
| `00013_automation` | `automations`, `automation_runs`, `tcas_programs`, `tcas_deadlines` | 5 |
| `00014_analytics` | `analytics_snapshots`, `account_analytics_snapshots`, `api_usage` (ถ้ายังไม่สร้างใน Phase 3) | 6 |
