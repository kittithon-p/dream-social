import type { RenderedTarget, VersionMedia } from '@/lib/api/content-schemas'

import { leavesLinkOut } from './render'

/** Accounts that get the same post, so that it is read once and not once per account. A picture may be described differently for an account. */
export function groupRendered(targets: readonly RenderedTarget[], media: readonly VersionMedia[]): RenderedTarget[][] {
  const groups = new Map<string, RenderedTarget[]>()
  for (const target of targets) {
    const key = JSON.stringify([target.caption, target.first_comment, target.link_url, linkLeftOut(target, media), picturesOf(target, media), sentSettings(target), target.issues.map((issue) => issue.code)])
    groups.set(key, [...(groups.get(key) ?? []), target])
  }
  return [...groups.values()]
}

/** The settings of the platform that decide what people see, by name. The link has a line of its own. */
export function sentSettings(target: Pick<RenderedTarget, 'options'>): [name: string, value: string][] {
  return Object.entries(target.options)
    .filter(([name, value]) => name !== 'cta_url' && value !== null && value !== '')
    .map(([name, value]): [string, string] => [name, typeof value === 'string' ? value : Array.isArray(value) ? value.join(', ') : JSON.stringify(value)])
    .sort(([a], [b]) => a.localeCompare(b, 'en'))
}

/** Whether the link of this version does not reach the account. */
export function linkLeftOut(target: RenderedTarget, media: readonly VersionMedia[]): boolean {
  return leavesLinkOut(target.provider, { caption: target.caption, link: target.link_url }, mediaOf(target, media).length > 0)
}

/** The pictures of one account: its own when it has any, else the shared ones. */
export function mediaOf(target: Pick<RenderedTarget, 'social_account_id'> | undefined, media: readonly VersionMedia[]): VersionMedia[] {
  const own = media.filter((item) => target && item.target_social_account_id === target.social_account_id)
  return own.length > 0 ? own : media.filter((item) => item.target_social_account_id === null)
}

const picturesOf = (target: RenderedTarget | undefined, media: readonly VersionMedia[]) => [target?.media_ids, mediaOf(target, media).map((item) => item.alt_text)]

/** Whether some accounts get other pictures, or other descriptions of them, than the rest. */
export function mediaDiffer(groups: readonly RenderedTarget[][], media: readonly VersionMedia[]): boolean {
  return new Set(groups.map(([first]) => JSON.stringify(picturesOf(first, media)))).size > 1
}
