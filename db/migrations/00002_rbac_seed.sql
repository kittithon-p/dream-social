-- +goose Up
-- Permission catalog and system roles. internal/rbac/catalog.go mirrors this data; TestCatalogMatchesDatabase enforces parity.

INSERT INTO permissions (key, category, description_th, description_en) VALUES
  ('workspace.read', 'workspace', 'ดูข้อมูล Workspace', 'View workspace'),
  ('workspace.manage', 'workspace', 'แก้ไขการตั้งค่า Workspace', 'Manage workspace settings'),
  ('workspace.delete', 'workspace', 'ลบ Workspace', 'Delete workspace'),
  ('members.read', 'team', 'ดูสมาชิกทีม', 'View team members'),
  ('members.manage', 'team', 'เชิญ แก้ไข และนำสมาชิกออก', 'Invite, edit and remove members'),
  ('roles.manage', 'team', 'สร้างและแก้ไข Custom Role', 'Create and edit custom roles'),
  ('brands.read', 'brand', 'ดูแบรนด์', 'View brands'),
  ('brands.manage', 'brand', 'สร้างและแก้ไขแบรนด์', 'Create and edit brands'),
  ('websites.manage', 'brand', 'จัดการเว็บไซต์ของแบรนด์', 'Manage brand websites'),
  ('social_accounts.read', 'social', 'ดูบัญชี Social Media', 'View social accounts'),
  ('social_accounts.manage', 'social', 'เชื่อมต่อและยกเลิกบัญชี Social Media', 'Connect and disconnect social accounts'),
  ('posts.read', 'posts', 'ดูโพสต์', 'View posts'),
  ('posts.draft', 'posts', 'สร้างและแก้ไขแบบร่าง', 'Create and edit drafts'),
  ('posts.schedule', 'posts', 'ตั้งเวลาและเข้าคิวโพสต์', 'Schedule and queue posts'),
  ('posts.approve', 'posts', 'อนุมัติหรือปฏิเสธโพสต์', 'Approve or reject posts'),
  ('posts.publish', 'posts', 'เผยแพร่โพสต์ทันที', 'Publish posts immediately'),
  ('posts.delete', 'posts', 'ยกเลิกและลบโพสต์', 'Cancel and delete posts'),
  ('queue.control', 'posts', 'หยุด เริ่ม และหยุดฉุกเฉินคิวโพสต์', 'Pause, resume and emergency-stop queues'),
  ('media.read', 'media', 'ดูคลังสื่อ', 'View media library'),
  ('media.manage', 'media', 'อัปโหลดและจัดการสื่อ', 'Upload and manage media'),
  ('campaigns.manage', 'posts', 'จัดการแคมเปญ', 'Manage campaigns'),
  ('analytics.read', 'analytics', 'ดูรายงานและสถิติ', 'View analytics'),
  ('ai.use', 'ai', 'ใช้งานผู้ช่วย AI', 'Use AI assistant'),
  ('automation.read', 'automation', 'ดู Automation', 'View automations'),
  ('automation.manage', 'automation', 'สร้างและแก้ไข Automation', 'Create and edit automations'),
  ('integrations.manage', 'integrations', 'จัดการการเชื่อมต่อ CMS และ Webhook', 'Manage CMS and webhook integrations'),
  ('api_keys.manage', 'integrations', 'จัดการ API Key และ MCP', 'Manage API keys and MCP access'),
  ('audit.read', 'security', 'ดู Activity Logs', 'View activity logs'),
  ('settings.manage', 'workspace', 'จัดการการตั้งค่าระบบของ Workspace', 'Manage workspace system settings'),
  ('billing.manage', 'workspace', 'จัดการแพ็กเกจและการชำระเงิน (อนาคต)', 'Manage plan and billing (future)');

