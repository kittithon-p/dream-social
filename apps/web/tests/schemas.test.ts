import { describe, expect, it } from 'vitest'

import {
  apiKeySchema,
  auditLogSchema,
  brandSchema,
  meSchema,
  memberSchema,
  userSchema,
  workspaceDetailSchema,
} from '@/lib/api/schemas'
import {
  brandFormToInput,
  brandToFormValues,
  createApiKeySchema,
  createBrandSchema,
  createInvitationSchema,
  createMfaCodeSchema,
  createRegisterSchema,
  createVerifyRegistrationSchema,
  defaultBrandValues,
  normaliseOtp,
  parseWordList,
  slugify,
} from '@/lib/forms/schemas'
import { thDict as th } from './dicts'

const user = {
  id: 'u1',
  email: 'owner@example.com',
  display_name: 'Kitti',
  locale: 'th',
  timezone: 'Asia/Bangkok',
  is_super_admin: false,
  totp_enabled: true,
  email_verified: true,
  has_password: true,
  created_at: '2026-12-01T00:00:00Z',
}

const brand = {
  id: 'b1',
  workspace_id: 'w1',
  name: 'Blue Harbor',
  slug: 'blue-harbor',
  color: '#354FCC',
  description: '',
  timezone: 'Asia/Bangkok',
  default_language: 'th',
  status: 'active',
  guidelines: '',
  ai_settings: {
    system_prompt: '',
    tone_of_voice: 'friendly',
    target_audience: '',
    forbidden_words: null,
    hashtag_rules: '',
    cta_rules: '',
    logo_rules: '',
    content_guidelines: '',
    model: '',
    monthly_budget_usd: 500,
  },
  publishing_rules: { min_interval_minutes: 120, daily_post_limit: 0, reels_min_lead_minutes: 45, duplicate_check: true, block_expired_content: true },
  approval_policy: { mode: 'manual', levels: 1, allow_ai_self_approval: false },
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-02T00:00:00Z',
}

describe('response schemas', () => {
  it('parses /me and tolerates a null workspaces array', () => {
    const parsed = meSchema.parse({ user, workspaces: null })
    expect(parsed.workspaces).toEqual([])
    expect(parsed.user.locale).toBe('th')
  })

  it('keeps any language code and defaults a missing has_password', () => {
    const { has_password: _omit, ...legacy } = user
    const parsed = userSchema.parse({ ...legacy, locale: 'fr' })
    // The interface falls back to English for codes it does not offer.
    expect(parsed.locale).toBe('fr')
    expect(parsed.has_password).toBe(true)
  })

  it('parses a brand and coerces null forbidden_words to []', () => {
    const parsed = brandSchema.parse(brand)
    expect(parsed.ai_settings.forbidden_words).toEqual([])
    expect(parsed.publishing_rules.min_interval_minutes).toBe(120)
  })

  it('rejects a brand with an unknown status', () => {
    expect(brandSchema.safeParse({ ...brand, status: 'deleted' }).success).toBe(false)
  })

  it('keeps API key brand_ids null as “all brands” (no coercion)', () => {
    const base = {
      id: 'k1',
      name: 'ChatGPT',
      prefix: 'dsk_ab12',
      scopes: ['posts.draft'],
      is_ai_agent: true,
      expires_at: null,
      last_used_at: null,
      revoked_at: null,
      created_at: '2026-12-01T00:00:00Z',
    }
    expect(apiKeySchema.parse({ ...base, brand_ids: null }).brand_ids).toBeNull()
    expect(apiKeySchema.parse({ ...base, brand_ids: ['b1'] }).brand_ids).toEqual(['b1'])
  })

  it('parses members with a null last_login_at', () => {
    const parsed = memberSchema.parse({
      id: 'm1',
      user_id: 'u1',
      email: 'a@b.co',
      display_name: 'A',
      role_id: 'r1',
      role_key: 'owner',
      role_name: 'Owner',
      all_brands: true,
      brand_ids: [],
      status: 'active',
      totp_enabled: false,
      last_login_at: null,
      created_at: '2026-12-01T00:00:00Z',
    })
    expect(parsed.last_login_at).toBeNull()
  })

  it('parses audit logs with nullable actor fields', () => {
    const parsed = auditLogSchema.parse({
      id: 'a1',
      action: 'brand.create',
      actor_type: 'user',
      actor_email: null,
      target_type: 'brand',
      target_id: 'b1',
      ip: '127.0.0.1',
      metadata: null,
      created_at: '2026-12-01T00:00:00Z',
    })
    expect(parsed.actor_name).toBeNull()
    expect(parsed.brand_id).toBeNull()
    expect(parsed.metadata).toEqual({})
  })

  it('parses workspace access', () => {
    const parsed = workspaceDetailSchema.parse({
      workspace: { id: 'w1', name: 'Acme', slug: 'acme', timezone: 'Asia/Bangkok', locale: 'th', currency: 'THB', plan_code: 'self_hosted', created_at: 'x', updated_at: 'y' },
      access: { role_key: 'owner', role_name: 'Owner', permissions: ['brands.read'], all_brands: true, brand_ids: null },
    })
    expect(parsed.access.brand_ids).toEqual([])
  })
})

