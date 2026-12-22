import type { AppLocale } from '@/lib/i18n'
import type { CapabilityMatrix, ContentKind, SocialAccount } from '@/lib/api/content-schemas'

/** Capability gating helpers (mirror social.CapabilityKey / FormatCapability and compose.checkCap). */

export const PROVIDERS = [
  'facebook',
  'instagram',
  'threads',
  'x',
  'tiktok',
  'youtube',
  'linkedin',
  'pinterest',
  'line_oa',
  'google_business',
  'bluesky',
  'mastodon',
] as const

export const PROVIDER_LABELS: Record<string, string> = {
  facebook: 'Facebook',
  instagram: 'Instagram',
  threads: 'Threads',
  x: 'X',
  tiktok: 'TikTok',
  youtube: 'YouTube',
  youtube_shorts: 'YouTube Shorts',
  linkedin: 'LinkedIn',
  pinterest: 'Pinterest',
  line_oa: 'LINE OA',
  google_business: 'Google Business',
  bluesky: 'Bluesky',
  mastodon: 'Mastodon',
  mock: 'Mock (dev)',
}

/** Providers whose API has no separate link field (link appended to the caption). */
export const LINK_INLINE_PROVIDERS_SET = new Set(['x', 'threads', 'bluesky', 'mastodon', 'line_oa', 'mock'])

export function providerLabel(provider: string): string {
  return PROVIDER_LABELS[provider] ?? provider
}

/** Target format the API derives from a content kind (posts.defaultFormat), with YouTube reels sent as Shorts. */
export function formatFor(provider: string, kind: ContentKind | string): string {
  switch (kind) {
    case 'reel':
      return provider === 'youtube' ? 'short' : 'reel'
    case 'story':
      return 'story'
    case 'carousel':
      return 'carousel'
    case 'video':
      return 'video'
    case 'text':
      return 'text'
    default:
      return 'feed'
  }
}

export function capabilityKey(provider: string, format: string): string {
  return provider === 'youtube' && format === 'short' ? 'youtube_shorts' : provider
}

/** Capability a format needs given the attached media kinds. */
export function formatCapability(format: string, mediaKinds: readonly string[]): string {
  switch (format) {
    case 'reel':
    case 'short':
      return 'reels_short'
    case 'story':
      return 'stories'
    case 'carousel':
      return 'carousel'
    case 'video':
      return 'video'
    case 'text':
    case 'broadcast':
      if (mediaKinds.length === 0) return 'text'
  }
  if (mediaKinds.includes('video')) return 'video'
  if (mediaKinds.length > 1) return 'carousel'
  if (mediaKinds.length === 1) return 'image'
  return 'text'
}

export type GateLevel = 'ok' | 'warning' | 'blocked'

export interface Gate {
  level: GateLevel
  capability: string
  /** Thai reason from the matrix (empty when supported). */
  reason: string
}

export const UNSUPPORTED_REASON_TH = 'ยังไม่รองรับรูปแบบนี้บนแพลตฟอร์มนี้'
const UNSUPPORTED_REASON_EN = 'Not supported for this format on this platform'
const THAI = /[\u0e00-\u0e7f]/

/** The matrix explains itself in Thai; English falls back to its note, then to a generic sentence. */
export function capabilityReason(entry: { reason_th: string; note?: string }, locale: AppLocale, fallback: string): string {
  if (locale === 'th') return entry.reason_th || fallback
  return entry.note && !THAI.test(entry.note) ? entry.note : fallback
}

/** Looks up one capability: supported → ok, partial → warning, not_supported/unverified/missing → blocked. */
export function capabilityGate(matrix: CapabilityMatrix | null | undefined, provider: string, capability: string, format = 'feed', locale: AppLocale = 'th'): Gate {
  const unsupported = locale === 'th' ? UNSUPPORTED_REASON_TH : UNSUPPORTED_REASON_EN
  if (provider === 'mock') return { level: 'ok', capability, reason: '' }
  const platform = matrix?.platforms[capabilityKey(provider, format)]
  const entry = platform?.capabilities[capability]
  if (!entry) return { level: 'blocked', capability, reason: unsupported }
  if (entry.status === 'supported') return { level: 'ok', capability, reason: '' }
  if (entry.status === 'partial') return { level: 'warning', capability, reason: capabilityReason(entry, locale, locale === 'th' ? '' : 'Partly supported on this platform') }
  return { level: 'blocked', capability, reason: capabilityReason(entry, locale, unsupported) }
}

