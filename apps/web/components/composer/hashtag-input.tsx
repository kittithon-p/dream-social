'use client'

import { X } from 'lucide-react'
import { useId, useState } from 'react'

import { useI18n } from '@/components/providers/i18n-provider'
import { Input } from '@/components/ui/input'
import { useUnsaved } from '@/lib/hooks/use-unsaved'
import { normalizeHashtags, parseHashtagInput } from '@/lib/composer/render'

/** Chip input for hashtags: Enter/comma adds, Backspace on empty removes the last tag. */
export function HashtagInput({ value, onChange, disabled = false }: { value: string[]; onChange: (tags: string[]) => void; disabled?: boolean }) {
  const { dict, t } = useI18n()
  const [draft, setDraft] = useState('')
  const id = useId()
  useUnsaved(draft.trim() !== '')
  const commit = () => {
    const tags = parseHashtagInput(draft)
    if (tags.length > 0) onChange(normalizeHashtags([...value, ...tags]))
    setDraft('')
  }
  return (
    <div className="grid gap-1.5">
      <label htmlFor={id} className="text-sm font-medium">
        {dict.composer.hashtags} <span className="tabular font-normal text-muted-foreground">({t(dict.composer.hashtagCount, { count: value.length })})</span>
      </label>
      <div className="flex flex-wrap items-center gap-1.5 rounded-md border border-input px-2 py-1.5 focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50">
        {value.map((tag) => (
          <span key={tag} className="inline-flex items-center gap-1 rounded-full bg-accent px-2 py-0.5 text-xs text-accent-foreground">
            #{tag}
            <button
              type="button"
              disabled={disabled}
              onClick={() => onChange(value.filter((item) => item !== tag))}
              aria-label={t(dict.composer.removeHashtag, { tag: `#${tag}` })}
              className="rounded-full p-0.5 hover:bg-background/60"
            >
              <X className="size-3" aria-hidden />
            </button>
          </span>
        ))}
        <Input
          id={id}
          value={draft}
          disabled={disabled}
          placeholder={dict.composer.hashtagPlaceholder}
          aria-describedby={`${id}-hint`}
          className="h-7 min-w-32 flex-1 border-0 px-1 shadow-none focus-visible:ring-0 dark:bg-transparent"
          onChange={(event) => setDraft(event.target.value)}
          onBlur={commit}
          onKeyDown={(event) => {
            if (event.key === 'Enter' || event.key === ',') {
              event.preventDefault()
              commit()
            } else if (event.key === 'Backspace' && draft === '' && value.length > 0) {
              onChange(value.slice(0, -1))
            }
          }}
        />
      </div>
      <p id={`${id}-hint`} className="text-xs text-muted-foreground">
        {dict.composer.hashtagsHint}
      </p>
    </div>
  )
}
