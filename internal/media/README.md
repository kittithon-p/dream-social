# internal/media — คลังสื่อของแบรนด์ (FR-MED)

สถานะ: ✅ ทำเสร็จและมี test (S3 ทดสอบกับ httptest fake ที่บังคับ SigV4 เพราะดึง image MinIO ไม่ได้ในเครื่องนี้ · การแปลงวิดีโอ: เลือกเปิด ดูหัวข้อด้านล่าง)

ทุกไฟล์เป็นของแบรนด์เดียว (`media_assets.brand_id`) และทุก handler ตรวจ `Access.CanAccessBrand` (ตอบ 404) · การเปลี่ยนข้อมูลอยู่ใน transaction เดียวกับ `audit.Record` · งานหนักไปที่ worker ผ่าน outbox `media.process`

## Flow การอัปโหลด

1. `POST /media/uploads` ตรวจชนิด/ขนาดที่ประกาศ + แบรนด์ + โฟลเดอร์ → สร้างแถว `status=uploading` แล้วตอบ URL สำหรับ PUT (S3 presigned หรือ `/api/v1/media-files/{token}` ของ local driver อายุ 15 นาที; Content-Type และขนาดถูกเซ็นไว้)
2. client `PUT` ไฟล์ไปที่ URL นั้นพร้อม headers ที่ได้รับ

> อัปโหลดเขียนได้เฉพาะ key ใต้ `incoming/`; ตอน complete ระบบคัดลอก (server-side copy) ไปยัง key ใหม่ที่ไม่เคยออก URL ให้ แล้วจึงตรวจไฟล์ชุดนั้น ไฟล์ที่ตรวจแล้วจึงถูกเขียนทับไม่ได้ แนะนำตั้ง lifecycle ของ bucket ให้ลบ `incoming/` ที่ค้างเกิน 1 วัน
3. `POST /media/{id}/complete` อ่าน 512 ไบต์แรก → ตรวจ magic bytes (`DetectMIME`: JPEG/PNG/GIF/WebP/MP4/MOV + `http.DetectContentType`) ถ้าไม่ตรงกับที่ประกาศ → `quarantined` + 422 `media_type_mismatch` (มี `reason_th`) · ตรวจขนาดจริง/limit · รูป: `image.DecodeConfig` (รวม WebP) + กัน decompression bomb (40 MP; ถอดรหัสทีละรูปใน worker) + sha256 → ถ้าซ้ำในแบรนด์ตั้ง `duplicate_of` และตอบ `duplicate` (เตือน ไม่บล็อก) → `status=processing` + outbox `media.process`
4. worker (`HandleProcessEvent`) สร้าง `thumbnail` (ด้านยาว 400px) และ variants `1080x1350`, `1080x1080`, `1080x1920`, `1600x900` (crop กลางภาพ, ไม่ขยายภาพเล็ก, JPEG q85) เก็บที่ `thumbnails/YYYY-MM/<uuid>-<variant>.jpg` → `ready` · วิดีโอ: sha256 + duplicate + `VideoProcessor` (FFmpeg ถ้ามี `ffprobe` ใน PATH, ไม่งั้น `Noop` → `metadata.ffprobe = "unavailable"`) · idempotent (ข้ามถ้าไม่ใช่ `processing`)

Object key: `<purpose>s/YYYY-MM/<uuid>.<ext>` (เดือนตามเขตเวลาของแบรนด์) เช่น `posters/2026-12/…`, `reels/…`, `images/…`, `videos/…`, `thumbnails/…` ใน bucket `S3_BUCKET` (ค่าเริ่มต้น `dream-social-media`)

## การเตรียมวิดีโอ (P2-06)

ไฟล์เดียวใช้ได้ทุกแพลตฟอร์ม (ตอนอัปโหลดยังไม่รู้ปลายทาง): MP4, moov อยู่ต้นไฟล์, ไม่มี edit list, H.264 yuv420p, ด้านยาว ≤ 1920, 23–60 fps คงที่, ≤ 25 Mbps, AAC ≤ 48 kHz ≤ 2 ช่อง, ไม่มี metadata จากกล้อง/โทรศัพท์ (เช่น พิกัด)

| สิ่งที่พบ | ทำ |
|---|---|
| เข้าเกณฑ์แล้ว | ไม่แตะ |
| codec ได้ แต่เป็น MOV / moov ท้ายไฟล์ / edit list / มีพิกัด | remux (copy stream) |
| เฉพาะเสียงไม่เข้าเกณฑ์ | copy ภาพ แปลงเสียง |
| อื่น ๆ (HEVC, 10-bit, HDR → tone map, 4K, interlace, fps) | แปลงใหม่ |

