# internal/platform/safehttp — SSRF-safe HTTP client (API คงที่)

สถานะ: ✅ มี test · ใช้กับทุก URL ที่ผู้ใช้หรือภายนอกส่งมา (link preview ตอนนี้, URL import/RSS/webhook ใน Phase 4–5)

## API

```go
c := safehttp.New(safehttp.Options{})              // zero value = ค่าปลอดภัยสำหรับ production
res, err := c.Get(ctx, rawURL)                    // *Response{StatusCode, Header, Body (≤ MaxBodyBytes), Truncated, FinalURL}
p, err := c.Preview(ctx, rawURL)                  // LinkPreview{url, final_url, title, description, image_url, site_name, status_code}
resp, err := c.Do(req)                            // custom method/headers; caller ปิด body เอง (ไม่จำกัดขนาด)
hc := c.HTTPClient()                              // *http.Client ที่มีการป้องกันครบ (ให้ library อื่นใช้)
u, err := safehttp.ValidateURL(raw)               // เฉพาะ http/https, ต้องมี host, ห้ามมี user:pass
blocked := safehttp.IsBlockedIP(netip.Addr)
og := safehttp.ParseOpenGraph(body, baseURL)
errors.Is(err, safehttp.ErrBlocked)               // ปลายทางถูกปฏิเสธ
errors.Is(err, safehttp.ErrTooManyRedirects)
```

`Options`: `ConnectTimeout` (5s), `Timeout` (10s รวม redirect + อ่าน body), `MaxBodyBytes` (2 MiB), `MaxRedirects` (3; ติดลบ = ไม่ตาม redirect), `UserAgent`, `AllowPrefixes` (อนุญาต prefix ที่ปกติถูกบล็อก — **ใช้ใน test หรือบริการภายในที่เชื่อถือได้เท่านั้น ห้ามรับจาก input**), `AllowAnyPort` (ค่าเริ่มต้นอนุญาตแค่ 80/443), `Lookup` (แทน DNS ใน test)

## สิ่งที่บล็อก

loopback, private (10/8, 172.16/12, 192.168/16, fc00::/7), link-local (169.254/16, fe80::/10), CGNAT 100.64/10, multicast, unspecified, 0/8, broadcast, 240/4, documentation/benchmark (192.0.2/24, 198.18/15, 2001:db8::/32 ฯลฯ), Teredo 2001::/32, metadata `169.254.169.254`, `fd00:ec2::254`, `169.254.170.2`; IPv4-mapped (`::ffff:a.b.c.d`), IPv4-compatible, NAT64 (`64:ff9b::/96`, `64:ff9b:1::/48`) และ 6to4 (`2002::/16`) ถูกแปลงเป็น IPv4 แล้วตรวจซ้ำ · ชื่อ `localhost`/`*.localhost` · host ที่ resolve ได้ทั้ง public และ private ถูกปฏิเสธทั้งหมด

ตรวจ 3 จุด: ก่อนส่ง request, ทุก redirect (CheckRedirect), และตอน dial (resolve เอง + dial ไปยัง IP ที่ตรวจแล้ว + `net.Dialer.Control` ตรวจ IP:port สุดท้าย) จึงกัน DNS rebinding ได้ · ไม่ใช้ proxy จาก environment

Tests: `TestIsBlockedIP`, `TestValidateURL`, `TestLoopbackBlockedByDefault` (httptest 127.0.0.1 ถูกบล็อก), `TestDefaultPortRestriction`, `TestRedirectToPrivateBlocked`, `TestRedirectLimit`, `TestDNSRebindingBlockedAtDial`, `TestBodyCapAndTimeout`, `TestPreviewParsesOpenGraph`
