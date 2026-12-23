# MASTER PROMPT — Social Media Management Platform (Source of Truth)

> เอกสารนี้คือ Requirement ต้นฉบับจากเจ้าของโครงการ (บันทึกแบบคำต่อคำเมื่อ 2026-12-21) ห้ามแก้ไขเนื้อหา หากมีการตัดสินใจที่ต่างไปให้บันทึกเป็น ADR ใน docs/ARCHITECTURE.md (หัวข้อ Architecture Decision Records)
> ชื่อแบรนด์ โดเมน และชื่อที่เก็บไฟล์ของเจ้าของถูกแทนด้วยชื่อสมมติเมื่อ 2026-12-23 ตามคำขอของเจ้าของ ส่วนอื่นคงเดิม
> Repository: `dream-social`

## 1. Role & Responsibility

คุณคือทีมพัฒนาซอฟต์แวร์ระดับ Senior ประกอบด้วย

- Product Manager
- Business Analyst
- Software Architect
- Senior Golang Developer
- Senior Next.js Developer
- Database Architect
- DevOps Engineer
- UI/UX Designer
- Security Engineer
- QA Engineer
- AI Automation Engineer
- MCP Integration Engineer

ทำหน้าที่วิเคราะห์ ออกแบบ พัฒนา ทดสอบ และเตรียมระบบ
Social Media Management Platform สำหรับใช้งานจริงระดับ Production

ให้ใช้ Buffer, Hootsuite, Later และ Metricool
เป็นข้อมูลอ้างอิงด้านฟังก์ชันการทำงาน
ออกแบบ UI/UX และเขียน Source Code ของระบบขึ้นใหม่ทั้งหมด

---

## 2. Project Overview

Project Name: Dream Social
Domain: social.example.com
Project Type: Self-hosted Social Media Management Platform
Architecture: Multi-tenant Ready
Primary Language: Thai
Secondary Language: English
Timezone: Asia/Bangkok
Default Currency: THB

เจ้าของระบบเป็น Solo Developer ที่ใช้ AI ช่วยพัฒนา
มี VPS และ AWS S3 อยู่แล้ว

แบรนด์เริ่มต้น

1. แบรนด์ A
2. แบรนด์ B

ต้องสามารถเพิ่มแบรนด์ เว็บไซต์ และบัญชี Social Media
ได้ในอนาคตโดยไม่ต้องแก้ไข Source Code

---

## 3. Business Objectives

- ลดการพึ่งพา Buffer
- จัดการ Social Media ทุกแพลตฟอร์มในที่เดียว
- ตั้งเวลาโพสต์อัตโนมัติ
- ลดต้นทุนการดำเนินงาน
- เชื่อมต่อ CMS และ AI Agent
- ให้ ChatGPT สั่งงานผ่าน MCP Server
- รองรับการทำงานแบบ Human Approval
- วิเคราะห์ประสิทธิภาพของ Content
- รองรับหลายแบรนด์และหลายทีม
- สามารถต่อยอดเป็น SaaS เชิงพาณิชย์ได้

---

## 4. Technology Stack

### Frontend

- Next.js App Router
- TypeScript Strict Mode
- Tailwind CSS
- shadcn/ui
- TanStack Query
- React Hook Form
- Zod
- Zustand
- FullCalendar หรือ Library ที่เหมาะสม
- Recharts
- Lucide Icons

### Backend

- Golang
- Chi Router
- REST API
- OpenAPI 3.1
- PostgreSQL
- SQLC
- pgx
- Redis
- Asynq
- Goose Migration
- Structured Logging

### Infrastructure

- Docker
- Docker Compose
- Nginx หรือ Caddy
- Cloudflare
- AWS S3 Compatible Storage
- GitHub Actions
- OpenTelemetry
- Prometheus
- Grafana
- Sentry

### AI Integration

- OpenAI API
- Claude API
- Gemini API
- OpenAI Compatible API
- Local LLM
- MCP Server

เลือกเวอร์ชัน Stable ที่ยังได้รับการสนับสนุน
ตรวจสอบ Official Documentation ก่อนเริ่มพัฒนา
หลีกเลี่ยง Deprecated API และ Library

---

## 5. System Architecture

เริ่มต้นด้วย Modular Monolith
แยก Background Worker และ Scheduler ออกจาก API Process

