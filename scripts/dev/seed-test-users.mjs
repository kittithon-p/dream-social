#!/usr/bin/env node
// Seeds role-based TEST users through the real API: owner invites each user, the invitation e-mail is read from
// Mailpit, and the invitation is accepted. Re-runnable (existing users are skipped). DEVELOPMENT ONLY: it refuses
// non-local URLs. Secrets it creates (TOTP secret, recovery codes, API token) are written to .dev/test-users.md,
// which is git-ignored.
//
// Usage (from the repo root, with api + worker + scheduler + Mailpit running):
//   make seed-test-users
// or: set -a; source .env; set +a; node scripts/dev/seed-test-users.mjs
import { createHmac } from 'node:crypto'
import { mkdirSync, writeFileSync } from 'node:fs'

// The ports of .env (make loads it), so that another installation on the usual ports is never touched.
const API = process.env.API_URL ?? `http://localhost:${(process.env.HTTP_ADDR ?? ':8080').split(':').pop()}`
const MAILPIT = process.env.MAILPIT_URL ?? `http://localhost:${process.env.DEV_MAIL_UI_PORT ?? 8025}`
const OWNER_EMAIL = process.env.OWNER_EMAIL ?? process.env.BOOTSTRAP_EMAIL
const OWNER_PASSWORD = process.env.OWNER_PASSWORD ?? process.env.BOOTSTRAP_PASSWORD
const TEST_PASSWORD = process.env.TEST_PASSWORD ?? 'Test-Password-2026'

for (const u of [API, MAILPIT]) {
  if (!['localhost', '127.0.0.1'].includes(new URL(u).hostname)) {
    console.error(`refusing: ${u} is not local (this script is for development only)`)
    process.exit(2)
  }
}
if (!OWNER_EMAIL || !OWNER_PASSWORD) {
  console.error('OWNER_EMAIL and OWNER_PASSWORD (or BOOTSTRAP_EMAIL and BOOTSTRAP_PASSWORD from .env) are required')
  process.exit(2)
}

const USERS = [
  { email: 'admin@dreamsocial.test', name: 'แอดมิน ทดสอบ', role: 'admin' },
  { email: 'manager@dreamsocial.test', name: 'ผู้จัดการ ทดสอบ', role: 'manager' },
  { email: 'editor@dreamsocial.test', name: 'บรรณาธิการ ทดสอบ', role: 'editor' },
  { email: 'editor.brand@dreamsocial.test', name: 'บรรณาธิการเฉพาะแบรนด์', role: 'editor', firstBrandOnly: true },
  { email: 'creator@dreamsocial.test', name: 'ครีเอเตอร์ ทดสอบ', role: 'content_creator' },
  { email: 'reviewer@dreamsocial.test', name: 'ผู้ตรวจ ทดสอบ', role: 'reviewer' },
  { email: 'analyst@dreamsocial.test', name: 'นักวิเคราะห์ ทดสอบ', role: 'analyst' },
  { email: 'viewer@dreamsocial.test', name: 'ผู้ชม ทดสอบ', role: 'viewer' },
  { email: 'mfa@dreamsocial.test', name: 'ทดสอบ 2FA', role: 'editor', mfa: true },
]
const OUTSIDER = { email: 'outsider@dreamsocial.test', name: 'คนนอก Workspace', workspace: { name: 'Partner Co (ทดสอบ)', slug: 'partner-co-test' } }
const AI_KEY = { name: 'ChatGPT (ทดสอบ)', scopes: ['workspace.read', 'brands.read', 'social_accounts.read', 'posts.read', 'posts.draft', 'media.read', 'ai.use'] }

class Session {
  cookies = new Map()
  async req(method, path, body) {
    const headers = { 'Content-Type': 'application/json' }
    if (this.cookies.size) headers.Cookie = [...this.cookies].map(([k, v]) => `${k}=${v}`).join('; ')
    const csrf = this.cookies.get('ds_csrf')
    if (csrf && method !== 'GET') headers['X-CSRF-Token'] = csrf
    const res = await fetch(API + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) })
    for (const c of res.headers.getSetCookie()) {
      const pair = c.split(';')[0]
      const i = pair.indexOf('=')
      const k = pair.slice(0, i).trim()
      const v = pair.slice(i + 1).trim()
      if (v === '' || /max-age=(-1|0)\b/i.test(c)) this.cookies.delete(k)
      else this.cookies.set(k, v)
    }
    const text = await res.text()
    let json
    try { json = text ? JSON.parse(text) : undefined } catch { json = text }
    return { status: res.status, json }
  }
  async must(method, path, body) {
    const r = await this.req(method, path, body)
    if (r.status >= 400) throw new Error(`${method} ${path} -> ${r.status} ${JSON.stringify(r.json)}`)
    return r.json?.data
  }
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

