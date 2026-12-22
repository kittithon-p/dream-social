'use client'

import { Hash } from 'lucide-react'

import { useApp } from '@/components/app/app-context'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { useHashtagSets } from '@/lib/api/hashtag-sets'
import { extractHashtags, normalizeHashtags } from '@/lib/composer/render'

/** One button per saved set of the brand. Hashtags already in the list or in the caption are not added again. */
export function HashtagSetsPicker({ brandId, caption, value, onChange, disabled = false }: { brandId: string; caption: string; value: string[]; onChange: (tags: string[]) => void; disabled?: boolean }) {
  const { dict, t } = useI18n()
  const { workspaceId, can } = useApp()
  const sets = useHashtagSets(workspaceId, brandId, can('brands.read'))
  if (!sets.data?.length) return null
  const insert = (tags: string[]) => {
    const written = new Set(normalizeHashtags(extractHashtags(caption)).map((tag) => tag.toLowerCase()))
    onChange(normalizeHashtags([...value, ...tags.filter((tag) => !written.has(tag.toLowerCase()))]))
  }
  return (
    <div className="flex flex-wrap items-center gap-2" role="group" aria-label={dict.hashtagSets.title}>
      {sets.data.map((set) => (
        <Button key={set.id} type="button" variant="outline" size="sm" disabled={disabled} aria-label={t(dict.hashtagSets.insert, { name: set.name })} onClick={() => insert(set.tags)}>
          <Hash aria-hidden />
          <bdi>{set.name}</bdi>
        </Button>
      ))}
    </div>
  )
}