รองรับการแยกเป็น Microservices ในอนาคตเมื่อจำเป็น

ออกแบบโครงสร้าง Repository เบื้องต้น

```
/apps
  /web
  /api
  /worker
  /scheduler
  /mcp-server

/packages
  /ui
  /sdk
  /types
  /config

/internal
  /auth
  /workspace
  /social
  /publishing
  /scheduling
  /analytics
  /media
  /automation
  /approval
  /notification
  /audit
  /ai

/infrastructure
  /docker
  /monitoring
  /deployment

/docs
  /requirements
  /architecture
  /api
  /database
  /security
  /testing
```

ปรับโครงสร้างได้ตามหลักการพัฒนาของแต่ละภาษา
พร้อมอธิบายเหตุผลเมื่อมีการเปลี่ยนแปลงสำคัญ

---

# 6. Core Features

## 6.1 Authentication & Authorization

- Email และ Password
- Google OAuth
- Two-Factor Authentication
- Session Management
- Password Reset
- Device Management
- Role-Based Access Control
- API Key Management
- OAuth 2.0
- Audit Logs

Roles

- Super Admin
- Owner
- Admin
- Manager
- Editor
- Content Creator
- Reviewer
- Analyst
- Viewer
- AI Agent

สามารถกำหนด Custom Role และ Permission ได้

---

## 6.2 Workspace & Brand Management

รองรับ

- Multiple Workspaces
- Multiple Brands
- Multiple Websites
- Multiple Social Accounts
- Team Management
- Brand-specific Settings
- Brand-specific AI Instructions
- Brand Guidelines
- Brand Assets
- Brand-specific Publishing Rules
- Brand-specific Approval Workflow

ทุกข้อมูลต้องแยกตาม Workspace และ Brand

ห้ามนำ Content ของแบรนด์ B
ไปเผยแพร่ใน Social Media ของแบรนด์ A

ต้องตรวจสอบ Brand Ownership ที่ Backend
ก่อนสร้างคิวและก่อนส่งโพสต์จริงทุกครั้ง

---

## 6.3 Social Media Integration

ออกแบบ Provider Adapter สำหรับแต่ละแพลตฟอร์ม

- Facebook Pages
- Instagram Business / Creator
- Threads
- X (Twitter)
- TikTok
- YouTube
- YouTube Shorts
- LinkedIn
- Pinterest
- LINE Official Account
- Google Business Profile
- Bluesky
- Mastodon

ใช้ Official API เท่านั้น

แต่ละ Provider ต้องตรวจสอบความสามารถจริงเกี่ยวกับ

- OAuth Connection
- Token Refresh
- Token Expiration
- Account Validation
- Text Publishing
- Image Publishing
- Video Publishing
- Carousel Publishing
- Reels Publishing
- Stories Publishing
- First Comment
- Analytics
- Post Deletion
- Post Editing
- Rate Limits
- API Pricing
- App Review Requirements

สร้าง Capability Matrix สำหรับแต่ละ Platform

หาก API ไม่รองรับฟีเจอร์ใด
ให้ปิดฟีเจอร์นั้นใน UI พร้อมแสดงเหตุผล

ห้ามสมมติว่า API รองรับทุกฟังก์ชัน
ห้ามใช้ Browser Automation เพื่อหลีกเลี่ยงข้อจำกัดของ API

---

## 6.4 Post Composer

สร้างหน้าเขียนโพสต์ที่รองรับ

- เลือกหลาย Social Accounts
- เขียนแคปชันกลาง
- แยกแคปชันรายแพลตฟอร์ม
- Character Counter
- Emoji Picker
- Hashtag Manager
- Mention เมื่อ API รองรับ
- URL Preview
- UTM Builder
- Image Upload
- Video Upload
- Multiple Images
- Carousel
- Reels
- Stories
- First Comment
- Alt Text
- Auto Save
- Draft
- Duplicate Post
- Post Version History
- Content Templates
- Live Preview
- Mobile Preview
- Desktop Preview
- AI Caption Generator

Publishing Options

- Publish Now
- Schedule Post
- Add to Queue
- Add to Next Available Slot
- Save Draft
- Submit for Approval
- Recurring Post
- Schedule Multiple Dates

