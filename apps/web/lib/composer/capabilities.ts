import type { Dictionary } from '@/lib/i18n'
import { codeText } from '@/lib/i18n/server-text'
import type { CapabilityMatrix, ContentKind, SocialAccount } from '@/lib/api/content-schemas'

/** Capability gating helpers (mirror social.CapabilityKey / FormatCapability and compose.checkCap). */

export const PROVIDERS = [
  'facebook',
  'instagram',
  'buffer_ig',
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
  mock: 'Mock',
}

/** The platform's name. The ones that are more than a brand name are written in the dictionary. */
export function providerLabel(provider: string, dict: Dictionary): string {
  return (dict.providerNames as Record<string, string>)[provider] ?? PROVIDER_LABELS[provider] ?? provider
}

/** The network whose rules a post follows (mirrors social.Network): an Instagram channel reached through Buffer is Instagram. */
export function networkOf(provider: string): string {
  return provider === 'buffer_ig' ? 'instagram' : provider
}

type NetworkAccount = { id: string; provider: string; display_name: string; username: string | null; external_account_id: string; network_account_id: string | null }

const bare = (username: string | null) => (username ?? '').replace(/^@/, '').toLowerCase()

/**
 * The channels among the chosen accounts whose Instagram account is also chosen directly, so that the post would
 * appear twice: the same id at Instagram, or the same username.
 */
export function sameAccountTwice(accounts: readonly NetworkAccount[], selected: readonly string[]): string[] {
  const chosen = accounts.filter((account) => selected.includes(account.id))
  const direct = chosen.filter((account) => account.provider === networkOf(account.provider))
  return chosen
    .filter(
      (relayed) =>
        relayed.provider !== networkOf(relayed.provider) &&
        direct.some(
          (own) =>
            own.provider === networkOf(relayed.provider) &&
            ((relayed.network_account_id !== null && relayed.network_account_id === own.external_account_id) ||
              (bare(relayed.username) !== '' && bare(relayed.username) === bare(own.username))),
        ),
    )
    .map((account) => account.display_name)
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

type Gates = Dictionary['gates']

/** The dictionary's explanation of a platform's limit, when it has one. */
export function capabilityReason(platform: string, capability: string, dict: Dictionary): string | null {
  return codeText(dict.capabilityReasons, `${platform}.${capability}`, {}, dict)
}

/** Looks up one capability: supported → ok, partial → warning, not_supported/unverified/missing → blocked. */
export function capabilityGate(matrix: CapabilityMatrix | null | undefined, provider: string, capability: string, format: string, dict: Dictionary): Gate {
  const unsupported = dict.gates.unsupported
  if (provider === 'mock') return { level: 'ok', capability, reason: '' }
  const key = capabilityKey(provider, format)
  const platform = matrix?.platforms[key]
  const entry = platform?.capabilities[capability]
  if (!entry) return { level: 'blocked', capability, reason: unsupported }
  if (entry.status === 'supported') return { level: 'ok', capability, reason: '' }
  if (entry.status === 'partial') return { level: 'warning', capability, reason: capabilityReason(key, capability, dict) ?? dict.gates.partial }
  return { level: 'blocked', capability, reason: capabilityReason(key, capability, dict) ?? unsupported }
}

export interface AccountGateInput {
  matrix: CapabilityMatrix | null | undefined
  kind: ContentKind | string
  mediaKinds: readonly string[]
  hasFirstComment: boolean
  dict: Dictionary
}

const statusReasonFor = (status: string, gates: Gates) => (status === 'needs_reconnect' ? gates.needsReconnect : status === 'disabled' ? gates.disabled : undefined)

/**
 * Decides whether an account can be picked for the current content. The worst gate wins; account health and
 * server-side provider availability block, partial capabilities warn with the matrix's Thai reason.
 */
export function accountGate(account: Pick<SocialAccount, 'provider' | 'status' | 'provider_available'>, input: AccountGateInput): Gate {
  const statusReason = statusReasonFor(account.status, input.dict.gates)
  if (statusReason && account.status === 'disabled') return { level: 'blocked', capability: '', reason: statusReason }
  if (!account.provider_available && account.provider !== 'mock') {
    return { level: 'blocked', capability: '', reason: input.dict.gates.providerUnavailable }
  }
  const format = formatFor(account.provider, input.kind)
  const gates = [capabilityGate(input.matrix, account.provider, formatCapability(format, input.mediaKinds), format, input.dict)]
  if (input.hasFirstComment) gates.push(capabilityGate(input.matrix, account.provider, 'first_comment', format, input.dict))
  const blocked = gates.find((gate) => gate.level === 'blocked')
  if (blocked) return blocked
  if (statusReason) return { level: 'warning', capability: '', reason: statusReason }
  return gates.find((gate) => gate.level === 'warning') ?? { level: 'ok', capability: gates[0]?.capability ?? '', reason: '' }
}

/** LINE messages have no comments at all, so this one is known even when the matrix could not be read. */
const NEVER_COMMENTS = ['line_oa', 'buffer_ig']

/** The chosen platforms that cannot take a first comment. */
export function withoutFirstComment(matrix: CapabilityMatrix | null | undefined, providers: readonly string[], kind: ContentKind | string, dict: Dictionary): string[] {
  if (!matrix) return providers.filter((provider) => NEVER_COMMENTS.includes(provider))
  return providers.filter((provider) => capabilityGate(matrix, provider, 'first_comment', formatFor(provider, kind), dict).level === 'blocked')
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
