import type { Dictionary } from '@/lib/i18n'
import { ALL_BRANDS, type BrandSelection } from '@/lib/stores/workspace-store'

/** The API builds platform authorize URLs; only absolute https destinations are followed. */
export function isSafeAuthorizeUrl(value: string): boolean {
  try {
    return new URL(value).protocol === 'https:'
  } catch {
    return false
  }
}

export type DirectProvider = 'line_oa' | 'bluesky' | 'mastodon' | 'buffer_ig'
export type DirectField = 'channel_id' | 'channel_secret' | 'server' | 'handle' | 'app_password' | 'instance' | 'api_key'

export const DIRECT_CONNECT_FIELDS: Record<DirectProvider, readonly { name: DirectField; required: boolean; secret?: boolean; placeholder?: string }[]> = {
  line_oa: [
    { name: 'channel_id', required: true },
    { name: 'channel_secret', required: true, secret: true },
  ],
  bluesky: [
    { name: 'handle', required: true, placeholder: 'name.bsky.social' },
    { name: 'app_password', required: true, secret: true },
    { name: 'server', required: false, placeholder: 'https://bsky.social' },
  ],
  mastodon: [{ name: 'instance', required: true, placeholder: 'mastodon.social' }],
  buffer_ig: [{ name: 'api_key', required: true, secret: true }],
}

export function isDirectProvider(provider: string): provider is DirectProvider {
  return Object.hasOwn(DIRECT_CONNECT_FIELDS, provider)
}

export function missingFields(provider: DirectProvider, values: Record<string, string>): DirectField[] {
  return DIRECT_CONNECT_FIELDS[provider].filter((field) => field.required && !values[field.name]?.trim()).map((field) => field.name)
}

/** Why a channel that is listed cannot be chosen, or null when it can. */
export function unavailableText(candidate: { unavailable_reason: string }, dict: Dictionary): string | null {
  const reason = candidate.unavailable_reason
  return reason ? ((dict.errors.codes as Record<string, string>)[reason] ?? reason) : null
}

/** What the person said about a page that may be one connected earlier. */
export type SameAnswer = 'same' | 'separate'

/** The most accounts the API connects in one request. */
export const MAX_CONNECT = 50

/** One chosen page as the finish request takes it, or null while its brand or the question about it is still open. */
export function finishEntry(
  candidate: { external_account_id: string; possibly_same_as: { account_id: string } | null },
  brandId: string | null,
  answer: SameAnswer | undefined,
) {
  if (brandId === null) return null
  const entry = { external_account_id: candidate.external_account_id, brand_id: brandId }
  if (!candidate.possibly_same_as) return entry
  if (answer === 'same') return { ...entry, replaces_account_id: candidate.possibly_same_as.account_id }
  return answer === 'separate' ? { ...entry, separate: true } : null
}

/** The accounts that took the place of earlier ones and came back on "validate only". */
export function backOnValidateOnly<T extends { id: string; publish_mode: string }>(accounts: readonly T[], entries: readonly (object | null)[]): T[] {
  const replaced = new Set(entries.map((entry) => (entry && 'replaces_account_id' in entry ? entry.replaces_account_id : undefined)).filter(Boolean))
  return accounts.filter((account) => replaced.has(account.id) && account.publish_mode === 'validate_only')
}

/** An account that is connected again: its brand, and the name that tells which login is needed. */
export type Reconnect = { brandId: string; name: string }

/** What a reconnect of this account starts with, or null when there is nothing to offer. */
export function reconnectOf(
  account: { provider: string; status: string; brand_id: string; display_name: string; username?: string | null; app?: { retired?: boolean } | null },
  brands: readonly { id: string; status: string }[],
): Reconnect | null {
  const due = account.status === 'needs_reconnect' || account.status === 'error' || Boolean(account.app?.retired)
  // The API refuses a connection for an archived brand.
  const open = brands.some((brand) => brand.id === account.brand_id && brand.status === 'active')
  if (!due || !open || account.provider === 'mock') return null
  return { brandId: account.brand_id, name: account.username ? atHandle(account.username) : account.display_name }
}

/** Every request that starts or makes a connection. */
export const CONNECT_MUTATION = ['social-connect'] as const

/** The brand filter to switch to so that a new account is seen in the list, or null when the list shows it already. */
export function brandToShow(selected: BrandSelection, connected: readonly string[]): BrandSelection | null {
  const [first] = connected
  if (selected === ALL_BRANDS || first === undefined || connected.includes(selected)) return null
  return connected.every((brand) => brand === first) ? first : ALL_BRANDS
}

/** A username as it is shown: one @, also when the platform stores it with its own. */
export function atHandle(username: string): string {
  return `@${username.replace(/^@+/, '')}`
}