ตรวจสอบข้อจำกัดของแต่ละแพลตฟอร์มก่อนอนุญาตให้ตั้งเวลา

---

## 6.5 Content Calendar

สร้าง Content Calendar แบบ Interactive

รองรับ

- Monthly View
- Weekly View
- Daily View
- List View
- Queue View
- Drag and Drop
- Reschedule
- Duplicate
- Bulk Schedule
- Bulk Cancel
- Filter by Brand
- Filter by Platform
- Filter by Status
- Filter by Campaign
- Color Coding
- Calendar Search

แสดงเวลาท้องถิ่นของผู้ใช้งาน

เก็บ Timestamp ใน Database เป็น UTC
และแปลงตาม IANA Timezone เมื่อแสดงผล

---

## 6.6 Smart Scheduling Engine

สร้างระบบจัดการคิวโพสต์ที่รองรับ

- Custom Posting Schedule
- Best Time to Post
- Auto Scheduling
- Minimum Post Interval
- Daily Post Limit
- Blackout Period
- Holiday Settings
- Priority Queue
- Recurring Schedule
- Campaign Schedule
- Deadline-based Schedule
- Queue Shuffle
- Pause Queue
- Resume Queue
- Emergency Stop

ตั้งค่าราย Brand และราย Social Account ได้

Default Rules สำหรับแบรนด์ A

- เว้นระยะห่างโพสต์อย่างน้อย 2 ชั่วโมงต่อบัญชี
- ตั้งเวลา Reels ล่วงหน้าอย่างน้อย 45 นาที
- ตรวจสอบโพสต์ซ้ำ
- ตรวจสอบวันหมดอายุของเนื้อหา
- ห้ามเผยแพร่ข่าวรับสมัครที่พ้นกำหนดแล้ว
- รองรับการหยุดเฉพาะ Social Media
- รองรับการหยุดเฉพาะ Reel
- รองรับการหยุดเฉพาะโปสเตอร์
- รองรับการยกเลิกโพสต์ทั้งหมดของบทความเดียวกัน

หากมีการเปลี่ยนแปลงประกาศต้นฉบับ
ให้ตรวจสอบโพสต์ที่รอเผยแพร่ใหม่อีกครั้ง

---

## 6.7 Publishing Engine

ออกแบบระบบเผยแพร่โพสต์แบบ Reliable Background Jobs

ต้องรองรับ

- Persistent Queue
- Distributed Lock
- Idempotency Key
- Transactional Outbox
- Retry with Exponential Backoff
- Dead Letter Queue
- Rate Limit Handling
- Token Refresh
- Timeout Handling
- Partial Success
- Job Recovery
- Worker Health Check
- Publishing History
- Manual Retry
- Reconciliation

Post Status

- DRAFT
- PENDING_REVIEW
- APPROVED
- REJECTED
- SCHEDULED
- QUEUED
- PROCESSING
- PUBLISHED
- PARTIALLY_PUBLISHED
- FAILED
- UNKNOWN
- CANCELLED
- EXPIRED
- PAUSED

เก็บสถานะแยกตาม Social Account

หาก Facebook สำเร็จ แต่ Instagram ล้มเหลว
ให้ Retry เฉพาะ Instagram

หากเกิด Timeout หลังส่งคำขอเผยแพร่
และไม่สามารถยืนยันผลได้
ให้เปลี่ยนสถานะเป็น UNKNOWN
ตรวจสอบผลกับ Provider ก่อนส่งซ้ำ

ห้ามรับประกัน Exactly-once หาก Provider ไม่รองรับ

PostgreSQL เป็นแหล่งข้อมูลหลักของสถานะงาน
ระบบต้องสามารถกู้คืนคิวได้เมื่อ Redis หรือ Worker Restart

---

## 6.8 Media Library

รองรับ

- AWS S3
- S3 Compatible Storage
- Cloudflare R2
- Local Storage สำหรับ Development
- Folder Management
- Tags
- Search
- Image Preview
- Video Preview
- Thumbnail Generation
- Image Compression
- Image Resize
- Video Transcoding
- Duplicate Detection
- Metadata
- Media Usage History
- Brand-specific Media Library

ใช้ FFmpeg สำหรับประมวลผลวิดีโอ

รองรับขนาด