- **ไม่แก้** ความยาว ขนาดไฟล์ และอัตราส่วนภาพ (ไม่ตัด ไม่ครอป) — เป็นหน้าที่ตัวตรวจโพสต์ · 4K ถูกย่อเป็น 1920 แม้ YouTube รับได้ (ไฟล์ต้นฉบับยังอยู่ เผื่อเลือกต่อแพลตฟอร์มในอนาคต) · ไม่ตรวจ closed GOP ของไฟล์ที่ไม่ได้แปลง · ยังไม่ได้ทดสอบกับ container ที่ถูก OOM kill จริง (ทดสอบด้วยการจำลอง) · ไฟล์ที่มี data track หรือ chapters ถูก remux เพื่อลบ · worker ตั้งตัวเองเป็น non-dumpable และ transcoder ได้เฉพาะตัวแปรที่จำเป็น
- ไฟล์ที่แปลงแล้วกลายเป็นไฟล์ของ asset (สลับตอนยังเป็น `processing`) ต้นฉบับเก็บไว้ที่ `metadata.original`
- ผลการแปลงถูกวัดก่อนใช้ (ความยาว ขนาดภาพ codec เสียง) เพราะ ffmpeg จบสำเร็จได้แม้ถูกตัด · ถูก kill/หมดเวลา/ดิสก์เต็ม = ลองใหม่ สูงสุด 4 ครั้ง แล้วเก็บไฟล์เดิมพร้อมคำเตือน
- `metadata.video.status`: `ok`, `queued`, `converted`, `unconverted` (มี `reason`; composer เตือน `video_not_converted`), `failed`

### เปิดใช้

- ค่าเริ่มต้น `VIDEO_TRANSCODING=false`: ไม่เข้าคิวแปลง ถ้ามี ffprobe ในเครื่องจะตรวจและเตือนเท่านั้น
- Docker: ตั้ง `VIDEO_TRANSCODING=true` แล้ว `docker compose --profile video up -d` (service `transcoder`: คิว `media` แยก, ครั้งละ 1 งาน, จำกัด RAM/CPU, temp บนดิสก์) worker หลักไม่รับคิว `media` จึง ffmpeg ล้มไม่กระทบการส่งโพสต์ · **ถ้าเปิดค่านี้โดยไม่รัน transcoder วิดีโอจะค้าง `processing`**
- ไม่ใช้ Docker: ติดตั้ง ffmpeg ให้ worker (ค่า `WORKER_QUEUES` ว่าง = รับทุกคิว)
- ความปลอดภัย: ไม่ใช้ shell, argument คงที่, บังคับ demuxer MP4/MOV + `protocol_whitelist file`, env ว่าง, kill ทั้ง process group, ไม่แปลงไฟล์ใหญ่กว่า 4096×2304 หรือยาวเกิน 30 นาที
- local storage กับ transcoder ต้องเห็นโฟลเดอร์ media เดียวกัน (compose ปัจจุบันไม่มี volume ของ media ให้ service ใดเลย ใช้ S3)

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

## การลบไฟล์จริง (`purge.go`)

ลบสื่อ = ซ่อนทันที · หลัง `MEDIA_DELETED_RETENTION` (ค่าเริ่มต้น 168h) job `media_purge` ของ scheduler ลบไฟล์ต้นฉบับ ไฟล์ที่แปลง รูปย่อ และ variant แล้วตั้ง `purged_at` (ทำซ้ำได้หลังล่ม) · ไม่ลบระหว่างที่ปลายทางที่ใช้ไฟล์ยัง SCHEDULED/QUEUED/PROCESSING/PAUSED/UNKNOWN/FAILED · โพสต์ที่มีสื่อที่ลบแล้วตั้งเวลา/เผยแพร่ใหม่ไม่ได้ (`media_deleted`) · job เดียวกันลบการอัปโหลดที่ค้างเกิน 24 ชม. และ object ใต้ `incoming/` ที่ไม่มีเจ้าของ (S3 ต้องมีสิทธิ์ ListBucket)

## ข้อมูลส่วนบุคคลในไฟล์ (`clean.go`)

รูป (JPEG, PNG, WebP, GIF) ถูกลบ EXIF รวมพิกัด GPS, XMP, IPTC, comment และรูปย่อที่ฝังมา ทันทีที่อัปโหลด ทุกการติดตั้ง โดยไม่บีบอัดใหม่ (ยกเว้นรูปที่ต้องหมุนตาม EXIF: หมุนจริงแล้วบันทึกใหม่ และ WebP นิ่งที่ต้องหมุนจะกลายเป็น JPEG/PNG) · เก็บ ICC profile ไว้ · ไฟล์ที่มีอยู่เดิมถูกล้างโดย worker หลัง migrate และก่อนเผยแพร่ · ไฟล์ที่ยังไม่ล้างจะไม่ถูกออก URL

วิดีโอ (MP4/MOV): กล่อง `udta`/`meta`/`uuid` (ยกเว้นตัวบอกว่าเป็นวิดีโอ 360°), เวลาสร้างไฟล์ และ **ทุก track ที่ไม่ใช่ภาพหรือเสียง** (พิกัดของกล้อง action/โดรน/มือถือ รวมถึง track คำบรรยายและ timecode) ถูกล้างเป็นศูนย์โดยไม่เข้ารหัสใหม่ · คำบรรยายที่ต้องการให้แสดงต้องฝังในภาพ

API ไม่ถอดรหัสรูป: รูปที่ต้องหมุนจะถูกล้างทันที (เหลือเพียงป้ายบอกทิศ) แล้ว worker หมุนให้ · รูปใหญ่เกิน 200 MB เมื่อถอดรหัสจะไม่หมุนแต่คงป้ายทิศไว้ · ไฟล์เก่าที่ถูกแทนที่จะถูกลบหลังพ้น `MEDIA_URL_TTL` · ไฟล์ที่มีอยู่ก่อนอัปเดตถูกล้างทีละน้อยโดย job `media_clean` ของ scheduler (คิว low)
