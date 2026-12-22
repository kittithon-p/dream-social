'use client'

import { Check, ChevronDown, Languages } from 'lucide-react'
import { useState } from 'react'

import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { localeInfo, pickerLocales, type AppLocale } from '@/lib/i18n'
import { searchLocales } from '@/lib/i18n/search'

/** Searchable list of interface languages, each written in its own language. */
export function LanguageList({ value, onSelect }: { value: AppLocale; onSelect: (locale: AppLocale) => void }) {
  const { dict, locale } = useI18n()
  const [query, setQuery] = useState('')
  const matches = searchLocales(pickerLocales(), query, locale)
  return (
    <div className="space-y-2">
      <Input type="search" value={query} onChange={(event) => setQuery(event.target.value)} placeholder={dict.languagePicker.search} aria-label={dict.languagePicker.search} />
      <ul className="max-h-60 overflow-y-auto" aria-label={dict.shell.language}>
        {matches.map((entry) => (
          <li key={entry.code}>
            <button type="button" aria-pressed={entry.code === value} onClick={() => onSelect(entry.code)} className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-start text-sm hover:bg-muted">
              <span className="flex size-4 items-center justify-center">{entry.code === value ? <Check className="size-4 text-primary" aria-hidden /> : null}</span>
              <span lang={entry.code} dir={entry.dir}>
                {entry.name}
              </span>
            </button>
          </li>
        ))}
      </ul>
      {matches.length === 0 ? <p className="px-2 text-sm text-muted-foreground">{dict.languagePicker.none}</p> : null}
    </div>
  )
}

export function LanguagePicker({ value, onSelect, id, disabled = false, className }: { value: AppLocale; onSelect: (locale: AppLocale) => void; id?: string; disabled?: boolean; className?: string }) {
  const { dict } = useI18n()
  const [open, setOpen] = useState(false)
  const current = localeInfo(value)
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button id={id} type="button" variant="outline" size="sm" disabled={disabled} className={className} aria-label={`${dict.shell.language}: ${current.name}`}>
          <Languages aria-hidden />
          <span lang={current.code}>{current.name}</span>
          <ChevronDown className="opacity-60" aria-hidden />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-64 p-2">
        <LanguageList
          value={value}
          onSelect={(next) => {
            setOpen(false)
            onSelect(next)
          }}
        />
      </PopoverContent>
    </Popover>
  )
}
