# internal/socialaccounts — บัญชีโซเชียล (FR-SOC ส่วนจัดการบัญชี)

สถานะ: ✅ มี test (OAuth ทดสอบกับ provider double ไม่มี network) · 🧪 mock account สำหรับ development

## Routes (ใต้ `/api/v1/workspaces/{workspaceID}`)

| Method | Path | Permission | Request | Response `data` |
|---|---|---|---|---|
| GET | /capabilities | social_accounts.read | – | `{matrix: social.Matrix (มี reason_th), registered_providers: [string]}` |
| GET | /social-accounts | social_accounts.read | query `brand_id?` | `[SocialAccount]` |
| POST | /social-accounts/mock | social_accounts.manage | `{brand_id, display_name, external_account_id?, publish_mode?}` | 201 `SocialAccount` · 403 `mock_disabled` ถ้า registry ไม่มี mock (production) |
| GET | /social-accounts/connect/{provider}/start | social_accounts.manage + session | query `brand_id` | `{authorize_url, redirect_uri, expires_at}` + cookie `ds_oauth_state_<ต้นค่า state>` ใบละหนึ่งการล็อกอิน จึงเริ่มพร้อมกันหลายแท็บได้ (HttpOnly, เข้ารหัส: state + PKCE verifier + ws + brand + user, 15 นาที) |
| POST | /social-accounts/connect/{line_oa\|bluesky} | social_accounts.manage + session, จำกัด 20 ครั้ง/15 นาที | LINE `{brand_id, channel_id, channel_secret}` · Bluesky `{brand_id, server?, handle, app_password}` | 201 `SocialAccount` (422 `connect_failed`); ความลับไม่ถูกส่งกลับ ไม่ log ไม่เข้า audit |
| POST | /social-accounts/connect/mastodon/start | social_accounts.manage + session | `{brand_id, instance}` | `{authorize_url, redirect_uri, expires_at}` + cookie state ที่เก็บ app credential แบบเข้ารหัส · จากนั้นใช้ callback และ finish เดิม |
| GET | /social-accounts/{accountID}/pinterest-boards | social_accounts.read | – | `[{id, name, privacy}]` (422 `boards_unavailable` พร้อม `params.reason` = `reconnect`, `rate_limited`, `temporary`, `rejected`; `credential_missing`) |
| GET | /social-accounts/{accountID}/tiktok-creator | social_accounts.read | – | `{nickname, username, reviewed, privacy_levels, comment_disabled, duet_disabled, stitch_disabled, max_video_seconds}` ถามจาก TikTok ทุกครั้ง (422 `creator_unavailable` เหตุผลเหมือนแถวบน, `credential_missing`, `not_tiktok`) |
| POST | /social-accounts/connect/{provider}/finish | social_accounts.manage + session | `{connection_token, external_account_ids:[...]}` | 201 `[SocialAccount]` (สร้างหรือ reconnect; 409 `account_in_other_brand`) |
| GET | /social-accounts/{accountID} | social_accounts.read | – | `SocialAccount` + `credential: {auth_type, scopes, expires_at, refresh_expires_at, last_refreshed_at, refresh_failures}` (ไม่มี token) |
| PATCH | /social-accounts/{accountID} | social_accounts.manage | `{display_name?, timezone?, capability_flags?, publish_mode?, confirm_live?}` | `SocialAccount` · เปลี่ยนเป็น `live` ต้อง `confirm_live: true` (422 `confirmation_required`) และต้องเป็น session ไม่ใช่ API key (403 `session_required`) · audit `social_account.publish_mode` |
| DELETE | /social-accounts/{accountID} | social_accounts.manage | – | 204 (soft delete + ลบ credential) · 409 `account_in_use` ถ้ามี target ที่ตั้งเวลาอยู่ |
| POST | /social-accounts/{accountID}/validate | social_accounts.manage | – | `{valid, account, error?: {kind, code, message, reason_th}}` · auth_expired → status `needs_reconnect` + แจ้งเตือน |

Route นอก workspace (mount ใต้ `/api/v1` หลัง authentication + RequireUser): `GET /api/v1/social-accounts/callback/{provider}?code&state` → `{provider, workspace_id, brand_id, candidates:[{external_account_id, display_name, username, avatar_url, account_type, instance_url, already_connected}], connection_token, expires_at}` — ตรวจ state กับ cookie แบบ constant time, ผู้ใช้เดียวกัน, ยังไม่หมดอายุ, ใช้ครั้งเดียว · token ของแพลตฟอร์มไม่ถูกส่งถึงเบราว์เซอร์ (อยู่ใน connection_token ที่เข้ารหัสด้วย AAD `oauth_pending:<user>`)

Redirect URI ที่ลงทะเบียนกับแพลตฟอร์ม: `APP_URL/social-accounts/callback/<provider>` (หน้าเว็บที่ส่ง code+state ต่อมาที่ API)

`SocialAccount`: `{id, brand_id, provider, external_account_id, instance_url, display_name, username, avatar_url, account_type, status, publish_mode, capability_flags, timezone, rate_limited_until, last_validated_at, last_error_code, provider_available, created_at, updated_at}`

## Credential helpers (signature คงที่ — publishing engine ใช้)

```go
func SaveCredential(ctx context.Context, q *store.Queries, keys *security.Keyring, workspaceID, accountID uuid.UUID, authType string, c social.Credential) error
func LoadCredential(ctx context.Context, q *store.Queries, keys *security.Keyring, accountID uuid.UUID) (social.Credential, error) // ไม่มีแถว → error wrap pgx.ErrNoRows
```

รูปแบบเก็บตรงกับ `publishing.KeyringCredentials`: `access_token_enc`/`refresh_token_enc` = `keys.Encrypt(token, "social_credential:<account_id>")`, `extra_enc` = AAD เดียวกันบน JSON ของ `Extra` · scopes/expires_at เป็นคอลัมน์ปกติ · ciphertext ที่คัดลอกไปบัญชีอื่นถอดไม่ได้

## Go API

```go
svc := socialaccounts.New(pool, keys, registry, notifier, cfg.AppURL.String(), cfg.CookieSecure)
svc.Routes(wsRouter)
svc.CallbackRoutes(apiV1RouterBehindRequireUser)
```

Tests: `TestCredentialRoundTripAndAAD`, `TestSocialAccountsCRUDAndLiveConfirmation`, `TestMockAccountsDisabledWithoutMockProvider`, `TestOAuthConnectFlow`
