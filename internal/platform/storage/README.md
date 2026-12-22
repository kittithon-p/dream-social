# internal/platform/storage — Object storage (local + S3/R2/MinIO)

สถานะ: ✅ มี test · S3 ทดสอบกับ httptest fake ที่ **บังคับ SigV4** (header `AWS4-HMAC-SHA256` หรือ presigned query) เพราะดึง image `minio/minio` ไม่ได้ในเครื่องนี้ (Docker Hub: pull access denied, quay.io: 401) — ไม่เคยเรียก AWS จริง

```go
type Storage interface {
    Driver() string // local | s3 | r2
    Bucket() string
    Put(ctx, key string, r io.Reader, size int64, contentType string) error
    Get(ctx, key string) (io.ReadCloser, error)
    ReadHead(ctx, key string, n int64) ([]byte, error) // magic-byte sniffing (S3: ranged GET)
    Stat(ctx, key string) (Object, error)
    Delete(ctx, key string) error
    PresignGet(ctx, key string, ttl time.Duration) (string, error)
    PresignPut(ctx, key, contentType string, size int64, ttl time.Duration) (url string, headers map[string]string, err error)
}
```

- `NewLocal(dir, publicBaseURL, signingKey)` — ไฟล์ใต้ `MEDIA_LOCAL_DIR` ผ่าน `os.Root` (กัน path traversal) · URL = `publicBaseURL + /api/v1/media-files/<token>` โดย token = base64(JSON{m,k,e,ct,sz}) + HMAC-SHA256 · `Local` เป็น `http.Handler` (GET/HEAD/PUT) ตรวจ method, อายุ, content type และขนาด · ใช้สำหรับ development เท่านั้น (config ปฏิเสธ local ใน production)
- `NewS3(ctx, S3Config{Bucket, Region, Endpoint, AccessKeyID, SecretAccessKey, ForcePathStyle})` — aws-sdk-go-v2 + presign (TTL ถูก clamp ที่ 7 วันตามข้อจำกัด SigV4) · endpoint ของ R2 (`*.r2.cloudflarestorage.com`) → driver `r2` · ปิด flexible checksum ที่ไม่จำเป็น (R2/MinIO)
- `Key(purpose, at, loc, id, ext)` → `posters|reels|images|videos|thumbnails/YYYY-MM/<uuid>.<ext>` · `VariantKey` → `thumbnails/YYYY-MM/<uuid>-<variant>.jpg` · `DeriveSigningKey(master)`

Tests: `TestKeyLayout`, `TestLocalSignedURLs` (expiry, tamper, PUT ผิดชนิด/ขนาด, traversal), `TestS3DriverAgainstSigV4Fake`