export interface AccountGateInput {
  matrix: CapabilityMatrix | null | undefined
  kind: ContentKind | string
  mediaKinds: readonly string[]
  hasFirstComment: boolean
  locale?: AppLocale
}

const ACCOUNT_STATUS_REASONS_TH: Record<string, string> = {
  needs_reconnect: 'บัญชีนี้ต้องเชื่อมต่อใหม่ก่อนเผยแพร่',
  disabled: 'บัญชีนี้ถูกปิดใช้งาน',
}

const ACCOUNT_STATUS_REASONS_EN: Record<string, string> = {
  needs_reconnect: 'Reconnect this account before publishing',
  disabled: 'This account is disabled',
}

const PROVIDER_UNAVAILABLE_REASON_EN = 'The platform app is not set up on this server, so it cannot publish'

export const PROVIDER_UNAVAILABLE_REASON_TH = 'ยังไม่ได้ตั้งค่า App ของแพลตฟอร์มนี้บนเซิร์ฟเวอร์ จึงเผยแพร่ไม่ได้'

/**
 * Decides whether an account can be picked for the current content. The worst gate wins; account health and
 * server-side provider availability block, partial capabilities warn with the matrix's Thai reason.
 */
export function accountGate(account: Pick<SocialAccount, 'provider' | 'status' | 'provider_available'>, input: AccountGateInput): Gate {
  const locale = input.locale ?? 'th'
  const statusReason = (locale === 'th' ? ACCOUNT_STATUS_REASONS_TH : ACCOUNT_STATUS_REASONS_EN)[account.status]
  if (statusReason && account.status === 'disabled') return { level: 'blocked', capability: '', reason: statusReason }
  if (!account.provider_available && account.provider !== 'mock') {
    return { level: 'blocked', capability: '', reason: locale === 'th' ? PROVIDER_UNAVAILABLE_REASON_TH : PROVIDER_UNAVAILABLE_REASON_EN }
  }
  const format = formatFor(account.provider, input.kind)
  const gates = [capabilityGate(input.matrix, account.provider, formatCapability(format, input.mediaKinds), format, locale)]
  if (input.hasFirstComment) gates.push(capabilityGate(input.matrix, account.provider, 'first_comment', format, locale))
  const blocked = gates.find((gate) => gate.level === 'blocked')
  if (blocked) return blocked
  if (statusReason) return { level: 'warning', capability: '', reason: statusReason }
  return gates.find((gate) => gate.level === 'warning') ?? { level: 'ok', capability: gates[0]?.capability ?? '', reason: '' }
}

export interface ProviderGroup<T> {
  provider: string
  accounts: T[]
}

/** Groups accounts by provider in the canonical platform order (mock last). */
export function groupByProvider<T extends { provider: string; display_name: string }>(accounts: readonly T[]): ProviderGroup<T>[] {
  const order = [...PROVIDERS, 'mock'] as string[]
  const groups = new Map<string, T[]>()
  for (const account of accounts) {
    const listForProvider = groups.get(account.provider) ?? []
    listForProvider.push(account)
    groups.set(account.provider, listForProvider)
  }
  const rank = (provider: string) => {
    const index = order.indexOf(provider)
    return index === -1 ? order.length : index
  }
  return Array.from(groups.entries())
    .sort(([a], [b]) => rank(a) - rank(b) || a.localeCompare(b))
    .map(([provider, items]) => ({ provider, accounts: items.sort((a, b) => a.display_name.localeCompare(b.display_name)) }))
}

/** A real provider can be connected only when the API reports its adapter as registered (configured). */
export function canConnectProvider(provider: string, registeredProviders: readonly string[]): boolean {
  return provider !== 'mock' && registeredProviders.includes(provider)
}
