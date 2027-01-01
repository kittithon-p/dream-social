import { networkOf } from '@/lib/composer/capabilities'

/** Platforms that need no app registered by anybody: the person's own account details are enough. */
export const NO_APP_PROVIDERS = ['bluesky', 'mastodon', 'line_oa', 'buffer_ig'] as const

/** The app a platform connects through: Facebook and Instagram share one from Meta. */
export function familyOf(provider: string): string {
  if (provider === 'facebook' || provider === 'instagram') return 'meta'
  if (provider === 'youtube_shorts') return 'youtube'
  return provider
}

/** Platforms in the order shown: those ready without an app first, the rest by name. */
export function orderForConnecting(providers: readonly string[]): string[] {
  const direct = (provider: string) => (NO_APP_PROVIDERS as readonly string[]).includes(provider)
  // Shorts are a format of the same YouTube account, not a second thing to connect.
  const unique = providers.filter((provider) => provider !== 'mock' && provider !== 'youtube_shorts')
  return [...unique.filter(direct).sort(), ...unique.filter((provider) => !direct(provider)).sort()]
}

/** The channels the app reaches itself, apart from those it reaches through another service. */
export function splitRelayed(providers: readonly string[]): { direct: string[]; relayed: string[] } {
  return { direct: providers.filter((provider) => networkOf(provider) === provider), relayed: providers.filter((provider) => networkOf(provider) !== provider) }
}

/** Accounts gathered by platform, in the order the platforms first appear. */
export function groupAccounts<T extends { provider: string }>(accounts: readonly T[]): { provider: string; accounts: T[] }[] {
  const groups = new Map<string, T[]>()
  for (const account of accounts) groups.set(account.provider, [...(groups.get(account.provider) ?? []), account])
  return [...groups].map(([provider, list]) => ({ provider, accounts: list }))
}