describe('brand form schema', () => {
  const schema = createBrandSchema(th)

  it('uses safe publishing defaults', () => {
    const defaults = defaultBrandValues()
    expect(defaults.publishing_rules.min_interval_minutes).toBe(120)
    expect(defaults.publishing_rules.reels_min_lead_minutes).toBe(45)
    expect(defaults.approval_policy.allow_ai_self_approval).toBe(false)
    expect(defaults.timezone).toBe('Asia/Bangkok')
  })

  it('accepts valid input and rejects bad slug, colour and ranges', () => {
    const valid = { ...defaultBrandValues(), name: 'Acme Studio', slug: 'acme-studio' }
    expect(schema.safeParse(valid).success).toBe(true)
    const result = schema.safeParse({
      ...valid,
      slug: 'Bad Slug',
      color: 'blue',
      publishing_rules: { ...valid.publishing_rules, min_interval_minutes: 20000 },
    })
    expect(result.success).toBe(false)
    const paths = result.success ? [] : result.error.issues.map((issue) => issue.path.join('.'))
    expect(paths).toEqual(expect.arrayContaining(['slug', 'color', 'publishing_rules.min_interval_minutes']))
  })

  it('requires at least one approval level unless mode is automatic', () => {
    const base = { ...defaultBrandValues(), name: 'X', slug: 'x' }
    const manual = schema.safeParse({ ...base, approval_policy: { ...base.approval_policy, mode: 'manual', levels: 0 } })
    expect(manual.success).toBe(false)
    const automatic = schema.safeParse({ ...base, approval_policy: { ...base.approval_policy, mode: 'automatic', levels: 0 } })
    expect(automatic.success).toBe(true)
  })

  it('never allows AI self-approval', () => {
    const base = { ...defaultBrandValues(), name: 'X', slug: 'x' }
    expect(schema.safeParse({ ...base, approval_policy: { ...base.approval_policy, allow_ai_self_approval: true } }).success).toBe(false)
  })

  it('approves what an API key sends at once by default, and knows only two choices', () => {
    const base = { ...defaultBrandValues(), name: 'X', slug: 'x' }
    expect(base.approval_policy.via_api_key).toBe('approve')
    expect(schema.safeParse({ ...base, approval_policy: { ...base.approval_policy, via_api_key: 'wait' } }).success).toBe(true)
    expect(schema.safeParse({ ...base, approval_policy: { ...base.approval_policy, via_api_key: 'sometimes' } }).success).toBe(false)
    // An answer without the field is a brand nobody has chosen for.
    expect(brandSchema.parse(brand).approval_policy.via_api_key).toBe('approve')
  })

  it('keeps what the brand chose for what an API key sends', () => {
    const waiting = brandSchema.parse({ ...brand, approval_policy: { ...brand.approval_policy, via_api_key: 'wait' } })
    const values = brandToFormValues(waiting)
    expect(values.approval_policy.via_api_key).toBe('wait')
    expect(brandFormToInput(schema.parse(values), 'edit').approval_policy.via_api_key).toBe('wait')
  })

  it('round-trips a brand and omits status on create', () => {
    const parsedBrand = brandSchema.parse({ ...brand, ai_settings: { ...brand.ai_settings, forbidden_words: ['spam', 'ฟรี'] } })
    const values = brandToFormValues(parsedBrand)
    expect(values.ai_settings.forbidden_words).toBe('spam\nฟรี')
    const output = schema.parse(values)
    const createBody = brandFormToInput(output, 'create')
    expect('status' in createBody).toBe(false)
    expect(createBody.ai_settings.forbidden_words).toEqual(['spam', 'ฟรี'])
    expect(brandFormToInput(output, 'edit').status).toBe('active')
  })
})

describe('form helpers', () => {
  it('splits word lists on newlines and commas', () => {
    expect(parseWordList(' a, b\n\nc ,a ')).toEqual(['a', 'b', 'c'])
  })

  it('lets the server make the slug of a name no slug can hold', () => {
    expect(createBrandSchema(th).safeParse({ ...defaultBrandValues(), name: 'แบรนด์', slug: '' }).success).toBe(true)
  })

  it('slugifies names', () => {
    expect(slugify('Green 4 Living!')).toBe('green-4-living')
    expect(slugify('ร้านหนังสือ')).toBe('')
  })

  it('normalises OTP input', () => {
    expect(normaliseOtp('123 456')).toBe('123456')
    expect(createMfaCodeSchema(th).safeParse({ code: '123 456' }).success).toBe(true)
    expect(createMfaCodeSchema(th).safeParse({ code: '12345' }).success).toBe(false)
  })

  it('enforces the 12-character password policy and matching confirmation', () => {
    expect(createRegisterSchema(th).safeParse({ email: 'k@example.com' }).success).toBe(true)
    expect(createRegisterSchema(th).safeParse({ email: 'not-an-address' }).success).toBe(false)
    const schema = createVerifyRegistrationSchema(th)
    const base = { display_name: 'K', workspace_name: 'Acme', password: 'short', confirm: 'short' }
    expect(schema.safeParse(base).success).toBe(false)
    expect(schema.safeParse({ ...base, password: 'a-long-passphrase', confirm: 'different-phrase' }).success).toBe(false)
    expect(schema.safeParse({ ...base, password: 'a-long-passphrase', confirm: 'a-long-passphrase' }).success).toBe(true)
  })

  it('requires brands when not granting all brands', () => {
    const invitation = createInvitationSchema(th)
    expect(invitation.safeParse({ email: 'a@b.co', role_id: 'r', all_brands: false, brand_ids: [] }).success).toBe(false)
    expect(invitation.safeParse({ email: 'a@b.co', role_id: 'r', all_brands: true, brand_ids: [] }).success).toBe(true)
    const apiKey = createApiKeySchema(th)
    expect(apiKey.safeParse({ name: 'n8n', scopes: [], is_ai_agent: false, all_brands: true, brand_ids: [], expires: '90' }).success).toBe(false)
  })
})
