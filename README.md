# Dream Social

แพลตฟอร์มจัดการ Social Media แบบ Self-hosted สำหรับ SunnyBooks, Green4Living และแบรนด์ในอนาคต — วางแผน ตั้งเวลา อนุมัติ และเผยแพร่โพสต์หลายแพลตฟอร์มจาก Dashboard และจาก ChatGPT/Claude ผ่าน MCP

- Domain: `social.sunnybooks.com`
- สถานะ: **Phase 1 — Foundation** (ดู [PROGRESS.md](PROGRESS.md))
- Requirement ต้นฉบับ: [docs/requirements/MASTER_PROMPT.md](docs/requirements/MASTER_PROMPT.md)

## สิ่งที่ใช้งานได้แล้ว (Phase 1)

- เข้าสู่ระบบด้วย Email/Password, Google OAuth (ต้องตั้งค่า Client ID), 2FA (TOTP + Recovery codes), รีเซ็ตรหัสผ่าน, จัดการ Session/อุปกรณ์
- Workspace หลายแห่ง, แบรนด์ไม่จำกัด (เพิ่มจาก Dashboard ได้โดยไม่แก้โค้ด), เว็บไซต์ของแบรนด์, การตั้งค่า AI/กฎการโพสต์/นโยบายอนุมัติรายแบรนด์
- ทีม: เชิญสมาชิกทางอีเมล, 9 System roles + Custom roles, จำกัดสมาชิกเฉพาะแบรนด์, ป้องกันการยกระดับสิทธิ์
- API Key สำหรับ Integration/AI Agent (scope จำกัด, จำกัดแบรนด์, AI Agent อนุมัติ/เผยแพร่ไม่ได้)
- Activity Log, Idempotency-Key, Rate limit, Transactional Outbox + Worker + Scheduler ที่กู้คืนได้เมื่อ Redis/Worker restart
- Dashboard Next.js (ภาษาไทยเป็นหลัก, Light/Dark mode) — ดู `apps/web`

ฟีเจอร์โพสต์/ปฏิทิน/คิว/สื่อ/อนุมัติ/Analytics/AI/MCP อยู่ใน Phase 2-6 ตาม [docs/ROADMAP.md](docs/ROADMAP.md)

## เริ่มต้นใช้งาน (Development)

ต้องมี Go 1.27+, Node.js 22.12+ (แนะนำ 24), Docker

```bash
cp .env.example .env                       # แล้วใส่ ENCRYPTION_KEYS=v1:$(openssl rand -base64 32)
make dev-up                                # PostgreSQL 18, Redis 8, Mailpit (http://localhost:8025)
make migrate-up
BOOTSTRAP_EMAIL=you@example.com BOOTSTRAP_PASSWORD='a long passphrase' make bootstrap
make run-api        # :8080   (terminal 1)
make run-worker     #         (terminal 2)
make run-scheduler  #         (terminal 3)
cd apps/web && npm install && npm run dev  # http://localhost:3000
```

`bootstrap` สร้างเจ้าของระบบ, Workspace แรก และแบรนด์ `SunnyBooks`, `Green4Living` (ปรับได้ด้วย `BOOTSTRAP_BRANDS`) และจะไม่ทำงานถ้ามีผู้ใช้อยู่แล้ว

## ทดสอบ

```bash
make test        # Go unit + integration (PostgreSQL ชั่วคราวผ่าน Docker) พร้อม -race
make lint        # go vet + golangci-lint
make web-check   # ESLint + tsc + Vitest + next build
```

## เอกสาร

| เอกสาร | เนื้อหา |
|---|---|
| [PROJECT_OVERVIEW](docs/PROJECT_OVERVIEW.md) | ภาพรวม, Persona, Glossary, แผนที่เอกสาร |
| [PRD](docs/PRD.md) / [BUSINESS_REQUIREMENTS](docs/BUSINESS_REQUIREMENTS.md) | ความต้องการผลิตภัณฑ์และธุรกิจ, MVP |
| [FUNCTIONAL_REQUIREMENTS](docs/FUNCTIONAL_REQUIREMENTS.md) / [NON_FUNCTIONAL_REQUIREMENTS](docs/NON_FUNCTIONAL_REQUIREMENTS.md) | Requirement พร้อม Acceptance Criteria |
| [ARCHITECTURE](docs/ARCHITECTURE.md) | สถาปัตยกรรม, Mermaid diagrams, ADR |
| [DATABASE_SCHEMA](docs/DATABASE_SCHEMA.md) | Schema, ER Diagram, Retention |
| [API_SPECIFICATION](docs/API_SPECIFICATION.md) + [`api/openapi.yaml`](api/openapi.yaml) | REST API contract |
| [SOCIAL_API_MATRIX](docs/SOCIAL_API_MATRIX.md) | ความสามารถจริงของแต่ละแพลตฟอร์ม (ตรวจจาก Official docs) |
| [MCP_SPECIFICATION](docs/MCP_SPECIFICATION.md) | MCP Server สำหรับ ChatGPT/Claude |
| [SECURITY](docs/SECURITY.md) / [TEST_PLAN](docs/TEST_PLAN.md) | ความปลอดภัย, แผนทดสอบ |
| [DEPLOYMENT](docs/DEPLOYMENT.md) / [COST_ESTIMATION](docs/COST_ESTIMATION.md) | การติดตั้งบน VPS, ต้นทุน |
| [ROADMAP](docs/ROADMAP.md) / [TASKS](TASKS.md) / [PROGRESS](PROGRESS.md) / [CHANGELOG](CHANGELOG.md) | แผนงานและความคืบหน้า |

## Tech stack

Go 1.27 · chi v5 · pgx v5 · sqlc · Goose · PostgreSQL 18 · Redis 8 · Asynq · slog · Prometheus — Next.js 16 (App Router) · React 19 · TypeScript strict · Tailwind CSS 4 · shadcn/ui · TanStack Query · React Hook Form · Zod · Zustand — Docker Compose · Caddy · Cloudflare · GitHub Actions
