# internal/media — คลังสื่อของแบรนด์ (FR-MED)

สถานะ: ✅ ทำเสร็จและมี test (S3 ทดสอบกับ httptest fake ที่บังคับ SigV4 เพราะดึง image MinIO ไม่ได้ในเครื่องนี้ · FFmpeg ⏳ ใช้เมื่อมี binary)

ทุกไฟล์เป็นของแบรนด์เดียว (`media_assets.brand_id`) และทุก handler ตรวจ `Access.CanAccessBrand` (ตอบ 404) · การเปลี่ยนข้อมูลอยู่ใน transaction เดียวกับ `audit.Record` · งานหนักไปที่ worker ผ่าน outbox `media.process`

## Flow การอัปโหลด

1. `POST /media/uploads` ตรวจชนิด/ขนาดที่ประกาศ + แบรนด์ + โฟลเดอร์ → สร้างแถว `status=uploading` แล้วตอบ URL สำหรับ PUT (S3 presigned หรือ `/api/v1/media-files/{token}` ของ local driver อายุ 15 นาที; Content-Type และขนาดถูกเซ็นไว้)
2. client `PUT` ไฟล์ไปที่ URL นั้นพร้อม headers ที่ได้รับ
3. `POST /media/{id}/complete` อ่าน 512 ไบต์แรก → ตรวจ magic bytes (`DetectMIME`: JPEG/PNG/GIF/WebP/MP4/MOV + `http.DetectContentType`) ถ้าไม่ตรงกับที่ประกาศ → `quarantined` + 422 `media_type_mismatch` (มี `reason_th`) · ตรวจขนาดจริง/limit · รูป: `image.DecodeConfig` (รวม WebP) + กัน decompression bomb (80 MP) + sha256 → ถ้าซ้ำในแบรนด์ตั้ง `duplicate_of` และตอบ `duplicate` (เตือน ไม่บล็อก) → `status=processing` + outbox `media.process`
4. worker (`HandleProcessEvent`) สร้าง `thumbnail` (ด้านยาว 400px) และ variants `1080x1350`, `1080x1080`, `1080x1920`, `1600x900` (crop กลางภาพ, ไม่ขยายภาพเล็ก, JPEG q85) เก็บที่ `thumbnails/YYYY-MM/<uuid>-<variant>.jpg` → `ready` · วิดีโอ: sha256 + duplicate + `VideoProcessor` (FFmpeg ถ้ามี `ffprobe` ใน PATH, ไม่งั้น `Noop` → `metadata.ffprobe = "unavailable"`) · idempotent (ข้ามถ้าไม่ใช่ `processing`)

Object key: `<purpose>s/YYYY-MM/<uuid>.<ext>` (เดือนตามเขตเวลาของแบรนด์) เช่น `posters/2026-12/…`, `reels/…`, `images/…`, `videos/…`, `thumbnails/…` ใน bucket `S3_BUCKET` (ค่าเริ่มต้น `dream-social-media`)

## Routes (mount ใต้ `/api/v1/workspaces/{workspaceID}` หลัง `workspace.Resolve`)

