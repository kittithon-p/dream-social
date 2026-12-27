# CHANGELOG

รูปแบบตาม [Keep a Changelog](https://keepachangelog.com/) · เวอร์ชันตาม SemVer (ยังไม่ออก release)

## Install check (unreleased)

- Fixed: every published port of the compose files can be changed; the development seed follows the configured ports; a failed off-site upload no longer loses the record of the local backup.
- Added: a local trial of the production setup, a daily backup schedule (systemd and cron) with a check, `docs/OPERATOR_SECURITY.md`; `docs/DEPLOYMENT.md` is now English (Thai in `DEPLOYMENT.th.md`).

## [Unreleased]

### Changed — เผยแพร่โดยไม่ต้องขออนุมัติ (2026-12-28)
- ผู้ที่มีสิทธิ์เผยแพร่ (`posts.publish`) ในแบรนด์นั้น ตั้งเวลาหรือเผยแพร่โพสต์ได้เลย ไม่ต้องกดส่งอนุมัติก่อน ทั้งจากหน้าเขียนโพสต์ รายละเอียดโพสต์ รายการร่าง และโพสต์ซ้ำ; คนอื่นยังทำตามนโยบายอนุมัติของแบรนด์ (ADR-022)
- โพสต์ที่กำลังรอผู้ตรวจหรือถูกปฏิเสธ ผู้มีสิทธิ์เผยแพร่ได้หลังหน้าเว็บเตือน; ประวัติบันทึกว่าใครเผยแพร่โดยไม่มีการอนุมัติ
- แบรนด์ที่ตั้ง "ผู้อนุมัติต้องเป็นคนละคน" ไม่กั้นคนที่มีสิทธิ์เผยแพร่อีก ถ้าต้องการให้ทุกโพสต์มีคนที่สองตรวจ ให้ใช้บทบาทที่ไม่มีสิทธิ์นี้
- AI agent และแอปที่ต่อผ่าน MCP ยังต้องรอคนอนุมัติเสมอ; โพสต์ซ้ำที่ตั้งไว้ก่อนอัปเดตยังขออนุมัติเหมือนเดิม
- API: `version_id` (ไม่บังคับ) ตอนตั้งเวลา เผยแพร่ และสร้างโพสต์ซ้ำ กันการเผยแพร่ข้อความที่คนอื่นเพิ่งแก้; ประวัติการอนุมัติมี action ใหม่ `released`

### Changed — วันที่และเวลา (2026-12-28)
- วันที่และเวลาแสดงตามภาษาที่เลือกในรูปแบบเดียวกันทุกหน้า ทั้งในข้อความ อีเมล และการแจ้งเตือน (เช่น ไทย "27 ธ.ค. 2569 23:19", ญี่ปุ่น "2026年12月27日 23:19"); ทุกภาษาใช้เวลาแบบ 24 ชั่วโมง
- ช่องเลือกวันที่ เวลา และเดือน เป็นของระบบเองทั้งหมด ชื่อวัน ชื่อเดือน และลำดับวันเดือนปีตามภาษาที่เลือก (เดิมตามภาษาของเบราว์เซอร์); เขตเวลาและค่าที่เก็บไว้ไม่เปลี่ยน
- ปฏิทิน: ชั่วโมงและชื่อสัปดาห์แสดงแบบเดียวกับหน้าอื่น (เดิมเกาหลี อาหรับ และฮินดีเป็นเวลา 12 ชั่วโมง, จีนและญี่ปุ่นเป็น 2026/12/28); หัวตารางเดือนใช้ชื่อวันแบบย่อในภาษาที่ตัวอักษรเดียวซ้ำกัน (เช่น รัสเซีย "пн вт ср" แทน "П В С")

### Changed — หน้าสร้างโพสต์ (2026-12-27)
- เรียงช่องใหม่ให้กรอกจากบนลงล่างได้โดยไม่ต้องย้อน: แบรนด์และรูปแบบ → สื่อ → บัญชีปลายทาง → เนื้อหา → แคมเปญและลิงก์ → ชื่อโพสต์และวันหมดอายุ (สื่อมาก่อนบัญชี เพราะ Instagram เลือกได้เมื่อมีรูปหรือวิดีโอแล้ว)
- กดส่งอนุมัติแล้วยังขาดช่องไหน หน้าเลื่อนไปที่ช่องนั้น; บอกตั้งแต่แรกว่าต้องส่งอนุมัติก่อนตั้งเวลาหรือเผยแพร่; ใต้คอมเมนต์แรกบอกว่าแพลตฟอร์มไหนใช้ไม่ได้
- คอมเมนต์แรกที่เขียนให้แพลตฟอร์มเดียวไม่ทำให้บัญชีของแพลตฟอร์มอื่นขึ้นเตือน

### Fixed — ตรวจขั้นตอนใช้งานทั้งระบบ (2026-12-27)
- เขียนโพสต์: แก้โพสต์ที่รออนุมัติแล้วกดส่งไม่ขึ้น error อีก; ใช้เทมเพลตจะถามก่อนแทนข้อความ; เลือก LINE กลับได้; ยังไม่เลือกแบรนด์ หน้าบอกให้เลือกก่อน แทนช่องสีเทาทั้งหน้า
- หลังเขียน: อนุมัติหรือตีกลับได้จากหน้าโพสต์; ผู้เขียนเห็นเหตุผลที่ถูกตีกลับในหน้าแก้ไข; โพสต์ที่ยกเลิกหรือหมดอายุหาเจอในรายการร่าง; หยุดโพสต์ซ้ำจะถามก่อน; ปฏิทินมีปุ่มสร้างโพสต์
- ฟอร์มต่าง ๆ บอกว่าขาดอะไรและเลื่อนไปที่ช่องนั้น; แตะนอกหน้าต่างแล้วสิ่งที่พิมพ์ไม่หาย; error รายช่องจากเซิร์ฟเวอร์แปลเป็นภาษาของผู้ใช้
- เชื่อมต่อบัญชีใหม่ได้จากบัญชีที่มีปัญหาโดยตรง พร้อมบอกแบรนด์และบัญชีที่ต้องใช้ล็อกอิน; แบรนด์ที่ยังไม่มีบัญชีมีปุ่มไปเชื่อมต่อ
- หน้า Integrations บอกที่อยู่ MCP และวิธีเชื่อม (คำอธิบายเดิมเรื่อง API key ผิด: MCP รับเฉพาะการล็อกอินแบบ OAuth)
- ผู้ใช้ที่ยังไม่มี Workspace เปิดหน้าได้แล้ว (เดิมหน้าพัง); เปิดคำเชิญด้วยบัญชีผิดจะบอกว่าต้องทำอะไร; รหัสกู้คืนและค่าที่พิมพ์ไว้ไม่หายเมื่อสลับแท็บ
- มือถือ: เมนูท้ายแถวไม่ล้นจอ, แท็บแรกเลื่อนถึง, เมนูปิดเองหลังเปลี่ยน Workspace
- อนุมัติ: ปุ่มอนุมัติปิดพร้อมบอกเหตุผลเมื่อเป็นโพสต์ของตัวเองที่ต้องให้คนอื่นอนุมัติ หรืออนุมัติไปแล้วหนึ่งขั้น; การตีกลับผูกกับเนื้อหาที่เห็นอยู่จริง
- คำเชิญ: ล็อกอินด้วย Google หรือการยืนยันสองขั้นตอนแล้วกลับมารับคำเชิญต่อได้; ถ้าใส่รหัสผ่านในหน้าคำเชิญแล้ว ระบบบอกว่าเข้าร่วมแล้วแทนการให้รับซ้ำ
- แบรนด์ที่ถูกเก็บระหว่างเขียนโพสต์ไม่ทิ้งแคมเปญ สื่อ หรือบัญชีของแบรนด์เดิมไว้ในโพสต์; ตัวเลือกการแจ้งเตือนที่กดระหว่างบันทึกไม่หาย
- โหลดข้อมูลใหม่ไม่สำเร็จ (เช่น เน็ตหลุดหรือเซิร์ฟเวอร์กำลังอัปเดต) หน้าที่เปิดอยู่และข้อความที่กำลังพิมพ์ไม่หายอีก มีแถบบอกใต้แถบบนแทน
- แคมเปญที่ถูกลบระหว่างเขียนโพสต์: ช่องแคมเปญบอกว่าถูกลบแล้วและให้เลือกใหม่ (เดิมบันทึกไม่ได้โดยไม่เห็นเหตุผลที่ช่อง)
- เชื่อมต่อบัญชีเข้าแบรนด์อื่นแล้วเห็นบัญชีในรายการทันที; ปุ่มอนุมัติรอจนประวัติการอนุมัติโหลดเสร็จ; ออกจากระบบหรือมีคนอื่นล็อกอินในแท็บหนึ่ง แท็บอื่นล้างข้อมูลของคนเดิมทันที
- แก้แค่ชื่อโพสต์ที่อนุมัติหรือตั้งเวลาไว้ ไม่ถามเรื่องอนุมัติใหม่ เพราะเวลาและการอนุมัติยังอยู่; แก้จนโพสต์ไม่ครบ (เช่นเอาบัญชีออกหมด) บอกว่ากลับเป็นร่างและต้องส่งอนุมัติเอง; พิมพ์ข้อความเฉพาะแพลตฟอร์มหรือคอมเมนต์แรกอย่างเดียวก็บันทึกได้
- ล็อกอินที่แพลตฟอร์มเสร็จแล้ว บัญชีเข้า Workspace ที่เริ่มเชื่อมต่อเสมอ แม้ระหว่างนั้นจะเลือก Workspace อื่นไว้; ราคาโมเดล AI เกิน 100,000 และช่วงเซลล์ Google Sheets ที่ผิด บอกที่ช่องนั้น
- เปลี่ยนชนิดผู้ให้บริการ AI แล้วช่อง API key ว่าง เพื่อไม่ให้ key ของที่หนึ่งไปถึงอีกที่; ที่อยู่ Webhook ที่ไม่มีชื่อโฮสต์ บอกที่ช่องนั้น; บัญชีที่เชื่อมต่ออยู่แล้วไม่ให้เลือกแบรนด์อื่นตอนเชื่อมต่อใหม่ เพราะเซิร์ฟเวอร์ไม่ย้ายบัญชีข้ามแบรนด์
- ถามก่อนลบไฟล์สื่อ: โหลดรายชื่อโพสต์ที่ใช้ไฟล์ใหม่ทุกครั้ง ถ้าโหลดไม่ได้จะยังไม่ให้ลบ; เปลี่ยน Workspace หรือออกจากหน้าระหว่างเชื่อมต่อบัญชี ระบบไม่พากลับเอง; บัญชีที่อยู่กับแบรนด์ที่เราไม่มีสิทธิ์เห็น เลือกไม่ได้และบอกเหตุผล; เซิร์ฟเวอร์กำลังรีสตาร์ท ขึ้นข้อความเป็นภาษาของผู้ใช้แทน "HTTP 502"
- แก้แค่ชื่อโพสต์ที่ตั้งเวลาไว้: เวลาและการอนุมัติไม่หายอีก แม้คลังสื่อเพิ่งได้คำอธิบายรูปหลังอนุมัติ (เดิมเซิร์ฟเวอร์เติมคำอธิบายให้เองแล้วนับเป็นการแก้เนื้อหา)
- โหลดข้อมูลใหม่ไม่สำเร็จขณะเปิดหน้าต่างย่อย มีข้อความและปุ่มลองอีกครั้งในหน้าต่างนั้นด้วย; ถามก่อนลบไฟล์สื่อ บอกเมื่อรายการโพสต์ที่ใช้ไฟล์ยาวเกินกว่าจะแสดงครบ; บัญชีที่อยู่กับแบรนด์ที่เก็บถาวรเลือกไม่ได้ตอนเชื่อมต่อ และบอกเหตุผล
- เงื่อนไข "ตรงกับวัน" ในกฎอัตโนมัติ เลือกจากชื่อวันแทนการพิมพ์เลข 0–6
- กดเชื่อมต่อใหม่สองบัญชีติดกันไม่ทำให้การล็อกอินล้มเหลว; โหลดรายชื่อแคมเปญไม่สำเร็จมีปุ่มลองอีกครั้ง; รายการโพสต์ที่ใช้สื่อไม่รวมโพสต์ที่ลบไปแล้ว

### Fixed — ก่อน release (2026-12-23)
- Facebook และ Instagram: เพจที่อยู่ใน Meta Business ไม่ขึ้นให้เลือก เพราะไม่ได้ขอสิทธิ์ `business_management` **ต้องเพิ่มสิทธิ์นี้ในแอป Meta ก่อนเชื่อมต่อหรือเชื่อมต่อใหม่** บัญชีที่เชื่อมไว้แล้วใช้งานได้ตามเดิม
- ถ้าเชื่อมต่อแล้วไม่ได้บัญชี ระบบบอกสาเหตุจริง (ไม่มีเพจ ขาดสิทธิ์ใด ไม่มีสิทธิ์โพสต์ หรือไม่มี Instagram แบบธุรกิจ) แทน "ยังไม่ได้เลือกบัญชีปลายทาง"

### Added — ก่อน release (2026-12-23)
- ติดตั้งบนเซิร์ฟเวอร์จริงเครื่องแรก; สคริปต์ติดตั้งรองรับ Traefik ที่อ่าน label ของ container; `/metrics` และ `/readyz` ตอบ 404 จากภายนอกตามที่ตั้งใจ
- คู่มือตั้งสำเนาสำรองไป S3 ด้วยกุญแจที่เขียนได้อย่างเดียว
- คู่มือติดตั้งบนเซิร์ฟเวอร์ทีละขั้น `docs/INSTALL.md` และ `docs/INSTALL.th.md`
- ทดลองกับบัญชี Bluesky จริงครั้งแรก: ทุกโพสต์ขึ้นครั้งเดียว รวมกรณีคำตอบหายกลางทาง
- หน้าการแจ้งเตือน ตั้งค่าต่อคนว่าจะรับอะไรทางไหน และสรุปรายวันทางอีเมล (เปิดไว้ตั้งแต่แรก เวลา 08:00 เลิกรับได้ในคลิกเดียว)
- ตัวช่วยติดตั้งบนเซิร์ฟเวอร์ `scripts/ops/install.sh` มีโหมดตรวจอย่างเดียว
- ใส่รหัสแอปของแพลตฟอร์มในหน้าเว็บ ไม่ต้องแก้ `.env` หรือรีสตาร์ท (เข้ารหัส, แยกตาม Workspace หรือใช้ร่วมทั้งระบบ), เชื่อมหลายบัญชีต่อแพลตฟอร์ม และเลือกแบรนด์แยกให้แต่ละเพจ; ทดสอบกับของจำลองเท่านั้น
- ลบโพสต์ที่เผยแพร่แล้วจะลบคอมเมนต์แรกของเราด้วย
- ตารางเวลาโพสต์ ช่วงงดโพสต์ วันหยุด และกฎรายบัญชี ทั้ง API และหน้าเว็บ
- เทมเพลตและชุดแฮชแท็กต่อแบรนด์, ตรวจสุขภาพบัญชีทุกวัน, หน้าการใช้งานแพ็กเกจ และหน้าสถานะการตั้งค่าเซิร์ฟเวอร์สำหรับผู้ดูแล
- กฎอัตโนมัติแนบรูปของบทความเข้าร่างได้ (ปิดไว้จนกว่าจะเลือก เพราะรูปอาจเป็นของคนอื่น)
- เตือนหยุดฉุกเฉิน คิวถูกหยุดเกิน `QUEUE_PAUSE_ALERT_AFTER` งบ AI ถึง 80% · monitoring stack (เสริม) เตือนเมื่อดิสก์ใกล้เต็ม
- ตั้งเวลา/ยกเลิกทีละหลายโพสต์, ยกเลิกทุกโพสต์ของบทความ (REST และ MCP `cancel_article_posts`), เลือกวิธีจัดการโพสต์ค้างตอนเดินคิวต่อ, ลบโพสต์ที่เผยแพร่แล้วบนแพลตฟอร์มที่ API ทำได้ ทั้งบนหน้าเว็บ API และ MCP ตามแต่ละคำสั่ง
- โพสต์ซ้ำตามรอบ (ทุกวัน ทุกสัปดาห์ ทุกเดือน มีวันจบ) หรือตามวันที่เลือก แต่ละครั้งเป็นโพสต์ของตัวเองและขออนุมัติตามปกติ

### Changed
- โพสต์ที่สายเกิน 24 ชั่วโมงไม่ออกเอง รอคนตัดสิน
- กฎอัตโนมัติที่เริ่มตามเวลาทำงานใน worker ไม่ใช่ใน scheduler
- วิดีโอที่ลบข้อมูลส่วนบุคคลไม่ได้จะไม่ถูกเผยแพร่

### Fixed
- เดินคิวต่อหลังหยุดแล้วโพสต์ที่ถูกพักไว้ออกต่อได้ (เดิมค้าง) และโพสต์ที่มีปัญหาตัวเดียวไม่ทำให้ตัวอื่นค้าง
- ฐานข้อมูลหรือ Redis หายชั่วคราว และดิสก์เต็มระหว่างแปลงวิดีโอ ไม่ทำให้งานหายหรือเสียสิทธิ์ลองใหม่; คำตอบที่หายระหว่างส่งไม่ทำให้รายงานผิดว่าไม่ได้เผยแพร่
- ชุดโพสต์ซ้ำ: คนที่แก้หรือรับช่วงชุดเป็นผู้รับผิดชอบ, แจ้งเวลาที่ถูกข้าม, สำเนาที่รออยู่แล้วถูกลบนับว่ายกเลิก ไม่ใช่พลาดเวลา
- การเดินคิวต่อโดย API key หรือ AI client ไม่ถือเป็นการตัดสินใจเรื่องโพสต์ที่สายเกิน
- หน้าเว็บ: ชื่อของรายการที่ไม่มีหัวข้อในคิวและโพสต์ของบทความ, หัวข้อและกรอบโฟกัส, ปุ่มของโพสต์ที่สายไม่ซ้ำกัน

### Security
- ลบ EXIF, พิกัด GPS, XMP และข้อมูลส่วนบุคคลอื่นออกจากรูปทันทีที่อัปโหลด (ไฟล์เดิมถูกล้างตามหลัง) และพิกัดในวิดีโอ MP4/MOV รวมถึง track ข้อมูล

### Added — Phase 4–6 และหลายภาษา
- MCP server 45 tools สำหรับผู้ช่วย AI, เชื่อม Ghost/WordPress/RSS, AI ช่วยเขียนพร้อมตรวจข้อเท็จจริงและงบต่อแบรนด์, กฎอัตโนมัติ, สถิติพร้อม export (ทดสอบกับของจำลองเท่านั้น)
- ระบบ 14 ภาษา รองรับขวาไปซ้าย อังกฤษและไทยเป็นภาษาหลัก อีก 12 ภาษาแปลโดย AI และยังไม่มีเจ้าของภาษาตรวจ
- License PolyForm Shield 1.0.0 (ธุรกิจใช้เองได้ แต่ห้ามเปิดบริการแข่ง; แทน PolyForm Noncommercial 1.0.0 ที่ใช้ก่อนหน้า) และค่าเริ่มต้นที่ไม่ผูกกับแบรนด์ใด

### Security
- รหัสลับ webhook ไม่ถูกเก็บใน `idempotency_keys` อีก (migration 00017 ลบรายการเก่า)

### Added — Phase 3–4
- Adapter 12 แพลตฟอร์ม (Facebook, Instagram, Threads, X, TikTok, YouTube, LinkedIn, Pinterest, LINE OA, Google Business, Bluesky, Mastodon) ทดสอบกับ stub server เท่านั้น
- เชื่อมบัญชี LINE, Bluesky, Mastodon และเลือกบอร์ด Pinterest
- OAuth 2.1 server สำหรับ MCP client, หน้ายินยอม, หน้าดูและถอนสิทธิ์แอป; เปลี่ยนรหัสผ่าน ปิด 2FA หรือออกจาก Workspace จะถอนสิทธิ์อัตโนมัติ
- หน้าเว็บ Phase 2 ครบ พร้อม smoke test ที่ครอบคลุมการสร้าง อนุมัติ ตั้งเวลา และยกเลิกโพสต์

### Fixed — Publishing
- กฎการโพสต์และเขตเวลาที่ตั้งในแบรนด์มีผลจริง (เดิมแบรนด์ใหม่และการแก้ไขภายหลังใช้ค่าเริ่มต้นเสมอ)
- โพสต์ที่อาจขึ้นไปแล้วส่งซ้ำได้เมื่อคนที่เข้าสู่ระบบสั่งเท่านั้น
- งานใน scheduler ไม่แย่ง database connection กันจนค้าง
- ไม่ส่งซ้ำทันทีเมื่อไม่พบโพสต์ในรายการล่าสุด แต่ตรวจซ้ำจนครบ 15 นาที
- worker ที่เสีย attempt ไปแล้วหยุดก่อนส่ง และ 5xx จากคำสั่งเผยแพร่ถือว่าไม่รู้ผล

### Added — Phase 2 (Core Publishing)
- Schema `00003`/`00004`: social accounts + encrypted credentials + account leases, media, campaigns, templates, posts, immutable versions (trigger), targets, posting rules/slots, schedules, queue pauses, publishing jobs/attempts/logs, approvals, notifications
- Publishing engine: job lease + fencing token ต่อบัญชี, retry exponential + full jitter (base 30s, cap 1h), dead letter, UNKNOWN → reconcile (ไม่ retry แบบสุ่ม), partial success, manual retry เฉพาะ target ที่ล้ม, ตรวจแบรนด์ซ้ำก่อนส่งทุกครั้ง, guard `ALLOW_REAL_PUBLISHING` + `publish_mode=live`
- Scheduling engine: กฎ 120 นาที/บัญชี, Reels 45 นาที, daily limit ตามวันท้องถิ่น, blackout ข้ามเที่ยงคืน, holiday, duplicate, content expiry, next available slot (DST-safe), pause/emergency stop
- Content API: posts/preview/UTM/overrides, approval (multi-level, `require_different_approver`, AI ห้ามอนุมัติ), media library (presigned upload, magic-byte, dedupe, thumbnail + variants), social accounts (mock, OAuth skeleton), notifications, link preview ผ่าน SSRF-safe client
- Mock provider 🧪 สำหรับ dev/test (ถูกปฏิเสธใน production)
- Ops: backup/restore/restore-drill scripts, Prometheus alert rules, Grafana dashboard
- Schema `00005` (integrations, articles, webhooks, AI, automation, TCAS) และ `00007` (analytics)

### Added — Phase 0 (เอกสาร)
- Requirement ต้นฉบับ `docs/requirements/MASTER_PROMPT.md` และผลตรวจ Official API ใน `docs/research/` (Meta, X/TikTok/YouTube/LinkedIn/Pinterest, LINE/GBP/Bluesky/Mastodon, MCP) ณ 2026-12-21
- `SOCIAL_API_MATRIX.md` (13 แพลตฟอร์ม × 18 ความสามารถ + YAML สำหรับ UI), `COST_ESTIMATION.md`
- `PROJECT_OVERVIEW`, `PRD`, `BUSINESS_REQUIREMENTS`, `FUNCTIONAL_REQUIREMENTS`, `NON_FUNCTIONAL_REQUIREMENTS`, `requirements/USER_FLOWS`
- `ARCHITECTURE` (Mermaid + ADR), `DATABASE_SCHEMA` (ER), `API_SPECIFICATION` + `api/openapi.yaml` (OpenAPI 3.1), `MCP_SPECIFICATION` (44 tools), `SECURITY`, `TEST_PLAN`, `DEPLOYMENT`, `ROADMAP`, `TASKS`, `PROGRESS`

### Added — Phase 1 (Foundation)
- Go modular monolith: `cmd/api` (serve/migrate/bootstrap/healthcheck), `cmd/worker`, `cmd/scheduler`, `cmd/mcp-server` (stub)
- PostgreSQL 18 schema (UUIDv7) ผ่าน Goose + sqlc: users, sessions, workspaces, members, brands, websites, roles/permissions, invitations, api_keys, audit_logs, idempotency_keys, outbox_events, system_settings
- Auth: password (argon2id), session cookie + HMAC CSRF + Origin check, TOTP 2FA + recovery codes, password reset, Google OIDC, device/session management, rate limiting, security notification e-mails (ไทย/อังกฤษ)
- RBAC: 30 permissions, 9 system roles, custom roles, brand-scoped members, anti-escalation, last-owner guard
- API keys (scope ∩ สิทธิ์ผู้สร้าง, จำกัดแบรนด์, AI agent ห้าม approve/publish)
- Idempotency-Key, transactional outbox → Asynq, advisory-lock scheduler, retention cleanup, Prometheus metrics, health/readiness, slog redaction
- AES-256-GCM keyring with rotation for secrets at rest
- `internal/social` capability matrix loader (validated)
- Next.js 16 dashboard: login/MFA/reset/invite/register, 20 เมนู, Dashboard, Brands, Team (members/invitations/roles), API & MCP, Activity, Settings (profile/security/workspace), Light/Dark, Thai-first i18n
- Docker (distroless), docker-compose (postgres, redis, migrate, api, worker, scheduler, web, caddy), Caddyfile, GitHub Actions CI, Dependabot
- Smoke scripts: `scripts/smoke/recovery.sh`, `scripts/smoke/web-e2e.js`
- `make seed-test-users` (`scripts/dev/seed-test-users.mjs`): ผู้ใช้ทดสอบ 10 คนครบทุกบทบาท + brand-scoped + 2FA + ต่าง Workspace + AI-agent API key ผ่าน flow เชิญจริง

### Fixed (ระหว่างการทดสอบ)
- Outbox ใช้นาฬิกาของ DB สำหรับ event ทันที (แก้ clock skew)
- Timestamp ใน API เป็น UTC เสมอ
- Idempotency store ไม่เก็บ response ที่มี secret (API key token, TOTP secret, recovery codes)
- ตัวอักษรย่อ avatar ของชื่อภาษาไทยข้ามสระนำ (เ แ โ ใ ไ)
- กู้คืน `docs/ARCHITECTURE.md` (1,093 บรรทัด), `docs/TEST_PLAN.md` (513) และ `docs/FUNCTIONAL_REQUIREMENTS.md` (4,685; FR 442 ข้อครบ) ที่ถูกตัดท้ายใน commit แรก — สาเหตุ: การแก้ไขแบบอ่านทั้งไฟล์แล้วเขียนทับ โดยการอ่านถูกจำกัดจำนวนบรรทัด; ตรวจซ้ำด้วย mermaid parser (52 แผนภาพผ่าน) และตรวจลิงก์ภายในทั้งหมด
- `.env.example`: ใส่เครื่องหมายคำพูดให้ค่าที่มีช่องว่าง (`MAIL_FROM`, `BOOTSTRAP_WORKSPACE`) — เดิม `make run-api` ที่ `source .env` จะ error (พบจากการ run จริง)

### Security
- ไม่มี production credential ใน repo/test; integration test ยอมเฉพาะ DB บน loopback
