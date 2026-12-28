import { z } from 'zod'

import { CAMPAIGN_STATUSES, CONTENT_KINDS } from '@/lib/api/content-schemas'
import { isHttpUrl } from '@/lib/composer/render'
import { isBuddhistEraInput } from '@/lib/datetime'
import { format, type Dictionary } from '@/lib/i18n'

import { HEX_COLOR_PATTERN } from './schemas'

const DATE_PATTERN = /^\d{4}-\d{2}-\d{2}$/

/** Composer validation (mirrors internal/posts validation; the server stays authoritative). */
export const createComposerSchema = (dict: Dictionary) =>
  z.object({
    brandId: z.string().min(1, dict.composer.validation.brandRequired),
    title: z.string().max(200, format(dict.validation.maxLength, { max: 200 })),
    contentKind: z.enum(CONTENT_KINDS),
    caption: z.string().max(70000, format(dict.validation.maxLength, { max: 70000 })),
    linkUrl: z.string().refine((value) => value.trim() === '' || isHttpUrl(value.trim()), dict.composer.validation.linkInvalid),
    accountIds: z.array(z.string()).max(30, format(dict.validation.maxItems, { max: 30 })),
    media: z.array(z.object({ assetId: z.string(), altText: z.string().max(1000, format(dict.validation.maxLength, { max: 1000 })) })).max(35, format(dict.validation.maxItems, { max: 35 })),
    changeNote: z.string().max(500, format(dict.validation.maxLength, { max: 500 })),
  })

/** Fields that must be valid before submit/schedule (at least one account). */
export const createSubmitSchema = (dict: Dictionary) =>
  createComposerSchema(dict).extend({
    accountIds: z.array(z.string()).min(1, dict.composer.validation.accountsRequired).max(30, format(dict.validation.maxItems, { max: 30 })),
  })

type Composed = z.input<ReturnType<typeof createComposerSchema>> & { expiresAt: string }

/** What is wrong with a post, by field. Sending it on asks for more than saving a draft (`nothingToSend`: see sendsNothing). */
export function composerProblems(state: Composed, forSubmit: boolean, dict: Dictionary, nothingToSend: boolean): Record<string, string> {
  const errors: Record<string, string> = {}
  const parsed = (forSubmit ? createSubmitSchema(dict) : createComposerSchema(dict)).safeParse(state)
  if (!parsed.success) for (const issue of parsed.error.issues) errors[String(issue.path[0] ?? 'form')] ??= issue.message
  if (forSubmit && nothingToSend) errors.caption ??= dict.composer.validation.captionRequired
  if (isBuddhistEraInput(state.expiresAt)) errors.expires_at = dict.dates.buddhistYear
  return errors
}

/** The shown errors that a save has not answered: a draft may be saved without accounts, yet it cannot be sent without them. */
export function unansweredProblems(shown: Readonly<Record<string, string>>, state: Composed, dict: Dictionary, nothingToSend: boolean): Record<string, string> {
  return Object.fromEntries(Object.entries(composerProblems(state, true, dict, nothingToSend)).filter(([key]) => key in shown))
}

export const createCampaignSchema = (dict: Dictionary) =>
  z
    .object({
      brand_id: z.string().min(1, dict.validation.required),
      name: z.string().trim().min(1, dict.validation.required).max(120, format(dict.validation.maxLength, { max: 120 })),
      description: z.string().max(2000, format(dict.validation.maxLength, { max: 2000 })),
      color: z.string().regex(HEX_COLOR_PATTERN, dict.validation.color),
      status: z.enum(CAMPAIGN_STATUSES),
      starts_on: z
        .string()
        .refine((value) => value === '' || DATE_PATTERN.test(value), dict.campaigns.validation.date)
        .refine((value) => !isBuddhistEraInput(value), dict.dates.buddhistYear),
      ends_on: z
        .string()
        .refine((value) => value === '' || DATE_PATTERN.test(value), dict.campaigns.validation.date)
        .refine((value) => !isBuddhistEraInput(value), dict.dates.buddhistYear),
      utm_campaign: z
        .string()
        .trim()
        .max(100, format(dict.validation.maxLength, { max: 100 }))
        .regex(/^[A-Za-z0-9._{}-]*$/, dict.campaigns.validation.utm),
    })
    .refine((value) => !value.starts_on || !value.ends_on || value.ends_on >= value.starts_on, {
      path: ['ends_on'],
      message: dict.campaigns.validation.endBeforeStart,
    })

export type CampaignFormValues = z.input<ReturnType<typeof createCampaignSchema>>

export const createMockAccountSchema = (dict: Dictionary) =>
  z.object({
    brand_id: z.string().min(1, dict.validation.required),
    display_name: z.string().trim().min(1, dict.validation.required).max(200, format(dict.validation.maxLength, { max: 200 })),
    external_account_id: z.string().trim().regex(/^[A-Za-z0-9._:@-]{0,100}$/, dict.errors.fields.accountId),
  })

export type MockAccountFormValues = z.input<ReturnType<typeof createMockAccountSchema>>

export const createPauseSchema = (dict: Dictionary) =>
  z.object({
    scope: z.enum(['brand', 'account', 'content_kind']),
    brand_id: z.string(),
    social_account_id: z.string(),
    content_kind: z.string(),
    reason: z.string().trim().min(1, dict.validation.required).max(500, format(dict.validation.maxLength, { max: 500 })),
  })

export type PauseFormValues = z.input<ReturnType<typeof createPauseSchema>>

/** Settling an UNKNOWN target: published=true requires an https URL of the real post. */
export const createResolveSchema = (dict: Dictionary) =>
  z
    .object({ published: z.boolean(), external_url: z.string().trim() })
    .refine((value) => !value.published || /^https:\/\/[^\s]+$/.test(value.external_url), {
      path: ['external_url'],
      message: dict.postDetail.resolve.urlRequired,
    })

export const createDecisionCommentSchema = (dict: Dictionary, required: boolean) =>
  z.object({
    comment: required
      ? z.string().trim().min(1, dict.approvalsPage.commentRequired).max(4000, format(dict.validation.maxLength, { max: 4000 }))
      : z.string().max(4000, format(dict.validation.maxLength, { max: 4000 })),
  })