| Method | Path | Permission | Request | Response `data` |
|---|---|---|---|---|
| GET | /media | media.read | query `brand_id, folder_id, kind=image\|video\|gif, tag, q, cursor, limit≤200` | `[MediaAsset]` + `next_cursor` |
| POST | /media/uploads | media.manage | `{brand_id, filename, content_type, size_bytes, purpose?, folder_id?, alt_text?, tags?}` | 201 `{asset: MediaAsset, upload: {method:"PUT", url, headers, expires_at}}` |
| GET | /media/{mediaID} | media.read | query `url_ttl` (60–604800 s, ค่าเริ่มต้น MEDIA_URL_TTL) | `MediaAsset` (url/thumbnail_url/variants[].url signed, `url_expires_at`) |
| PATCH | /media/{mediaID} | media.manage | `{alt_text?, tags?, folder_id?: uuid\|null}` | `MediaAsset` |
| DELETE | /media/{mediaID} | media.manage | – | 204 · 409 `media_in_use` ถ้าใช้ในโพสต์ SCHEDULED/QUEUED/PROCESSING/PAUSED |
| POST | /media/{mediaID}/complete | media.manage | – | `{asset, duplicate: null\|{id, original_name, message_th}}` · 409 `upload_missing`/`media_not_uploading` · 422 `media_type_mismatch`/`size_mismatch`/`file_too_large`/`image_unreadable` |
| GET | /media/{mediaID}/usage | media.read | – | `[{post_id, title, status, version_no}]` |
| GET | /media-folders | media.read | query `brand_id` (บังคับ) | `[MediaFolder]` |
| POST | /media-folders | media.manage | `{brand_id, name, parent_id?}` | 201 `MediaFolder` |
| PATCH | /media-folders/{folderID} | media.manage | `{name?, parent_id?: uuid\|null}` (กันวงวน) | `MediaFolder` |
| DELETE | /media-folders/{folderID} | media.manage | – | 204 (ลบทั้ง subtree, ไฟล์ย้ายไป root) |

Route นอก workspace (mount บน **root router** นอก session/CSRF): `GET|PUT /api/v1/media-files/{token}` — signed URL ของ local driver (HMAC, มี exp, PUT ผูก content type + ขนาด) ใช้ `svc.FileRoutes(rootRouter)` · กับ S3 route ตอบ 404

`MediaAsset`: `{id, brand_id, folder_id, kind, purpose, status, storage_driver, storage_key, original_name, mime_type, size_bytes, width, height, duration_ms, sha256, duplicate_of, alt_text, tags, metadata, variants:{thumbnail|1080x1350|…:{key,width,height,mime_type,size_bytes,url}}, processing_error, url, thumbnail_url, url_expires_at, created_at, updated_at}`

## Go API

```go
st, err := media.OpenStorage(ctx, cfg.Media, cfg.AppURL.String(), storage.DeriveSigningKey(cfg.EncryptionKeys[cfg.EncryptionActiveKey]))
svc := media.New(pool, st, media.ConfigFrom(cfg.Media), nil /* auto: ffmpeg or noop */, log)
svc.Routes(wsRouter)            // workspace-scoped
svc.FileRoutes(rootRouter)      // /api/v1/media-files/{token}
svc.RegisterHandlers(handlers)  // outbox topic "media.process" → svc.HandleProcessEvent (worker)
svc.SignedURL(ctx, key, ttl)    // publishing.MediaResolver
svc.Open(ctx, key)              // publishing.MediaResolver
```

Env: `MEDIA_DRIVER` (local|s3), `MEDIA_LOCAL_DIR`, `S3_BUCKET`, `S3_REGION`, `S3_ENDPOINT` (R2/MinIO), `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_FORCE_PATH_STYLE`, `MEDIA_URL_TTL` (6h), `MEDIA_MAX_IMAGE_MB` (20), `MEDIA_MAX_VIDEO_MB` (1024) · signing key ของ local URL: derive จาก active `ENCRYPTION_KEYS` (หรือ `MEDIA_SIGNING_KEY` ถ้า lead เพิ่มใน config)

## Tests

`TestDetectMIME`, `TestCoverAndThumbnailSizes`, `TestNoopProcessorSelectedWithoutFFprobe`, `TestFFmpegProcessorWhenInstalled` (skip ถ้าไม่มี ffprobe), `TestMediaUploadProcessDuplicateAndQuarantine` (PDF ที่ตั้งชื่อ .jpg ถูก quarantine, ซ้ำในแบรนด์เดียวกันเท่านั้น, thumbnail + 4 variants), `TestMediaVideoWithoutFFprobe`, `TestMediaSignedURLExpiry`, `TestMediaTenantAndBrandIsolation`, `TestMediaFolders`