async function invitationToken(email, since) {
  for (let i = 0; i < 40; i++) {
    const res = await fetch(`${MAILPIT}/api/v1/search?query=${encodeURIComponent(`to:"${email}"`)}`)
    const { messages = [] } = await res.json()
    // Mailpit search is fuzzy (to:"a@x.test" also matches b@x.test), so compare the recipient exactly.
    const fresh = messages.find((m) => new Date(m.Created).getTime() >= since - 1000 && (m.To ?? []).some((t) => t.Address?.toLowerCase() === email))
    if (fresh) {
      const msg = await (await fetch(`${MAILPIT}/api/v1/message/${fresh.ID}`)).json()
      const m = /token=([A-Za-z0-9_%-]+)/.exec(msg.Text ?? '')
      if (m) return decodeURIComponent(m[1])
    }
    await sleep(500)
  }
  throw new Error(`no invitation e-mail for ${email} in Mailpit (is the worker + scheduler running?)`)
}

async function inviteAndAccept(owner, ws, user, roleId, brandIds) {
  const open = await owner.must('GET', `/api/v1/workspaces/${ws}/invitations`)
  for (const inv of open.filter((i) => i.email === user.email)) await owner.must('DELETE', `/api/v1/workspaces/${ws}/invitations/${inv.id}`)
  const since = Date.now()
  await owner.must('POST', `/api/v1/workspaces/${ws}/invitations`, brandIds ? { email: user.email, role_id: roleId, all_brands: false, brand_ids: brandIds } : { email: user.email, role_id: roleId, all_brands: true })
  const token = await invitationToken(user.email, since)
  const s = new Session()
  await s.must('POST', '/api/v1/invitations/accept', { token, display_name: user.name, password: TEST_PASSWORD })
  return s
}

function base32Decode(s) {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  let bits = 0, value = 0
  const out = []
  for (const ch of s.replace(/=+$/, '').toUpperCase()) {
    value = (value << 5) | alphabet.indexOf(ch)
    bits += 5
    if (bits >= 8) { out.push((value >>> (bits - 8)) & 0xff); bits -= 8; value &= (1 << bits) - 1 }
  }
  return Buffer.from(out)
}

function totp(secret, at = Date.now()) {
  const counter = Buffer.alloc(8)
  counter.writeBigUInt64BE(BigInt(Math.floor(at / 30000)))
  const h = createHmac('sha1', base32Decode(secret)).update(counter).digest()
  const o = h[h.length - 1] & 0x0f
  return String((h.readUInt32BE(o) & 0x7fffffff) % 1_000_000).padStart(6, '0')
}

