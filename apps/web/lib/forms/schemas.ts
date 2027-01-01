import { z } from 'zod'

import type { BrandInput } from '@/lib/api/endpoints'
import type { Brand } from '@/lib/api/schemas'
import { DEFAULT_TIMEZONE, isValidTimeZone } from '@/lib/datetime'
import { isLocaleCode, type Dictionary } from '@/lib/i18n'
import { isLanguageTag } from '@/lib/i18n/language'
import { format } from '@/lib/i18n'

export const PASSWORD_MIN = 12
export const PASSWORD_MAX = 128
export const SLUG_PATTERN = /^[a-z0-9]+(-[a-z0-9]+)*$/
export const ROLE_KEY_PATTERN = /^[a-z0-9_]{2,40}$/
export const HEX_COLOR_PATTERN = /^#[0-9A-Fa-f]{6}$/
export const OTP_PATTERN = /^[0-9]{6}$/

/** Normalises a TOTP entry: strips spaces so “123 456” is accepted. */
export function normaliseOtp(value: string): string {
  return value.replace(/\s+/g, '')
}

/** Splits forbidden words entered one-per-line or comma-separated; trims and de-duplicates. */
export function parseWordList(value: string): string[] {
  const words = value
    .split(/[\n,]/)
    .map((word) => word.trim())
    .filter(Boolean)
  return Array.from(new Set(words))
}

export function slugify(value: string): string {
  return value
    .normalize('NFKD')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 60)
    .replace(/-+$/g, '')
}

function password(dict: Dictionary) {
  return z
    .string()
    .min(PASSWORD_MIN, format(dict.validation.passwordMin, { min: PASSWORD_MIN }))
    .max(PASSWORD_MAX, format(dict.validation.passwordMax, { max: PASSWORD_MAX }))
}

function email(dict: Dictionary) {
  return z.string().trim().min(1, dict.validation.required).pipe(z.email(dict.validation.email))
}

function requiredText(dict: Dictionary, max: number) {
  return z
    .string()
    .trim()
    .min(1, dict.validation.required)
    .max(max, format(dict.validation.maxLength, { max }))
}

function optionalText(dict: Dictionary, max: number) {
  return z.string().max(max, format(dict.validation.maxLength, { max }))
}

function timezone(dict: Dictionary) {
  return z.string().refine((value) => isValidTimeZone(value), dict.validation.timezone)
}

function otp(dict: Dictionary) {
  return z
    .string()
    .transform(normaliseOtp)
    .pipe(z.string().regex(OTP_PATTERN, dict.validation.otp))
}

function intInRange(dict: Dictionary, min: number, max: number) {
  return z
    .number({ error: dict.validation.number })
    .int(dict.validation.integer)
    .min(min, format(dict.validation.min, { min }))
    .max(max, format(dict.validation.max, { max }))
}

export const createLoginSchema = (dict: Dictionary) =>
  z.object({
    email: email(dict),
    password: z.string().min(1, dict.validation.required),
  })

export const createMfaCodeSchema = (dict: Dictionary) => z.object({ code: otp(dict) })
export const createRecoveryCodeSchema = (dict: Dictionary) =>
  z.object({ recovery_code: z.string().trim().min(1, dict.validation.required) })

export const createForgotSchema = (dict: Dictionary) => z.object({ email: email(dict) })

export const createResetSchema = (dict: Dictionary) =>
  z
    .object({ password: password(dict), confirm: z.string() })
    .refine((value) => value.password === value.confirm, { path: ['confirm'], message: dict.validation.passwordMismatch })

export const createRegisterSchema = (dict: Dictionary) => z.object({ email: email(dict) })

/** Second step, opened from the e-mail link. */
export const createVerifyRegistrationSchema = (dict: Dictionary) =>
  z
    .object({
      display_name: requiredText(dict, 120),
      workspace_name: requiredText(dict, 120),
      password: password(dict),
      confirm: z.string(),
    })
    .refine((value) => value.password === value.confirm, { path: ['confirm'], message: dict.validation.passwordMismatch })

export const createInviteNewUserSchema = (dict: Dictionary) =>
  z
    .object({ display_name: requiredText(dict, 120), password: password(dict), confirm: z.string() })
    .refine((value) => value.password === value.confirm, { path: ['confirm'], message: dict.validation.passwordMismatch })

export const createInviteExistingSchema = (dict: Dictionary) =>
  z.object({ password: z.string().min(1, dict.validation.required) })

export const createProfileSchema = (dict: Dictionary) =>
  z.object({
    display_name: requiredText(dict, 120),
    locale: z.string().refine(isLocaleCode, dict.validation.required),
    timezone: timezone(dict),
  })

export const createChangePasswordSchema = (dict: Dictionary) =>
  z
    .object({ current_password: z.string().min(1, dict.validation.required), new_password: password(dict), confirm: z.string() })
    .refine((value) => value.new_password === value.confirm, { path: ['confirm'], message: dict.validation.passwordMismatch })

