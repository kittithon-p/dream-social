# internal/ai — ผู้ให้บริการโมเดลภาษา งบ AI ต่อแบรนด์ และการตรวจข้อเท็จจริง

## Provider

| `provider` | endpoint | header ของ key | เอกสาร/ซอร์สทางการที่ใช้ยืนยันชื่อฟิลด์ |
|---|---|---|---|
| `openai` | `POST /v1/responses` | `Authorization: Bearer` | <https://developers.openai.com/api/docs/guides/migrate-to-responses>, <https://github.com/openai/openai-python/tree/main/src/openai/types/responses> |
| `anthropic` | `POST /v1/messages` | `x-api-key` + `anthropic-version: 2023-06-01` | <https://platform.claude.com/docs/en/api/messages>, <https://github.com/anthropics/anthropic-sdk-python/tree/main/src/anthropic> |
| `gemini` | `POST /v1beta/models/{model}:generateContent` | `x-goog-api-key` | <https://github.com/googleapis/googleapis/blob/master/google/ai/generativelanguage/v1beta/generative_service.proto>, <https://github.com/googleapis/python-genai> |
| `openai_compatible`, `local` | `POST {base_url}/chat/completions` | `Authorization: Bearer` (ถ้ามี key) | <https://github.com/openai/openai-python/blob/main/src/openai/types/chat/completion_create_params.py> |

ยืนยันจากเอกสาร/SDK ทางการเมื่อ 2026-12-22; **ยังไม่เคยเรียก API จริง** (ไม่มี key และห้ามเรียกบริการเสียเงิน) ทดสอบกับ stub เท่านั้น

ยืนยันไม่ได้หรือต้องระวัง:

- หน้าเอกสาร Gemini ที่ ai.google.dev เปิดอ่านไม่ได้ จึงยืนยันจาก proto และ SDK ของ Google
- เซิร์ฟเวอร์ OpenAI-compatible แต่ละตัวรองรับไม่เท่ากัน ใช้ `max_tokens` (OpenAI เลิกแนะนำแล้วแต่เซิร์ฟเวอร์ local ส่วนใหญ่ยังใช้) · ถ้าไม่รายงาน `usage` ต้นทุน USD จะเป็น N/A และยอดที่จองไว้ยังนับในงบ
- โมเดลแบบ reasoning ของบางผู้ให้บริการนับ token คิดรวมใน output (Gemini `thoughtsTokenCount` ถูกบวกให้แล้ว)

## งบและราคา

- ราคาต่อโมเดลเจ้าของกรอกเอง: `input_usd_per_mtok`, `output_usd_per_mtok`, `usd_thb` (ใส่ 0 ได้สำหรับเครื่องตัวเอง)
- โมเดลที่ไม่รู้ราคาถูกปฏิเสธ `ai_price_unknown` (ไม่ถือว่าฟรี) · งบ 0 = ไม่อนุญาตให้มีค่าใช้จ่าย
- ก่อนเรียก ระบบล็อกแถวแบรนด์แล้วจองต้นทุนสูงสุด (1 byte = 1 token ของ input + `max output`) จึงยิงพร้อมกันเกินงบไม่ได้ แล้วปรับเป็นยอดจริงหลังตอบ · แจ้งเตือนครั้งเดียวต่อเดือน
- คำขอที่ล้มเหลวแต่อาจถูกคิดเงินแล้ว (timeout, คำตอบอ่านไม่ได้/ว่าง) ยังนับในงบ; ปลดเฉพาะกรณีเชื่อมต่อไม่ได้หรือผู้ให้บริการตอบ error
- timeout ของการเรียก 50 วินาที (ต่ำกว่า write timeout ของ API) · ส่ง API key ผ่าน http ได้เฉพาะ localhost/เครือข่ายภายใน
- สกุลเงินของงบเป็น THB ตามฟิลด์ `monthly_budget_thb` ของแบรนด์ (ผู้ใช้สกุลอื่นต้องแปลงเอง) — ยังไม่รองรับหลายสกุล
- เดือนของงบใช้ timezone ของแบรนด์

## ตรวจข้อเท็จจริง (`CheckFacts`)

ข้อความ/คำสั่งที่ผู้เรียกส่งมานับเป็นแหล่งข้อมูลเฉพาะเมื่อเป็นคนที่ลงชื่อเข้าใช้ (API key/MCP/automation ไม่นับ) · แจ้งวันที่ (ค.ศ./พ.ศ. เดือนไทยและอังกฤษ เลขไทย) เวลา ตัวเลข/ราคา และ URL ที่ไม่อยู่ในแหล่งข้อมูล · ไม่จับจำนวนที่เขียนเป็นคำ (เช่น "สามร้อย") และไม่ตรวจชื่อคน/สถาบัน จึงไม่แทนการตรวจโดยคน
ผลลัพธ์เป็นข้อเสนอเสมอ (`ai_generated`, `needs_review`, `issues`); ผู้ที่สร้างโพสต์จากข้อความ AI ต้องใช้ `posts.AuthorAutomation` หรือผู้กระทำที่เป็น AI เพื่อให้กติกาอนุมัติมองเป็นงาน AI

## ยังไม่ทำ

- สร้างรูป/โปสเตอร์ (FR-AI-010), streaming, structured output, เลือกโมเดลต่องาน
- การส่งอนุมัติจากหน้าจอปกติยังไม่บล็อกโพสต์ที่มี `issues` (ปัจจุบันเป็นคำเตือนใน `/ai/generate`; automation จะส่งตรวจ)
- "วิเคราะห์ผลงาน/แนะนำเวลาโพสต์/ตรวจซ้ำ/หมดอายุ" ใช้ข้อมูลจริงจาก analytics และ scheduling ไม่ใช้โมเดล