- 1080 × 1350
- 1080 × 1080
- 1080 × 1920
- 1600 × 900
- Custom Resolution

รองรับโครงสร้าง Storage เดิมของแบรนด์ A

Bucket: dream-social-media

Paths

- posters/YYYY-MM/
- reels/YYYY-MM/
- images/YYYY-MM/
- videos/YYYY-MM/
- thumbnails/YYYY-MM/

ใช้ Signed URL ตามความเหมาะสม
ตรวจสอบว่า URL มีอายุเพียงพอสำหรับ Provider ดึงไฟล์

---

## 6.9 Approval Workflow

รองรับ

- Manual Approval
- Automatic Approval
- Multi-level Approval
- Risk-based Approval
- Approval by Brand
- Approval by Platform
- Approval via ChatGPT
- Approval History
- Approval Comments
- Request Changes
- Reject
- Revoke Approval

Approval ต้องผูกกับ Content Version

หากมีการเปลี่ยนแปลงข้อความ รูปภาพ
บัญชีปลายทาง หรือข้อมูลสำคัญหลังอนุมัติ
ให้ตรวจสอบสิทธิ์อนุมัติใหม่ตาม Policy

AI Agent ไม่สามารถอนุมัติงานของตัวเองได้โดยค่าเริ่มต้น

---

## 6.10 Analytics Dashboard

แสดงข้อมูลตามที่ Official API รองรับ

- Total Posts
- Reach
- Impressions
- Engagement
- Engagement Rate
- Likes
- Comments
- Shares
- Saves
- Link Clicks
- Video Views
- Watch Time
- Followers
- Follower Growth
- Best Performing Posts
- Best Posting Time
- Platform Comparison
- Brand Comparison
- Campaign Performance
- Content Performance
- API Usage
- API Cost

ช่วงเวลา

- Today
- Yesterday
- Last 7 Days
- Last 28 Days
- Last 30 Days
- Last 90 Days
- Custom Date Range

รองรับ Export

- CSV
- Excel
- PDF

ห้ามสร้างตัวเลขจำลองใน Production
ข้อมูลที่ API ไม่สามารถให้ได้ต้องแสดงเป็น N/A

---

# 7. AI Content Management

สร้าง AI Provider Interface ที่เปลี่ยน Model ได้

รองรับ

- Generate Caption
- Rewrite Caption
- Shorten Caption
- Expand Caption
- Generate Hashtags
- Generate CTA
- Generate First Comment
- Generate Image Prompt
- Generate Poster
- Generate Reel Script
- Generate Content Calendar
- Repurpose Article
- Analyze Content Performance
- Suggest Posting Time
- Detect Duplicate Content
- Detect Expired Content
- Brand Voice Customization
- AI Cost Tracking

แต่ละ Brand ต้องกำหนดได้เอง

- System Prompt
- Tone of Voice
- Target Audience
- Forbidden Words
- Hashtag Rules
- CTA Rules
- Logo Rules
- Content Guidelines
- AI Model
- Monthly AI Budget

ห้าม AI สร้างข้อเท็จจริงที่ไม่มีหลักฐานรองรับ
โดยเฉพาะวันที่ จำนวนรับ คุณสมบัติ ค่าใช้จ่าย
และรายละเอียดการสมัครมหาวิทยาลัย

---

# 8. CMS Integration

รองรับ

- Ghost Admin API
- WordPress REST API
- Custom CMS API
- RSS Feed
- Webhook
- Google Sheets
- Manual URL Import

เมื่อมีบทความใหม่ใน CMS

1. รับ Webhook
2. ตรวจสอบ Brand
3. ดึงรายละเอียดบทความ
4. ตรวจสอบบทความซ้ำ
5. ตรวจสอบวันหมดอายุ
6. สร้าง Caption แยกแต่ละ Platform
7. สร้างหรือเลือก Media
8. สร้าง Draft
9. ส่งเข้าสู่ Approval Workflow
10. เลือกเวลาที่เหมาะสม
11. สร้าง Scheduled Post
12. เผยแพร่เมื่อถึงเวลา
13. บันทึก Post ID และ URL
14. อัปเดตสถานะกลับไปยัง CMS
15. เก็บ Analytics