export const createOtpSchema = (dict: Dictionary) => z.object({ code: otp(dict) })

export const createDisableTotpSchema = (dict: Dictionary, requirePassword: boolean) =>
  z.object({
    password: requirePassword ? z.string().min(1, dict.validation.required) : z.string(),
    code: otp(dict),
  })

export const createWorkspaceSchema = (dict: Dictionary) =>
  z.object({
    name: requiredText(dict, 120),
    slug: z.string().trim().max(60, format(dict.validation.maxLength, { max: 60 })).refine((value) => value === '' || SLUG_PATTERN.test(value), dict.validation.slug),
    timezone: timezone(dict),
  })

export const createWorkspaceSettingsSchema = (dict: Dictionary) =>
  z.object({
    name: requiredText(dict, 120),
    timezone: timezone(dict),
    locale: z.string().refine(isLocaleCode, dict.validation.required),
    currency: z.string().trim().toUpperCase().regex(/^[A-Z]{3}$/, dict.validation.currency),
  })

/** Brand form, mirroring BrandInput and the backend validation in internal/workspace/brands.go. */
export const createBrandSchema = (dict: Dictionary) =>
  z
    .object({
      name: requiredText(dict, 120),
      // Empty is fine: the server makes one, also for names written in scripts a slug cannot hold.
      slug: z.string().trim().max(60, format(dict.validation.maxLength, { max: 60 })).refine((value) => value === '' || SLUG_PATTERN.test(value), dict.validation.slug),
      color: z.string().regex(HEX_COLOR_PATTERN, dict.validation.color),
      description: optionalText(dict, 2000),
      timezone: timezone(dict),
      default_language: z.string().trim().refine(isLanguageTag, dict.contentLanguage.invalid),
      status: z.enum(['active', 'archived']),
      guidelines: optionalText(dict, 20000),
      ai_settings: z.object({
        system_prompt: optionalText(dict, 8000),
        tone_of_voice: optionalText(dict, 8000),
        target_audience: optionalText(dict, 8000),
        forbidden_words: z
          .string()
          .refine((value) => parseWordList(value).length <= 500, format(dict.validation.maxItems, { max: 500 })),
        hashtag_rules: optionalText(dict, 8000),
        cta_rules: optionalText(dict, 8000),
        logo_rules: optionalText(dict, 8000),
        content_guidelines: optionalText(dict, 8000),
        model: optionalText(dict, 100),
        monthly_budget_usd: z
          .number({ error: dict.validation.number })
          .min(0, format(dict.validation.min, { min: 0 }))
          .max(10_000_000, format(dict.validation.max, { max: '10,000,000' })),
      }),
      publishing_rules: z.object({
        min_interval_minutes: intInRange(dict, 0, 10080),
        daily_post_limit: intInRange(dict, 0, 1000),
        reels_min_lead_minutes: intInRange(dict, 0, 10080),
        duplicate_check: z.boolean(),
        block_expired_content: z.boolean(),
      }),
      approval_policy: z.object({
        mode: z.enum(['manual', 'automatic', 'risk_based']),
        levels: intInRange(dict, 0, 5),
        allow_ai_self_approval: z.literal(false),
        require_different_approver: z.boolean(),
        via_api_key: z.enum(['approve', 'wait']),
      }),
    })
    .superRefine((value, ctx) => {
      if (value.approval_policy.mode !== 'automatic' && value.approval_policy.levels < 1) {
        ctx.addIssue({ code: 'custom', path: ['approval_policy', 'levels'], message: format(dict.validation.min, { min: 1 }) })
      }
    })

export type BrandFormValues = z.input<ReturnType<typeof createBrandSchema>>
export type BrandFormOutput = z.output<ReturnType<typeof createBrandSchema>>

/** Every field path in the brand form, used to map 422 `details` keys onto inputs. */
export const BRAND_FORM_FIELDS = [
  'name',
  'slug',
  'color',
  'description',
  'timezone',
  'default_language',
  'status',
  'guidelines',
  'ai_settings.system_prompt',
  'ai_settings.tone_of_voice',
  'ai_settings.target_audience',
  'ai_settings.forbidden_words',
  'ai_settings.hashtag_rules',
  'ai_settings.cta_rules',
  'ai_settings.logo_rules',
  'ai_settings.content_guidelines',
  'ai_settings.model',
  'ai_settings.monthly_budget_usd',
  'publishing_rules.min_interval_minutes',
  'publishing_rules.daily_post_limit',
  'publishing_rules.reels_min_lead_minutes',
  'publishing_rules.duplicate_check',
  'publishing_rules.block_expired_content',
  'approval_policy.mode',
  'approval_policy.levels',
  'approval_policy.allow_ai_self_approval',
  'approval_policy.require_different_approver',
  'approval_policy.via_api_key',
] as const

