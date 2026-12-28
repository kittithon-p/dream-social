import { countCaption, type CharCount } from './counting'

/** Composer rendering rules, mirroring internal/posts/compose (RenderTarget, BuildLink, NormalizeHashtags). */

export const UTM_KEYS = ['utm_source', 'utm_medium', 'utm_campaign', 'utm_content', 'utm_term'] as const
export type UtmKey = (typeof UTM_KEYS)[number]
export type Utm = Partial<Record<UtmKey, string>>

export interface OverrideText {
  caption?: string
  first_comment?: string
}

/** Providers whose API has no separate link field: the link is appended to the caption. */
export const LINK_INLINE_PROVIDERS = new Set(['x', 'threads', 'bluesky', 'mastodon', 'line_oa', 'linkedin', 'youtube', 'mock'])

/** Providers with a field for the link. Instagram and TikTok have neither, and a Facebook post with media takes none. */
const LINK_FIELD_PROVIDERS = new Set(['facebook', 'pinterest', 'google_business'])

/** Whether a link that was entered does not reach an account, so that nobody finds out only after publishing. */
export function leavesLinkOut(provider: string, text: { caption: string; link: string }, hasMedia: boolean): boolean {
  if (!text.link || text.caption.includes(text.link) || LINK_INLINE_PROVIDERS.has(provider)) return false
  return !LINK_FIELD_PROVIDERS.has(provider) || (provider === 'facebook' && hasMedia)
}

const HASHTAG_PATTERN = /#[\p{L}\p{M}\p{N}_]+/gu

/** NFC, LF line endings, trimmed. */
export function normalizeText(value: string): string {
  return value.replace(/\r\n?/g, '\n').normalize('NFC').trim()
}

/** Strips '#', inner spaces and case-insensitive duplicates, keeping order. */
export function normalizeHashtags(tags: readonly string[]): string[] {
  const out: string[] = []
  const seen = new Set<string>()
  for (const raw of tags) {
    const tag = raw.normalize('NFC').trim().replace(/^#+/, '').replace(/\s+/g, '')
    const key = tag.toLowerCase()
    if (!tag || seen.has(key)) continue
    seen.add(key)
    out.push(tag)
  }
  return out
}

/** Splits free text like "#sale, #newmenu coffee" into normalized hashtags. */
export function parseHashtagInput(value: string): string[] {
  return normalizeHashtags(value.split(/[\s,]+/))
}

export function extractHashtags(text: string): string[] {
  return Array.from(text.matchAll(HASHTAG_PATTERN), (match) => match[0])
}

export function isHttpUrl(value: string): boolean {
  try {
    const url = new URL(value)
    return (url.protocol === 'http:' || url.protocol === 'https:') && url.host !== ''
  } catch {
    return false
  }
}

/**
 * Appends UTM parameters for one provider. Nothing is added when utm is empty and there is no campaign UTM.
 * Defaults: utm_source = provider, utm_medium = social, utm_campaign = campaign value; `{provider}` is replaced.
 * Returns '' for an empty or invalid link.
 */
export function buildLink(rawUrl: string, utm: Utm, provider: string, campaignUtm = ''): string {
  if (!rawUrl || !isHttpUrl(rawUrl)) return ''
  const values: Partial<Record<UtmKey, string>> = {}
  for (const key of UTM_KEYS) {
    const value = (utm[key] ?? '').trim()
    if (value) values[key] = value.replaceAll('{provider}', provider)
  }
  if (Object.keys(values).length === 0 && !campaignUtm) return rawUrl
  values.utm_source ||= provider
  values.utm_medium ||= 'social'
  if (!values.utm_campaign && campaignUtm) values.utm_campaign = campaignUtm
  const url = new URL(rawUrl)
  for (const key of UTM_KEYS) {
    const value = values[key]
    if (value) url.searchParams.set(key, value)
  }
  url.searchParams.sort()
  return url.toString()
}

export interface RenderInput {
  caption: string
  firstComment: string
  linkUrl: string
  utm: Utm
  hashtags: readonly string[]
  overrides: Readonly<Record<string, OverrideText>>
  campaignUtm?: string
}

export interface RenderedText {
  caption: string
  firstComment: string
  linkUrl: string
  hashtagCount: number
  chars: CharCount
}

/** Final caption of one provider: override → hashtags not already present → link (inline providers). */
export function renderForProvider(input: RenderInput, provider: string, format: string): RenderedText {
  const override = input.overrides[provider]
  // Only spaces means "use the main text", as in compactOverrides: the preview must show what is sent.
  let caption = normalizeText(override?.caption?.trim() ? override.caption : input.caption)
  const firstComment = normalizeText(override?.first_comment?.trim() ? override.first_comment : input.firstComment)
  const present = new Set(extractHashtags(caption).map((tag) => tag.slice(1).toLowerCase()))
  const add = normalizeHashtags(input.hashtags)
    .filter((tag) => !present.has(tag.toLowerCase()))
    .map((tag) => `#${tag}`)
  if (add.length > 0) caption = caption ? `${caption}\n\n${add.join(' ')}` : add.join(' ')
  let linkUrl = buildLink(input.linkUrl.trim(), input.utm, provider, input.campaignUtm ?? '')
  if (linkUrl && LINK_INLINE_PROVIDERS.has(provider)) {
    // Written in the text already: it is not added a second time.
    if (caption.includes(input.linkUrl.trim())) linkUrl = input.linkUrl.trim()
    else caption = caption ? `${caption}\n${linkUrl}` : linkUrl
  }
  return {
    caption,
    firstComment,
    linkUrl,
    hashtagCount: extractHashtags(caption).length,
    chars: countCaption(provider, format, caption),
  }
}

/** Drops empty override fields so unchanged platforms send nothing. */
export function compactOverrides(overrides: Readonly<Record<string, OverrideText>>): Record<string, OverrideText> {
  const out: Record<string, OverrideText> = {}
  for (const [provider, value] of Object.entries(overrides)) {
    const entry: OverrideText = {}
    if (value.caption && value.caption.trim() !== '') entry.caption = value.caption
    if (value.first_comment && value.first_comment.trim() !== '') entry.first_comment = value.first_comment
    if (Object.keys(entry).length > 0) out[provider] = entry
  }
  return out
}

/** Inserts `insert` at the textarea selection, returning the new value and caret position. */
export function insertAt(value: string, insert: string, start: number, end: number = start): { value: string; caret: number } {
  const safeStart = Math.max(0, Math.min(start, value.length))
  const safeEnd = Math.max(safeStart, Math.min(end, value.length))
  return { value: value.slice(0, safeStart) + insert + value.slice(safeEnd), caret: safeStart + insert.length }
}
