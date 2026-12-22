# Tracing และ Error tracking (NFR-OBS-03, 04)

ปิดอยู่ทั้งคู่จนกว่าจะตั้งค่า เมื่อไม่ตั้งค่า **ไม่มีข้อมูลใดออกจากเซิร์ฟเวอร์** ตัวแปรอยู่ใน `.env.example`

| ตัวแปร | ผล |
|---|---|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | ส่ง OpenTelemetry trace แบบ OTLP/HTTP ไปที่ `<endpoint>/v1/traces` |
| `OTEL_EXPORTER_OTLP_HEADERS` | header ที่ collector ต้องการ (เป็น secret) |
| `OTEL_TRACES_SAMPLER_ARG` | สัดส่วน trace ที่เก็บ 0-1 (ค่าเริ่มต้น 1) |
| `SENTRY_DSN` | ส่ง error ไป Sentry หรือ GlitchTip (เป็น secret) |
| `SENTRY_ENVIRONMENT` | ชื่อ environment ที่ติดไปกับ trace และ error |

`http://` ใช้ได้เฉพาะปลายทางในเครือข่ายภายในหรือ loopback ปลายทางสาธารณะต้องเป็น `https://` และไม่ตาม redirect

## Trace

API request → งานในคิว → scheduler → worker → เรียกแพลตฟอร์ม อยู่ใน trace เดียวกัน (เก็บ `traceparent` ในตาราง `publishing_jobs` และ `outbox_events`)
งานที่รันหลังผ่านไปเกิน 1 ชั่วโมง (โพสต์ที่ตั้งเวลาไว้, retry ช้า) เริ่ม trace ใหม่ที่มี link กลับไป trace เดิม
ไม่รับ `traceparent` จากภายนอก และไม่ส่ง trace header ไปยังแพลตฟอร์มหรือบริการอื่น

## สิ่งที่ส่งออก (allow-list)

- Trace: ชื่อขั้นตอนคงที่หรือ route pattern, HTTP method/status, UUID ของ workspace/post/target/job/event, ชื่อแพลตฟอร์ม, ครั้งที่ลอง, รหัสผลลัพธ์และรหัส error ของระบบ, ชนิด (Go type) ของ error, ชื่อ service และ version
- Error: ข้อความ log ระดับ error (เป็นค่าคงที่ใน source มี test บังคับ), ชนิดของ error, ชื่อฟังก์ชัน/ไฟล์/บรรทัดของโค้ดเรา, route pattern, UUID และรหัสเดียวกับข้างบน

ไม่มีข้อความโพสต์ ชื่อคน อีเมล IP token cookie URL query string ค่าใน SQL ข้อความ error ค่าของ panic ชื่อเครื่อง หรือข้อมูลจาก request

> UUID ของ workspace และโพสต์ยังนับเป็นข้อมูลส่วนบุคคลได้ ถ้าส่งไปบริการที่โฮสต์โดยผู้อื่น ให้พิจารณาตามกฎหมายคุ้มครองข้อมูลที่ใช้กับคุณ

## ถ้าปลายทางช้าหรือล่ม

ส่งเบื้องหลังผ่านคิวจำกัดขนาด เต็มแล้วทิ้ง หมดเวลา 2 วินาที ตอนปิดโปรแกรมรอไม่เกิน 3 วินาที ไม่ทำให้ request หรือการเผยแพร่ช้าลง
Error จากจุดเดียวกันส่งไม่เกิน 5 ครั้งต่อนาที รวมไม่เกิน 60 ครั้งต่อนาทีต่อ process

## ฝั่ง Browser (ยังไม่ทำ, ข้อเสนอ)

เปิดด้วยตัวแปรแยก, ส่งผ่าน endpoint ของเราเองไป DSN เดียวที่กำหนดไว้พร้อมจำกัดขนาดและความถี่, ส่งเฉพาะ error type และ stack, ไม่ส่ง URL ของหน้า (หน้า reset-password, invite, register/verify และ callback มี token ใน query), ไม่มี session replay
