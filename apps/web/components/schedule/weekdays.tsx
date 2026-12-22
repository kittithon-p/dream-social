'use client'

import { useI18n } from '@/components/providers/i18n-provider'
import { intlLocale } from '@/lib/i18n'

/** 0 = Sunday, as the API counts. 4 January 2026 was a Sunday. */
export function useWeekdayNames(style: 'long' | 'short' = 'long') {
  const { locale } = useI18n()
  const format = new Intl.DateTimeFormat(intlLocale(locale), { weekday: style, timeZone: 'UTC' })
  return Array.from({ length: 7 }, (_, day) => format.format(new Date(Date.UTC(2026, 0, 4 + day))))
}

export function WeekdayPicker({ value, onChange, label }: { value: number[]; onChange: (days: number[]) => void; label: string }) {
  const names = useWeekdayNames('short')
  return (
    <fieldset className="grid gap-1.5">
      <legend className="mb-1.5 text-sm font-medium">{label}</legend>
      <div className="flex flex-wrap gap-x-3 gap-y-1">
        {names.map((name, day) => (
          <label key={day} className="flex items-center gap-1.5 text-sm">
            <input
              type="checkbox"
              className="size-4 accent-[var(--primary)]"
              checked={value.includes(day)}
              onChange={(event) => onChange(event.target.checked ? [...value, day].sort() : value.filter((d) => d !== day))}
            />
            {name}
          </label>
        ))}
      </div>
    </fieldset>
  )
}