/** Defaults for a new brand (match the backend defaults); language follows the person creating it. */
export function defaultBrandValues(timezoneValue: string = DEFAULT_TIMEZONE, language = 'en'): BrandFormValues {
  return {
    name: '',
    slug: '',
    color: '#354FCC',
    description: '',
    timezone: timezoneValue,
    default_language: language,
    status: 'active',
    guidelines: '',
    ai_settings: {
      system_prompt: '',
      tone_of_voice: '',
      target_audience: '',
      forbidden_words: '',
      hashtag_rules: '',
      cta_rules: '',
      logo_rules: '',
      content_guidelines: '',
      model: '',
      monthly_budget_usd: 0,
    },
    publishing_rules: {
      min_interval_minutes: 120,
      daily_post_limit: 0,
      reels_min_lead_minutes: 45,
      duplicate_check: true,
      block_expired_content: true,
    },
    approval_policy: {
      mode: 'manual',
      levels: 1,
      allow_ai_self_approval: false,
      require_different_approver: false,
      via_api_key: 'approve',
    },
  }
}

export function brandToFormValues(brand: Brand): BrandFormValues {
  return {
    name: brand.name,
    slug: brand.slug,
    color: HEX_COLOR_PATTERN.test(brand.color) ? brand.color.toUpperCase() : '#354FCC',
    description: brand.description,
    timezone: brand.timezone,
    default_language: brand.default_language,
    status: brand.status,
    guidelines: brand.guidelines,
    ai_settings: {
      system_prompt: brand.ai_settings.system_prompt,
      tone_of_voice: brand.ai_settings.tone_of_voice,
      target_audience: brand.ai_settings.target_audience,
      forbidden_words: brand.ai_settings.forbidden_words.join('\n'),
      hashtag_rules: brand.ai_settings.hashtag_rules,
      cta_rules: brand.ai_settings.cta_rules,
      logo_rules: brand.ai_settings.logo_rules,
      content_guidelines: brand.ai_settings.content_guidelines,
      model: brand.ai_settings.model,
      monthly_budget_usd: brand.ai_settings.monthly_budget_usd,
    },
    publishing_rules: { ...brand.publishing_rules },
    approval_policy: {
      mode: brand.approval_policy.mode,
      levels: brand.approval_policy.levels,
      allow_ai_self_approval: false,
      require_different_approver: brand.approval_policy.require_different_approver,
      via_api_key: brand.approval_policy.via_api_key,
    },
  }
}

/** Converts validated form output to the API body. `status` is only sent when editing. */
export function brandFormToInput(values: BrandFormOutput, mode: 'create' | 'edit'): BrandInput {
  const body: BrandInput = {
    name: values.name,
    slug: values.slug,
    color: values.color.toUpperCase(),
    description: values.description,
    timezone: values.timezone,
    default_language: values.default_language,
    guidelines: values.guidelines,
    ai_settings: { ...values.ai_settings, forbidden_words: parseWordList(values.ai_settings.forbidden_words) },
    publishing_rules: values.publishing_rules,
    approval_policy: values.approval_policy,
  }
  if (mode === 'edit') body.status = values.status
  return body
}

export const createWebsiteSchema = (dict: Dictionary) =>
  z.object({
    name: requiredText(dict, 120),
    url: z
      .string()
      .trim()
      .min(1, dict.validation.required)
      .refine((value) => {
        try {
          const url = new URL(value)
          return url.protocol === 'http:' || url.protocol === 'https:'
        } catch {
          return false
        }
      }, dict.validation.url),
    cms_type: z.enum(['none', 'ghost', 'wordpress', 'custom', 'rss']),
  })

export const createRoleSchema = (dict: Dictionary, mode: 'create' | 'edit') =>
  z.object({
    key: mode === 'create' ? z.string().trim().regex(ROLE_KEY_PATTERN, dict.validation.roleKey) : z.string(),
    name: requiredText(dict, 80),
    description: optionalText(dict, 500),
    permissions: z.array(z.string()),
  })

export const createInvitationSchema = (dict: Dictionary) =>
  z
    .object({
      email: email(dict),
      role_id: z.string().min(1, dict.validation.required),
      all_brands: z.boolean(),
      brand_ids: z.array(z.string()),
    })
    .refine((value) => value.all_brands || value.brand_ids.length > 0, { path: ['brand_ids'], message: dict.validation.minOneBrand })

export const EXPIRY_OPTIONS = ['30', '90', '180', '365', 'never'] as const

export const createApiKeySchema = (dict: Dictionary) =>
  z
    .object({
      name: requiredText(dict, 80),
      scopes: z.array(z.string()).min(1, dict.validation.minOneScope),
      is_ai_agent: z.boolean(),
      all_brands: z.boolean(),
      brand_ids: z.array(z.string()),
      expires: z.enum(EXPIRY_OPTIONS),
    })
    .refine((value) => value.all_brands || value.brand_ids.length > 0, { path: ['brand_ids'], message: dict.validation.minOneBrand })
