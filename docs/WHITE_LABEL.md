# White label

เปลี่ยนชื่อและหน้าตาของ **ระบบที่คุณติดตั้งเอง** ได้ เช่น ใช้ชื่อองค์กรของคุณ ฟีเจอร์นี้ไม่ได้ให้สิทธิ์นำไปขายต่อ: license ของซอฟต์แวร์คือ [PolyForm Shield 1.0.0](../LICENSE.md) ธุรกิจใช้กับงานของตัวเองได้ แต่ห้ามนำไปให้บริการที่แข่งขันกับผู้สร้าง การใช้นอกเหนือจากนั้นต้องได้รับอนุญาตจากเจ้าของก่อน

ทุกค่าไม่บังคับ ค่าว่างคือแบบเดิม ค่าที่ผิดทำให้โปรแกรมไม่เริ่มทำงานพร้อมบอกสาเหตุ ตั้งค่าเดียวกันให้ api, worker, scheduler และ mcp-server แล้ว restart

| ตัวแปร | ความหมาย |
|---|---|
| `BRAND_NAME` | ชื่อที่ผู้ใช้เห็น (บรรทัดเดียว ไม่เกิน 40 ตัว) รวมถึงอีเมล ชื่อใน authenticator app และ MCP |
| `BRAND_LOGO_FILE`, `BRAND_ICON_FILE` | ไฟล์ PNG หรือ WebP ไม่เกิน 512 KB (โลโก้ ≤ 2048 px, ไอคอน ≤ 1024 px) ไม่รับ SVG |
| `BRAND_COLOR` | `#RRGGBB` สีหลัก ต้องตัดกับพื้นหลังทั้งโหมดสว่างและมืดอย่างน้อย 3:1 (สีโทนกลาง) ระบบเลือกตัวอักษรขาวหรือดำให้ |
| `BRAND_MAIL_FROM_NAME`, `BRAND_MAIL_FOOTER` | ชื่อผู้ส่งอีเมล และข้อความหนึ่งบรรทัดท้ายอีเมล |
| `BRAND_TERMS_URL`, `BRAND_PRIVACY_URL` | ลิงก์ `https://` ที่แสดงหน้าเข้าสู่ระบบ |

container เป็นแบบ read-only จึงต้อง mount ไฟล์รูปเข้าไป เช่น ใน `docker-compose.override.yml`:

```yaml
services:
  api:
    volumes: ["./branding:/branding:ro"]
    environment: {BRAND_ICON_FILE: /branding/icon.png}
```

สิ่งที่ไม่เปลี่ยนตาม brand เพราะระบบอื่นพึ่งพาอยู่: ชื่อแอปที่ลงทะเบียนกับ Mastodon (ใช้จำโพสต์ของเราเพื่อไม่ส่งซ้ำ), ชื่อ implementation ของ MCP, header `X-DS-*`, ชื่อ cookie และ prefix ของ token ส่วนชื่อ license และลิงก์ source code แสดงเสมอ