async function main() {
  const owner = new Session()
  const login = await owner.must('POST', '/api/v1/auth/login', { email: OWNER_EMAIL, password: OWNER_PASSWORD })
  if (login.mfa_required) throw new Error('owner has 2FA enabled; set OWNER_TOTP support or disable 2FA for seeding')
  const me = await owner.must('GET', '/api/v1/me')
  const ws = me.workspaces.find((w) => w.role_key === 'owner')?.id
  if (!ws) throw new Error('owner has no workspace')
  const roles = Object.fromEntries((await owner.must('GET', `/api/v1/workspaces/${ws}/roles`)).map((r) => [r.key, r.id]))
  // The brand-limited editor sees the first brand only; an empty workspace gets a test brand.
  const brandList = await owner.must('GET', `/api/v1/workspaces/${ws}/brands`)
  const firstBrand = brandList[0] ?? (await owner.must('POST', `/api/v1/workspaces/${ws}/brands`, { name: 'Test brand' }))
  const existing = new Set((await owner.must('GET', `/api/v1/workspaces/${ws}/members`)).map((m) => m.email))

  const report = []
  const secrets = []
  for (const u of USERS) {
    if (existing.has(u.email)) { report.push({ ...u, status: 'มีอยู่แล้ว' }); continue }
    const brandIds = u.firstBrandOnly ? [firstBrand.id] : undefined
    const s = await inviteAndAccept(owner, ws, u, roles[u.role], brandIds)
    const access = (await s.must('GET', `/api/v1/workspaces/${ws}`)).access
    const visible = (await s.must('GET', `/api/v1/workspaces/${ws}/brands`)).map((b) => b.name)
    if (access.role_key !== u.role) throw new Error(`${u.email}: role ${access.role_key}, want ${u.role}`)
    if (u.mfa) {
      const { secret } = await s.must('POST', '/api/v1/me/2fa/setup')
      const { recovery_codes } = await s.must('POST', '/api/v1/me/2fa/enable', { code: totp(secret) })
      secrets.push(`### ${u.email} (2FA)\n\n- TOTP secret (ใส่ในแอป Authenticator แบบกรอกเอง): \`${secret}\`\n- Recovery codes: ${recovery_codes.map((c) => '`' + c + '`').join(' ')}\n`)
    }
    report.push({ ...u, status: 'สร้างใหม่', permissions: access.permissions.length, visible })
  }

  // A user in a different workspace only, for tenant-isolation checks.
  let partner = (await owner.must('GET', '/api/v1/workspaces')).find((w) => w.slug === OUTSIDER.workspace.slug)
  if (!partner) partner = await owner.must('POST', '/api/v1/workspaces', { name: OUTSIDER.workspace.name, slug: OUTSIDER.workspace.slug })
  const partnerMembers = new Set((await owner.must('GET', `/api/v1/workspaces/${partner.id}/members`)).map((m) => m.email))
  if (partnerMembers.has(OUTSIDER.email)) {
    report.push({ ...OUTSIDER, role: 'owner (Partner Co)', status: 'มีอยู่แล้ว' })
  } else {
    const partnerRoles = Object.fromEntries((await owner.must('GET', `/api/v1/workspaces/${partner.id}/roles`)).map((r) => [r.key, r.id]))
    const s = await inviteAndAccept(owner, partner.id, OUTSIDER, partnerRoles.owner)
    const denied = await s.req('GET', `/api/v1/workspaces/${ws}/brands`)
    if (denied.status !== 404) throw new Error(`outsider can see the main workspace (status ${denied.status})`)
    report.push({ ...OUTSIDER, role: 'owner (Partner Co)', status: 'สร้างใหม่ (เห็น Dream Social ไม่ได้ ✓)' })
  }

  // An AI-agent API key with read + draft scopes only.
  const keys = await owner.must('GET', `/api/v1/workspaces/${ws}/api-keys`)
  if (!keys.some((k) => k.name === AI_KEY.name && !k.revoked_at)) {
    const created = await owner.must('POST', `/api/v1/workspaces/${ws}/api-keys`, { name: AI_KEY.name, scopes: AI_KEY.scopes, is_ai_agent: true, expires_in_days: 30 })
    secrets.push(`### API key: ${AI_KEY.name} (AI agent, 30 วัน)\n\n- Token: \`${created.token}\`\n- Scopes: ${AI_KEY.scopes.join(', ')}\n- ทดลอง: \`curl -H "Authorization: Bearer ${created.token}" ${API}/api/v1/workspaces/${ws}/brands\`\n`)
  }

  console.log('\nรหัสผ่านของผู้ใช้ทดสอบทุกคน: ' + TEST_PASSWORD + '\n')
  console.table(report.map((r) => ({ email: r.email, role: r.role, brands: r.firstBrandOnly ? firstBrand.name : 'ทุกแบรนด์', '2FA': r.mfa ? 'เปิด' : '', status: r.status, 'เห็นแบรนด์': r.visible?.join(', ') ?? '' })))
  if (secrets.length) {
    mkdirSync('.dev', { recursive: true })
    const file = '.dev/test-users.md'
    writeFileSync(file, `# ข้อมูลลับของผู้ใช้ทดสอบ (local เท่านั้น, ไม่อยู่ใน git)\n\nสร้างเมื่อ ${new Date().toISOString()}\n\n${secrets.join('\n')}`, { flag: 'a' })
    console.log(`\nTOTP secret / recovery codes / API token ถูกบันทึกที่ ${file}`)
  }
}

main().catch((e) => { console.error('seed failed:', e.message); process.exit(1) })