INSERT INTO roles (workspace_id, key, name, description, is_system) VALUES
  (NULL, 'owner', 'Owner', 'เจ้าของ Workspace มีสิทธิ์ทั้งหมด', true),
  (NULL, 'admin', 'Admin', 'ผู้ดูแลระบบ ยกเว้นการลบ Workspace และการชำระเงิน', true),
  (NULL, 'manager', 'Manager', 'ผู้จัดการ Content และแบรนด์', true),
  (NULL, 'editor', 'Editor', 'แก้ไขและตั้งเวลาโพสต์', true),
  (NULL, 'content_creator', 'Content Creator', 'สร้างแบบร่างและอัปโหลดสื่อ', true),
  (NULL, 'reviewer', 'Reviewer', 'ตรวจสอบและอนุมัติโพสต์', true),
  (NULL, 'analyst', 'Analyst', 'ดูรายงานและสถิติ', true),
  (NULL, 'viewer', 'Viewer', 'ดูข้อมูลอย่างเดียว', true),
  (NULL, 'ai_agent', 'AI Agent', 'สำหรับ AI Agent สร้างแบบร่างได้ แต่ไม่สามารถอนุมัติหรือเผยแพร่ได้โดยค่าเริ่มต้น', true);

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key FROM roles r CROSS JOIN permissions p WHERE r.workspace_id IS NULL AND r.key = 'owner' AND p.key IN ('workspace.read', 'workspace.manage', 'workspace.delete', 'members.read', 'members.manage', 'roles.manage', 'brands.read', 'brands.manage', 'websites.manage', 'social_accounts.read', 'social_accounts.manage', 'posts.read', 'posts.draft', 'posts.schedule', 'posts.approve', 'posts.publish', 'posts.delete', 'queue.control', 'media.read', 'media.manage', 'campaigns.manage', 'analytics.read', 'ai.use', 'automation.read', 'automation.manage', 'integrations.manage', 'api_keys.manage', 'audit.read', 'settings.manage', 'billing.manage');

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key FROM roles r CROSS JOIN permissions p WHERE r.workspace_id IS NULL AND r.key = 'admin' AND p.key IN ('workspace.read', 'workspace.manage', 'members.read', 'members.manage', 'roles.manage', 'brands.read', 'brands.manage', 'websites.manage', 'social_accounts.read', 'social_accounts.manage', 'posts.read', 'posts.draft', 'posts.schedule', 'posts.approve', 'posts.publish', 'posts.delete', 'queue.control', 'media.read', 'media.manage', 'campaigns.manage', 'analytics.read', 'ai.use', 'automation.read', 'automation.manage', 'integrations.manage', 'api_keys.manage', 'audit.read', 'settings.manage');

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key FROM roles r CROSS JOIN permissions p WHERE r.workspace_id IS NULL AND r.key = 'manager' AND p.key IN ('workspace.read', 'members.read', 'brands.read', 'brands.manage', 'websites.manage', 'social_accounts.read', 'social_accounts.manage', 'posts.read', 'posts.draft', 'posts.schedule', 'posts.approve', 'posts.publish', 'posts.delete', 'queue.control', 'media.read', 'media.manage', 'campaigns.manage', 'analytics.read', 'ai.use', 'automation.read', 'automation.manage', 'audit.read');

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key FROM roles r CROSS JOIN permissions p WHERE r.workspace_id IS NULL AND r.key = 'editor' AND p.key IN ('workspace.read', 'members.read', 'brands.read', 'social_accounts.read', 'posts.read', 'posts.draft', 'posts.schedule', 'posts.delete', 'media.read', 'media.manage', 'campaigns.manage', 'analytics.read', 'ai.use', 'automation.read');

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key FROM roles r CROSS JOIN permissions p WHERE r.workspace_id IS NULL AND r.key = 'content_creator' AND p.key IN ('workspace.read', 'brands.read', 'social_accounts.read', 'posts.read', 'posts.draft', 'media.read', 'media.manage', 'ai.use');

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key FROM roles r CROSS JOIN permissions p WHERE r.workspace_id IS NULL AND r.key = 'reviewer' AND p.key IN ('workspace.read', 'brands.read', 'social_accounts.read', 'posts.read', 'posts.approve', 'media.read', 'analytics.read');

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key FROM roles r CROSS JOIN permissions p WHERE r.workspace_id IS NULL AND r.key = 'analyst' AND p.key IN ('workspace.read', 'brands.read', 'social_accounts.read', 'posts.read', 'media.read', 'analytics.read');

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key FROM roles r CROSS JOIN permissions p WHERE r.workspace_id IS NULL AND r.key = 'viewer' AND p.key IN ('workspace.read', 'brands.read', 'social_accounts.read', 'posts.read', 'media.read');

INSERT INTO role_permissions (role_id, permission_key)
SELECT r.id, p.key FROM roles r CROSS JOIN permissions p WHERE r.workspace_id IS NULL AND r.key = 'ai_agent' AND p.key IN ('workspace.read', 'brands.read', 'social_accounts.read', 'posts.read', 'posts.draft', 'media.read', 'media.manage', 'analytics.read', 'ai.use', 'automation.read');

-- +goose Down
DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE is_system);
DELETE FROM roles WHERE is_system;
DELETE FROM permissions;
