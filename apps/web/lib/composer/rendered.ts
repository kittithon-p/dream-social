import type { RenderedTarget, VersionMedia } from '@/lib/api/content-schemas'

/** Accounts that get the same post, so that it is read once and not once per account. */
export function groupRendered(targets: readonly RenderedTarget[]): RenderedTarget[][] {
  const groups = new Map<string, RenderedTarget[]>()
  for (const target of targets) {
    const key = JSON.stringify([target.caption, target.first_comment, target.link_url, target.media_ids, target.issues.map((issue) => issue.code)])
    groups.set(key, [...(groups.get(key) ?? []), target])
  }
  return [...groups.values()]
}

/** The pictures of one account: its own when it has any, else the shared ones. */
export function mediaOf(target: Pick<RenderedTarget, 'social_account_id'> | undefined, media: readonly VersionMedia[]): VersionMedia[] {
  const own = media.filter((item) => target && item.target_social_account_id === target.social_account_id)
  return own.length > 0 ? own : media.filter((item) => item.target_social_account_id === null)
}

/** Whether some accounts get other pictures than the rest. */
export function mediaDiffer(groups: readonly RenderedTarget[][]): boolean {
  return new Set(groups.map(([first]) => JSON.stringify(first?.media_ids))).size > 1
}