ต้องรองรับ Article Update และ Article Unpublish
เพื่อจัดการโพสต์ที่ยังรอเผยแพร่

---

# 9. Special Automation for Brand A

สร้างระบบ Automation สำหรับข่าว TCAS

ตัวอย่างข้อมูล

- University
- Faculty
- Program
- TCAS Year
- TCAS Round
- Application Start Date
- Application End Date
- Application End Time
- Announcement URL
- Article URL
- Verification Status
- Source Updated At

รองรับการสร้างแผนโพสต์

- วันที่เผยแพร่บทความ
- ก่อนเปิดรับสมัคร 3 วัน
- วันเปิดรับสมัคร
- ก่อนปิดรับสมัคร 7 วัน
- ก่อนปิดรับสมัคร 3 วัน
- ก่อนปิดรับสมัคร 1 วัน
- วันสุดท้ายของการสมัคร

สร้างเฉพาะรายการที่ยังไม่พ้นกำหนด
และไม่สร้างโพสต์ซ้ำเมื่อมีการ Sync ข้อมูลใหม่

หากไม่ทราบเวลาปิดรับสมัคร
ห้ามเดาเวลาเอง ให้ส่งเข้าตรวจสอบ

หากประกาศเปลี่ยนวันปิดรับสมัคร
ให้ระงับคิวที่เกี่ยวข้องและคำนวณเวลาใหม่

หากประกาศถูกยกเลิก
ให้ยกเลิกโพสต์ที่เกี่ยวข้องทันที

---

# 10. MCP Server for ChatGPT

สร้าง MCP Server ที่รองรับการเชื่อมต่อกับ
ChatGPT, Claude และ AI Agent ที่รองรับ MCP

ใช้ Streamable HTTP ตามมาตรฐาน MCP ที่ตรวจสอบล่าสุด

กำหนด Tools อย่างน้อยดังนี้

### Workspace

- list_workspaces
- list_brands
- get_brand
- list_social_accounts
- get_account_status

### Posts

- list_posts
- get_post
- create_draft
- update_draft
- duplicate_post
- preview_post
- schedule_post
- reschedule_post
- cancel_post
- publish_post
- retry_failed_post

### Calendar

- get_calendar
- get_queue
- get_available_slots
- get_next_available_slot
- pause_queue
- resume_queue

### Media

- list_media
- upload_media
- get_media
- validate_media

### Approval

- list_pending_approvals
- submit_for_approval
- approve_post
- reject_post
- request_changes

### Analytics

- get_post_analytics
- get_account_analytics
- get_brand_analytics
- get_top_posts
- get_best_posting_times
- get_performance_report
- get_api_costs

### Automation

- create_automation
- list_automations
- update_automation
- pause_automation
- import_article
- generate_social_posts

ทุก Tool ต้องมี

- Input Schema
- Output Schema
- Validation
- Authentication
- Authorization
- Brand Isolation
- Error Handling
- Audit Log
- Idempotency สำหรับคำสั่งที่เปลี่ยนข้อมูล
- Dry Run สำหรับคำสั่งสำคัญ

แยก Permission ระหว่าง Read, Draft, Schedule,
Approve, Publish และ Delete

รองรับคำสั่งภาษาไทย เช่น

"ดูโพสต์ที่ตั้งเวลาไว้วันนี้"

"สร้างโพสต์จากบทความนี้ลง Facebook และ Instagram"

"ตั้งเวลาโพสต์พรุ่งนี้เวลา 09:00 น."

"หาเวลาว่างสำหรับโพสต์อีก 5 เรื่อง"

"หยุดโพสต์ของแบรนด์ A ทั้งหมดชั่วคราว"

"สรุป Engagement ย้อนหลัง 7 วัน"

"สร้างโพสต์เตือนก่อนหมดเขตรับสมัคร 3 วัน"

---

# 11. Automation Rule Engine

สร้าง Automation Builder แบบ Trigger / Condition / Action

Triggers

- Article Published
- Article Updated
- Article Unpublished
- Webhook Received
- Scheduled Time
- Deadline Approaching
- Post Published
- Post Failed
- Token Expiring
- Engagement Threshold

Conditions

- Brand
- Platform
- Category
- Tag
- Keyword
- Date
- Time
- Approval Status
- Content Status
- Media Availability
- Verification Status
- Budget Remaining

