import type { MediaFolder } from '@/lib/api/content-schemas'

/** Depth-first order with indentation; orphans (parent not returned) are shown at the root. */
export function flattenFolders(folders: readonly MediaFolder[]): { folder: MediaFolder; depth: number }[] {
  const ids = new Set(folders.map((folder) => folder.id))
  const out: { folder: MediaFolder; depth: number }[] = []
  const walk = (parent: string | null, depth: number) => {
    for (const folder of folders) {
      const key = folder.parent_id && ids.has(folder.parent_id) ? folder.parent_id : null
      if (key !== parent) continue
      out.push({ folder, depth })
      walk(folder.id, depth + 1)
    }
  }
  walk(null, 0)
  return out
}
