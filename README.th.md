# Dream Social

[English](README.md)

Dream Social คือระบบจัดการโซเชียลมีเดียที่ติดตั้งและดูแลบนเซิร์ฟเวอร์ของตัวเอง เขียนโพสต์ครั้งเดียว ปรับให้เหมาะกับแต่ละแพลตฟอร์ม ส่งอนุมัติ ตั้งเวลา และเผยแพร่ได้จากหน้าเว็บหรือผ่านผู้ช่วย AI ที่รองรับ MCP ใช้ได้กับทุกแบรนด์ ธุรกิจ ครีเอเตอร์ หรือทีม โดยไม่จำกัดจำนวน

> **สถานะ: กำลังพัฒนา** การโพสต์ทำงานครบขั้นตอนกับแพลตฟอร์มจำลองในตัว ส่วนตัวเชื่อมแพลตฟอร์มจริงทดสอบกับเซิร์ฟเวอร์จำลองเท่านั้น ยังไม่เคยใช้กับบัญชีจริง และปิดการโพสต์จริงไว้เป็นค่าเริ่มต้น จึงยังไม่ควรใช้กับบัญชีที่ใช้งานจริง ดูรายละเอียดใน [PROGRESS.md](PROGRESS.md)

## ทำอะไรได้บ้าง

| ส่วน | ความสามารถ | สถานะ |
|---|---|---|
| โพสต์ | แคปชันเดียวปรับรายแพลตฟอร์ม, คลังสื่อ, ติดตามลิงก์ (UTM), คอมเมนต์แรก, ดูตัวอย่าง, แบบร่าง, เทมเพลต, แคมเปญ | ใช้ได้ |
| วางแผน | ปฏิทินลากย้ายได้, คิว, ระยะห่างขั้นต่ำ, จำนวนต่อวัน, ช่วงงดโพสต์, วันหยุด, หาเวลาว่างถัดไป, หยุดฉุกเฉิน | ใช้ได้ |
| ทีม | หลาย Workspace, แบรนด์ไม่จำกัด, 9 บทบาทและสร้างเพิ่มได้, อนุมัติหลายระดับ, บันทึกกิจกรรม | ใช้ได้ |
| ความปลอดภัย | ยืนยันตัวตนสองขั้นตอน, เข้ารหัสสิทธิ์ของบัญชี, API key จำกัดขอบเขต, แยกข้อมูลระหว่างแบรนด์และ Workspace | ใช้ได้ |
| แพลตฟอร์ม | Facebook, Instagram, Threads, X, TikTok, YouTube, LinkedIn Pages, Pinterest, LINE Official Account, Google Business, Bluesky, Mastodon | เขียนแล้ว ยังไม่เคยใช้กับบัญชีจริง |
| ผู้ช่วย AI | MCP server พร้อม OAuth สำหรับ ChatGPT, Claude และตัวอื่น ใช้ได้ 31 จาก 44 คำสั่ง | ยังไม่ได้ลองกับผู้ช่วยจริง |
| เว็บไซต์ | โพสต์อัปเดตตามบทความจาก Ghost, WordPress หรือ RSS | มีเฉพาะ API ยังไม่มีหน้าเว็บ |
| AI ช่วยเขียน, ระบบอัตโนมัติ, สถิติ | | กำลังทำ |

หน้าเว็บมีภาษาอังกฤษและไทย ข้อความบางส่วนจากเซิร์ฟเวอร์ยังมีเฉพาะภาษาไทย

## ลองบนเครื่องของคุณ

ต้องมี Go 1.27.5 ขึ้นไป, Node.js 22.12 ขึ้นไป และ Docker

```bash
git clone https://github.com/kittithon-p/dream-social.git && cd dream-social
cp .env.example .env
# Edit .env: ENCRYPTION_KEYS=v1:<output of: openssl rand -base64 32>,
# BOOTSTRAP_EMAIL and BOOTSTRAP_PASSWORD (at least 12 characters) for your first sign-in.
make dev-up                 # PostgreSQL, Redis and Mailpit (http://localhost:8025) in Docker
make migrate-up
make bootstrap              # creates your account and workspace
make run-api                # terminal 1, :8080
make run-worker             # terminal 2
make run-scheduler          # terminal 3
cd apps/web && npm install && npm run dev    # terminal 4, http://localhost:3000
```

เข้าสู่ระบบ สร้างแบรนด์ แล้วเพิ่ม**บัญชีจำลอง**ในหน้าบัญชีโซเชียล เพื่อลองครบทุกขั้นตอนโดยไม่โพสต์ออกไปที่ไหน คำสั่ง `make seed-test-users` เพิ่มผู้ใช้ทดสอบครบทุกบทบาท (เฉพาะ localhost) โดยมี editor หนึ่งคนที่เห็นเฉพาะแบรนด์แรก (ถ้ายังไม่มีแบรนด์ สคริปต์จะสร้างแบรนด์ทดสอบให้)

## ติดตั้งบนเซิร์ฟเวอร์

[docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) อธิบายการติดตั้งด้วย Docker Compose พร้อม HTTPS อัตโนมัติบนเซิร์ฟเวอร์เครื่องเดียว ตรวจไฟล์ตั้งค่าแล้ว แต่ยังไม่เคยทดสอบติดตั้งจริงครบทั้งระบบ

ถ้าจะโพสต์จริง ต้องมีแอปนักพัฒนาหรือสิทธิ์ของตัวเองในแต่ละแพลตฟอร์ม บางแห่ง เช่น Meta และ TikTok ต้องรอตรวจแอปก่อน ดูสิ่งที่แต่ละแพลตฟอร์มอนุญาตและต้องใช้ใน [docs/SOCIAL_API_MATRIX.md](docs/SOCIAL_API_MATRIX.md) และต้องเปิดการโพสต์สองชั้น คือ `ALLOW_REAL_PUBLISHING=true` ของเซิร์ฟเวอร์ และโหมดใช้งานจริงของแต่ละบัญชี

## พัฒนาต่อ

```bash
make test        # เทสต์ Go พร้อม race detector กับ PostgreSQL ชั่วคราว
make lint        # go vet และ golangci-lint
make web-check   # ESLint, TypeScript, Vitest และ build ของ Next.js
```

เริ่มอ่านที่ [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) และ [api/openapi.yaml](api/openapi.yaml) วิธีร่วมพัฒนาอยู่ใน [CONTRIBUTING.md](CONTRIBUTING.md) และวิธีแจ้งช่องโหว่อยู่ใน [SECURITY.md](SECURITY.md)

## สัญญาอนุญาต

[PolyForm Noncommercial 1.0.0](LICENSE.md): ใช้ แก้ไข และแจกต่อได้เพื่อใช้ส่วนตัวหรือจุดประสงค์อื่นที่ไม่ใช่เชิงพาณิชย์ ห้ามนำไปขายหรือใช้เชิงพาณิชย์ ฉบับภาษาอังกฤษใน LICENSE.md เป็นฉบับที่มีผล
