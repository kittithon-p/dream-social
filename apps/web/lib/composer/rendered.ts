import type { RenderedTarget } from '@/lib/api/content-schemas'

/** Accounts that get the same post, so that it is read once and not once per account. */
export function groupRendered(targets: readonly RenderedTarget[]): RenderedTarget[][] {
  const groups = new Map<string, RenderedTarget[]>()
  for (const target of targets) {
    const key = JSON.stringify([target.caption, target.first_comment, target.link_url, target.media_ids, target.issues.map((issue) => issue.code)])
    groups.set(key, [...(groups.get(key) ?? []), target])
  }
  return [...groups.values()]
}

/** Whether some accounts get other pictures than the rest. */
export function mediaDiffer(groups: readonly RenderedTarget[][]): boolean {
  return new Set(groups.map(([first]) => JSON.stringify(first?.media_ids))).size > 1
}
