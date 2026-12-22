import type { PostVersion } from '@/lib/api/content-schemas'

/** Word-level diff for approval review (what changed vs the previous version). */

export interface DiffPart {
  type: 'same' | 'added' | 'removed'
  text: string
}

const MAX_TOKENS = 1500

function tokenize(value: string): string[] {
  return value.split(/(\s+)/).filter((token) => token !== '')
}

function merge(parts: DiffPart[]): DiffPart[] {
  const out: DiffPart[] = []
  for (const part of parts) {
    const last = out[out.length - 1]
    if (last && last.type === part.type) last.text += part.text
    else out.push({ ...part })
  }
  return out
}

/** LCS diff of two texts by words (whitespace kept). Falls back to whole-text replace for huge inputs. */
export function diffText(before: string, after: string): DiffPart[] {
  if (before === after) return before ? [{ type: 'same', text: before }] : []
  const a = tokenize(before)
  const b = tokenize(after)
  if (a.length > MAX_TOKENS || b.length > MAX_TOKENS) {
    return [
      ...(before ? [{ type: 'removed' as const, text: before }] : []),
      ...(after ? [{ type: 'added' as const, text: after }] : []),
    ]
  }
  const rows = a.length + 1
  const cols = b.length + 1
  const table = new Uint16Array(rows * cols)
  for (let i = a.length - 1; i >= 0; i -= 1) {
    for (let j = b.length - 1; j >= 0; j -= 1) {
      table[i * cols + j] = a[i] === b[j] ? (table[(i + 1) * cols + j + 1] ?? 0) + 1 : Math.max(table[(i + 1) * cols + j] ?? 0, table[i * cols + j + 1] ?? 0)
    }
  }
  const parts: DiffPart[] = []
  let i = 0
  let j = 0
  while (i < a.length && j < b.length) {
    if (a[i] === b[j]) {
      parts.push({ type: 'same', text: a[i] ?? '' })
      i += 1
      j += 1
    } else if ((table[(i + 1) * cols + j] ?? 0) >= (table[i * cols + j + 1] ?? 0)) {
      parts.push({ type: 'removed', text: a[i] ?? '' })
      i += 1
    } else {
      parts.push({ type: 'added', text: b[j] ?? '' })
      j += 1
    }
  }
  while (i < a.length) parts.push({ type: 'removed', text: a[i++] ?? '' })
  while (j < b.length) parts.push({ type: 'added', text: b[j++] ?? '' })
  return merge(parts)
}

export type VersionField = 'caption' | 'first_comment' | 'link_url' | 'hashtags' | 'utm' | 'platform_overrides' | 'targets' | 'media'

function stable(value: unknown): string {
  if (Array.isArray(value)) return `[${value.map(stable).join(',')}]`
  if (value && typeof value === 'object') {
    return `{${Object.entries(value as Record<string, unknown>)
      .filter(([, v]) => v !== undefined && v !== '')
      .sort(([x], [y]) => x.localeCompare(y))
      .map(([k, v]) => `${k}:${stable(v)}`)
      .join(',')}}`
  }
  return JSON.stringify(value ?? null)
}

/** Fields that differ between two versions (targets/media compared by account/asset ids). */
export function changedFields(previous: PostVersion | null | undefined, current: PostVersion): VersionField[] {
  if (!previous) return []
  const out: VersionField[] = []
  if (previous.caption !== current.caption) out.push('caption')
  if (previous.first_comment !== current.first_comment) out.push('first_comment')
  if ((previous.link_url ?? '') !== (current.link_url ?? '')) out.push('link_url')
  if (stable(previous.hashtags) !== stable(current.hashtags)) out.push('hashtags')
  if (stable(previous.utm) !== stable(current.utm)) out.push('utm')
  if (stable(previous.platform_overrides) !== stable(current.platform_overrides)) out.push('platform_overrides')
  const targetKey = (v: PostVersion) => stable(v.targets.map((t) => `${t.social_account_id}:${t.content_format}`).sort())
  if (previous.targets.length > 0 && current.targets.length > 0 && targetKey(previous) !== targetKey(current)) out.push('targets')
  const mediaKey = (v: PostVersion) => stable(v.media.map((m) => `${m.media_asset_id}:${m.position}:${m.alt_text}`))
  if (mediaKey(previous) !== mediaKey(current)) out.push('media')
  return out
}

/** The version right before `versionId` in a post's version list (sorted by version_no). */
export function previousVersion(versions: readonly PostVersion[], versionId: string): PostVersion | null {
  const sorted = [...versions].sort((a, b) => a.version_no - b.version_no)
  const index = sorted.findIndex((version) => version.id === versionId)
  return index > 0 ? (sorted[index - 1] ?? null) : null
}
