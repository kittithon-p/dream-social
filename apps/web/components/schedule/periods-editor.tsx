'use client'

import { Plus, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'

import { IconButton } from '@/components/common/icon-button'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { DateField, TimeField } from '@/components/ui/date-field'
import { Label } from '@/components/ui/label'
import type { Blackout, PostingPeriods } from '@/lib/api/posting-schedule'
import { formatClock, formatPlainDate } from '@/lib/datetime'
import { useUnsaved } from '@/lib/hooks/use-unsaved'

import { useWeekdayNames, WeekdayPicker } from './weekdays'

const FIRST_DRAFT: Blackout = { weekday: [], from: '22:00', to: '07:00' }

/** Blackout periods and holidays of a brand or an account. */
export function PeriodsEditor({ value, onChange, timeZone, readOnly = false }: { value: PostingPeriods; onChange: (next: PostingPeriods) => void; /** The zone the schedule counts its days in. */ timeZone: string; readOnly?: boolean }) {
  const { dict, t, locale } = useI18n()
  const copy = dict.postingSchedule
  const names = useWeekdayNames('short')
  const id = useId()
  const [draft, setDraft] = useState(FIRST_DRAFT)
  // The form keeps what was added last, so that a similar period is quick to add.
  const [added, setAdded] = useState(FIRST_DRAFT)
  const [day, setDay] = useState('')
  useUnsaved(!readOnly && (day !== '' || JSON.stringify(draft) !== JSON.stringify(added)))

  const describe = (b: Blackout) =>
    `${b.weekday.length === 0 ? copy.everyDay : b.weekday.map((d) => names[d]).join(', ')} · ${b.from === b.to ? copy.allDay : `${formatClock(b.from, locale)}–${formatClock(b.to, locale)}`}`
  const date = (d: string) => formatPlainDate(d, locale)

  return (
    <div className="grid gap-6">
      <div className="grid gap-3">
        <div>
          <h3 className="text-sm font-semibold">{copy.blackouts}</h3>
          <p className="text-xs text-muted-foreground">{copy.blackoutsHint}</p>
        </div>
        {value.blackouts.length === 0 ? <p className="text-sm text-muted-foreground">{copy.noBlackouts}</p> : null}
        <ul className="grid gap-1">
          {value.blackouts.map((b, index) => (
            <li key={index} className="flex items-center gap-2 text-sm">
              <span className="flex-1" suppressHydrationWarning>{describe(b)}</span>
              {readOnly ? null : (
                <IconButton label={t(copy.removeItem, { item: describe(b) })} icon={Trash2} destructive onClick={() => onChange({ ...value, blackouts: value.blackouts.filter((_, i) => i !== index) })} />
              )}
            </li>
          ))}
        </ul>
        {readOnly ? null : (
          <div className="grid gap-3 rounded-md border border-border p-3">
            <WeekdayPicker label={copy.daysOrEvery} value={draft.weekday} onChange={(weekday) => setDraft({ ...draft, weekday })} />
            <div className="flex flex-wrap items-end gap-3">
              <div className="grid gap-1.5">
                <Label htmlFor={`${id}-from`}>{copy.from}</Label>
                <TimeField id={`${id}-from`} aria-label={copy.from} value={draft.from} onChange={(from) => setDraft({ ...draft, from })} />
              </div>
              <div className="grid gap-1.5">
                <Label htmlFor={`${id}-to`}>{copy.to}</Label>
                <TimeField id={`${id}-to`} aria-label={copy.to} value={draft.to} onChange={(to) => setDraft({ ...draft, to })} />
              </div>
              <Button type="button" variant="outline" size="sm" disabled={!draft.from || !draft.to} onClick={() => {
                  onChange({ ...value, blackouts: [...value.blackouts, draft] })
                  setAdded(draft)
                }}>
                <Plus aria-hidden />
                {copy.addBlackout}
              </Button>
            </div>
            <p className="text-xs text-muted-foreground">{copy.sameTimes}</p>
          </div>
        )}
      </div>
      <div className="grid gap-3">
        <div>
          <h3 className="text-sm font-semibold">{copy.holidays}</h3>
          <p className="text-xs text-muted-foreground">{copy.holidaysHint}</p>
        </div>
        {value.holidays.length === 0 ? <p className="text-sm text-muted-foreground">{copy.noHolidays}</p> : null}
        <ul className="flex flex-wrap gap-2">
          {value.holidays.map((d) => (
            <li key={d} className="flex items-center gap-1 rounded-md border border-border ps-3 text-sm" suppressHydrationWarning>
              {date(d)}
              {readOnly ? null : <IconButton label={t(copy.removeItem, { item: date(d) })} icon={Trash2} destructive onClick={() => onChange({ ...value, holidays: value.holidays.filter((x) => x !== d) })} />}
            </li>
          ))}
        </ul>
        {readOnly ? null : (
          <div className="flex flex-wrap items-end gap-3">
            <div className="grid gap-1.5">
              <Label htmlFor={`${id}-day`}>{copy.holidayDate}</Label>
              <DateField id={`${id}-day`} className="w-56" timeZone={timeZone} value={day} onChange={setDay} />
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={!day}
              onClick={() => {
                onChange({ ...value, holidays: [...new Set([...value.holidays, day])].sort() })
                setDay('')
              }}
            >
              <Plus aria-hidden />
              {copy.addHoliday}
            </Button>
          </div>
        )}
      </div>
    </div>
  )
}