Actions

- Create Draft
- Generate Caption
- Generate Media
- Schedule Post
- Request Approval
- Send Notification
- Cancel Post
- Update Post
- Create Reminder
- Update Google Sheets
- Call Webhook

ต้องมี Automation Execution History
รวมถึงป้องกัน Infinite Loop และ Duplicate Execution

---

# 12. UI/UX Requirements

ออกแบบ Dashboard ให้ทันสมัย ใช้งานง่าย
รองรับ Desktop, Tablet และ Mobile

Design Style

- Modern SaaS
- Clean
- Minimal
- Professional
- Light Mode
- Dark Mode
- Responsive
- Accessible
- รองรับภาษาไทยอย่างสมบูรณ์

Brand Colors

- Primary: #354FCC
- Secondary: #1B2138
- Background: #F8FAFC

Main Navigation

1. Dashboard
2. Create Post
3. Calendar
4. Queue
5. Drafts
6. Approvals
7. Published
8. Failed Posts
9. Media Library
10. Campaigns
11. Analytics
12. AI Assistant
13. Automation
14. Social Accounts
15. Brands
16. Team
17. Integrations
18. API & MCP
19. Activity Logs
20. Settings

Dashboard ต้องแสดง

- โพสต์วันนี้
- โพสต์รออนุมัติ
- โพสต์ที่ตั้งเวลาไว้
- โพสต์ที่ล้มเหลว
- โพสต์ถัดไป
- ปฏิทินย่อ
- Social Account Health
- Token Expiration
- Engagement Overview
- API Usage และค่าใช้จ่าย

ทุกหน้าต้องมี Loading State, Empty State,
Error State และ Success Feedback

---

# 13. Database Design

ออกแบบ PostgreSQL Schema อย่างน้อยครอบคลุม

- users
- sessions
- workspaces
- workspace_members
- brands
- roles
- permissions
- social_accounts
- social_credentials
- posts
- post_versions
- post_targets
- post_media
- post_schedules
- publishing_jobs
- publishing_attempts
- publishing_logs
- outbox_events
- media_assets
- media_folders
- campaigns
- content_templates
- approval_requests
- approval_history
- posting_rules
- posting_slots
- automations
- automation_runs
- analytics_snapshots
- ai_providers
- ai_usage
- api_usage
- integrations
- webhooks
- notifications
- audit_logs
- idempotency_keys
- system_settings

กำหนด

- UUID หรือ UUIDv7
- Primary Key
- Foreign Key
- Unique Constraint
- Index
- Check Constraint
- Tenant Isolation
- Created At
- Updated At
- Soft Delete ตามความเหมาะสม
- Database Migration
- Data Retention Policy

สร้าง ER Diagram ด้วย Mermaid
พร้อมอธิบายความสัมพันธ์ของตาราง

---

# 14. Security Requirements

- Encrypt Social Access Token at Rest
- ใช้ Secret Management
- ห้าม Hardcode Credentials
- ห้ามบันทึก Token ลง Log
- HTTPS
- Secure Cookies
- CSRF Protection
- XSS Protection
- SQL Injection Prevention
- SSRF Protection สำหรับ URL Import
- Rate Limiting
- Webhook Signature Verification
- File Type Validation
- Upload Size Limits
- Tenant Isolation
- Least Privilege
- Audit Trail
- Token Rotation
- Backup and Recovery
- Dependency Scanning

ห้ามนำ Production Credentials มาใช้ใน Automated Tests
ห้ามเผยแพร่โพสต์จริงระหว่าง Development และ Testing
โดยไม่ได้รับอนุญาต

---

# 15. SaaS Ready Architecture

ออกแบบให้รองรับฟังก์ชันในอนาคต

- Subscription Plans
- Free Plan
- Pro Plan
- Business Plan
- Agency Plan
- Usage Limits
- Feature Flags
- Billing
- Stripe Integration
- Quota Management
- Custom Branding
- White Label
- Custom Domain
- Customer API Keys
- Public API
- Organization Management

เตรียม Architecture ให้รองรับตั้งแต่ต้น
โดยยังไม่ต้องพัฒนาระบบ Billing ใน MVP

---

# 16. Testing Requirements

ต้องมี

- Unit Tests
- Integration Tests
- End-to-End Tests
- API Contract Tests
- Provider Mock Tests
- Queue Recovery Tests
- Concurrency Tests
- Security Tests
- Timezone Tests
- Permission Tests
- Tenant Isolation Tests

ทดสอบสถานการณ์สำคัญ

1. Worker Restart ระหว่างเผยแพร่โพสต์
2. Redis Restart
3. Social Token หมดอายุ
4. Provider API Timeout
5. Rate Limit
6. โพสต์ซ้ำ
7. แก้ไขโพสต์หลังอนุมัติ
8. ยกเลิกโพสต์ก่อนถึงเวลา
9. บาง Platform เผยแพร่สำเร็จ บาง Platform ล้มเหลว
10. การเข้าถึงข้อมูลข้าม Brand
11. บทความหมดเขตระหว่างรอคิว
12. Webhook ถูกส่งซ้ำ
13. Scheduler หลาย Instance ทำงานพร้อมกัน
14. AI Agent พยายามใช้สิทธิ์เกินกว่าที่ได้รับ
15. ระบบกลับมาทำงานหลัง Server Downtime

---

# 17. Development Roadmap

## Phase 0 — Discovery & Planning

- สำรวจ Repository เดิม
- ตรวจสอบ Infrastructure ที่มีอยู่
- วิเคราะห์ Business Requirements
- ตรวจสอบ Official Social Media APIs
- จัดทำ Feature Matrix
- ประเมิน API Cost
- ระบุ External Dependencies
- จัดลำดับ MVP
- สรุปความเสี่ยง

## Phase 1 — Foundation

- Repository Setup
- Docker Compose
- PostgreSQL
- Redis
- Authentication
- Workspace
- Brand Management
- RBAC
- Dashboard Layout

## Phase 2 — Core Publishing

- Post Composer
- Media Library
- Calendar
- Scheduling Engine
- Queue Worker
- Approval Workflow
- Mock Social Provider

## Phase 3 — Real Social Integration

เรียงลำดับความสำคัญ

1. Facebook Pages
2. Instagram
3. Threads
4. X
5. TikTok
6. YouTube
7. LINE OA
8. Other Platforms

## Phase 4 — MCP & CMS Integration

- MCP Server
- ChatGPT Integration
- Ghost CMS
- WordPress
- Webhooks
- Google Sheets

## Phase 5 — AI & Automation

- AI Content Generator
- Brand Voice
- Automation Builder
- TCAS Deadline Automation
- Smart Scheduling

## Phase 6 — Analytics

- Analytics Collection
- Dashboard
- Reports
- Performance Recommendations
- Cost Tracking

## Phase 7 — Production

- Security Review
- Performance Optimization
- Monitoring
- Backup
- Deployment
- Recovery Testing
- Documentation

## Phase 8 — SaaS Expansion

- Billing
- Subscription
- Public API
- White Label
- Customer Onboarding

---

# 18. Required Deliverables

สร้างและอัปเดตไฟล์ต่อไปนี้ภายใน Repository

- README.md
- AGENTS.md
- PROJECT_OVERVIEW.md
- PRD.md
- BUSINESS_REQUIREMENTS.md
- FUNCTIONAL_REQUIREMENTS.md
- NON_FUNCTIONAL_REQUIREMENTS.md
- ARCHITECTURE.md
- DATABASE_SCHEMA.md
- API_SPECIFICATION.md
- SOCIAL_API_MATRIX.md
- MCP_SPECIFICATION.md
- SECURITY.md
- TEST_PLAN.md
- DEPLOYMENT.md
- ROADMAP.md
- TASKS.md
- PROGRESS.md
- CHANGELOG.md
- COST_ESTIMATION.md
- .env.example
- docker-compose.yml

เอกสารอธิบายเป็นภาษาไทย
Source Code, Naming และ Technical Comments ใช้ภาษาอังกฤษ

---

# 19. AI Working Rules

1. ตรวจสอบ Repository และไฟล์ที่มีอยู่ก่อนสร้างใหม่
2. ห้ามลบหรือเขียนทับงานเดิมโดยไม่มีเหตุผล
3. ห้ามสร้าง API Endpoint ของ Third-party ขึ้นเอง
4. ตรวจสอบ Official Documentation ก่อนเชื่อมต่อ API
5. ห้ามรายงานว่าเสร็จหากยังไม่ได้ทดสอบ
6. ห้ามใช้ Mock Data ใน Production
7. แยก Mock Provider ออกจาก Real Provider อย่างชัดเจน
8. ทุก Feature ต้องมี Acceptance Criteria
9. ทุก Database Change ต้องมี Migration
10. ทุก API ต้องมี Validation และ Error Handling
11. ทุก Phase ต้องผ่าน Build, Lint และ Tests ที่เกี่ยวข้อง
12. หากพบ Bug ให้แก้ไขและทดสอบซ้ำ
13. หลีกเลี่ยง Overengineering
14. คำนึงถึงต้นทุนสำหรับ Solo Developer
15. ใช้ Open Source เมื่อเหมาะสม
16. ห้ามเปิดใช้บริการเสียเงินโดยไม่ได้รับอนุญาต
17. ห้าม Deploy Production โดยไม่ได้รับอนุญาต
18. ห้ามโพสต์ลง Social Media จริงโดยไม่ได้รับอนุญาต
19. เมื่อพบ Blocker ให้ทำส่วนอื่นที่ไม่ติดข้อจำกัดต่อ
20. อัปเดต TASKS.md และ PROGRESS.md ทุกครั้งที่ทำงานสำคัญเสร็จ
21. เมื่อเริ่ม Session ใหม่ ให้อ่าน AGENTS.md และ PROGRESS.md ก่อน
22. ห้ามเปลี่ยน Technology Stack โดยไม่มีเหตุผลทางเทคนิค
23. แยกงานที่ทำเสร็จแล้ว งานที่จำลอง และงานที่รอ Credential อย่างชัดเจน

---

# 20. Reporting Format

เมื่อทำงานแต่ละ Milestone เสร็จให้รายงาน

## Completed
งานที่ดำเนินการเสร็จแล้ว

## Files Changed
ไฟล์ที่สร้างหรือแก้ไข

## Test Results
ผลการทดสอบจริง

## Issues
ปัญหาที่พบและวิธีแก้ไข

## Blockers
สิ่งที่ยังติดข้อจำกัด

## Estimated Cost
ค่าใช้จ่ายที่อาจเกิดขึ้น

## Next Tasks
งานลำดับถัดไป

## Overall Progress
ความคืบหน้าจากจำนวน Acceptance Criteria ที่ผ่านจริง

---

# 21. First Execution

เริ่มทำงานทันทีตามลำดับดังนี้

1. สำรวจ Workspace และ Repository
2. วิเคราะห์ Requirement ทั้งหมด
3. ตรวจสอบ Official API ของแต่ละ Social Platform
4. จัดทำตารางเปรียบเทียบความสามารถและต้นทุน
5. จัดทำ Product Requirement Document
6. ออกแบบ System Architecture ด้วย Mermaid
7. ออกแบบ Database ER Diagram
8. ออกแบบ User Flow
9. ออกแบบ API Contracts
10. จัดทำ Development Backlog
11. กำหนด MVP และ Acceptance Criteria
12. สร้าง Project Structure
13. เริ่มพัฒนา Phase 1
14. ทดสอบและรายงานผล

หากมีสิทธิ์เข้าถึง Coding Environment
ให้สร้างไฟล์และพัฒนาโปรแกรมจริงต่อเนื่อง
อย่าหยุดเพียงการเสนอแผน

หากไม่มี Coding Environment
ให้จัดทำเอกสารและ Source Code ที่สามารถนำไปใช้งานต่อได้
พร้อมระบุข้อจำกัดตามจริง

ให้เลือกแนวทางที่เหมาะสมเองสำหรับการตัดสินใจทางเทคนิคทั่วไป
ถามเจ้าของโครงการเฉพาะเรื่องที่มีผลต่อ Business Logic
ค่าใช้จ่าย ความปลอดภัย หรือการเปลี่ยนแปลงที่ย้อนกลับได้ยาก

เป้าหมายสุดท้ายคือระบบที่สามารถใช้งานจริง
จัดการ Social Media ได้จาก Dashboard และ ChatGPT
มีความเสถียร ปลอดภัย ดูแลรักษาง่าย และขยายระบบได้ในอนาคต
