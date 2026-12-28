'use client'

import { CalendarDays, ChevronLeft, ChevronRight } from 'lucide-react'
import { useEffect, useId, useImperativeHandle, useMemo, useRef, useState } from 'react'

import { useViewerTimeZone } from '@/components/app/app-context'
import { DateEraHint } from '@/components/common/date-era-hint'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { useFieldError } from '@/components/ui/use-field-error'
import { addMonths, dayForKey, fieldNames, FIRST_YEAR, formatFieldDate, LAST_YEAR, monthValue, monthWeeks } from '@/lib/date-field'
import { asHeading, weekdayHeads, zonedDateParts } from '@/lib/datetime'
import { firstDayOfWeek } from '@/lib/i18n'
import { cn } from '@/lib/utils'

/**
 * Date and time fields in the language of the app. The browser's own (type="date" and the like) are written and named
 * in the browser's language, whatever language the person chose here. Values are the same ISO strings theirs use.
 */
interface ControlProps {
  id?: string
  value: string
  onChange: (value: string) => void
  className?: string
  'aria-label'?: string
  'aria-invalid'?: React.AriaAttributes['aria-invalid']
  'aria-describedby'?: string
  'aria-required'?: React.AriaAttributes['aria-required']
}

const BOX =
  'h-9 rounded-md border border-input bg-transparent text-base transition-[color,box-shadow] outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive aria-invalid:ring-destructive/20 md:text-sm dark:bg-input/30 dark:aria-invalid:ring-destructive/40'

interface DateFieldProps extends ControlProps {
  /** Checked by the form like the browser's own `required`. */
  required?: boolean
  /** Whose today is marked; the viewer's when omitted. */
  timeZone?: string
  /** The button, so that a form can move the focus to a wrong date. */
  ref?: React.Ref<HTMLButtonElement>
}

/** Picks a day; the value is YYYY-MM-DD or ''. */
export function DateField({ className, ...props }: DateFieldProps) {
  return (
    <div className={cn('grid min-w-0 gap-1.5', className)}>
      <DateBox {...props} />
      <DateEraHint value={props.value} />
    </div>
  )
}

function DateBox({ id, value, onChange, required, timeZone, ref, ...aria }: Omit<DateFieldProps, 'className'>) {
  const { dict, locale } = useI18n()
  const viewerZone = useViewerTimeZone()
  const [open, setOpen] = useState(false)
  const boxId = useId()
  const trigger = useRef<HTMLButtonElement>(null)
  useImperativeHandle(ref, () => trigger.current as HTMLButtonElement)
  const field = useFieldError<HTMLInputElement>(aria)
  const problem = value ? null : field.message
  const pick = (day: string) => {
    onChange(day)
    setOpen(false)
  }
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <div className="relative min-w-0">
        <PopoverTrigger asChild>
          <button
            ref={trigger}
            type="button"
            id={id}
            role="combobox"
            aria-expanded={open}
            aria-controls={boxId}
            data-slot="date-field"
            data-value={value}
            className={cn(BOX, 'flex w-full min-w-0 items-center justify-between gap-2 px-3 py-1 text-start')}
            {...aria}
            aria-required={required || aria['aria-required']}
            aria-invalid={problem ? true : aria['aria-invalid']}
            aria-describedby={problem ? field.attributes['aria-describedby'] : aria['aria-describedby']}
          >
            <bdi className={cn('truncate', !value && 'text-muted-foreground')}>{value ? formatFieldDate(value, locale) : dict.dates.placeholder}</bdi>
            <CalendarDays className="size-4 shrink-0 text-muted-foreground" aria-hidden />
          </button>
        </PopoverTrigger>
        {required ? (
          // Takes part in the form's own check; a person never lands on it.
          <input
            tabIndex={-1}
            aria-hidden
            className="pointer-events-none absolute start-3 bottom-0 size-px opacity-0"
            required
            value={value}
            onChange={() => undefined}
            onFocus={() => trigger.current?.focus()}
            onInvalid={field.attributes.onInvalid}
          />
        ) : null}
      </div>
      {problem ? (
        <p id={field.id} role="alert" className="text-xs text-destructive">
          {problem}
        </p>
      ) : null}
      <PopoverContent id={boxId} align="start" className="w-auto p-3" aria-label={dict.dates.placeholder} onOpenAutoFocus={focusDay}>
        <Month value={value} today={isoToday(timeZone ?? viewerZone)} onPick={pick} onClear={required || !value ? undefined : () => pick('')} />
      </PopoverContent>
    </Popover>
  )
}

/** Opens with the focus on the chosen day. Only from here on does a dialog around the field let the focus go. */
function focusDay(event: Event) {
  event.preventDefault()
  if (event.currentTarget instanceof HTMLElement) event.currentTarget.querySelector<HTMLElement>('[data-day][tabindex="0"]')?.focus()
}

function isoToday(timeZone: string): string {
  const { year, month, day } = zonedDateParts(new Date(), timeZone)
  return `${year}-${String(month).padStart(2, '0')}-${String(day).padStart(2, '0')}`
}

/** One month as a grid: arrows move by day and week, Home and End within the week, Page Up and Down by month. */
function Month({ value, today, onPick, onClear }: { value: string; today: string; onPick: (day: string) => void; onClear?: () => void }) {
  const { dict, locale, dir } = useI18n()
  const copy = dict.dates
  const [cursor, setCursor] = useState(value || today)
  // The day under the cursor takes the focus when a key moves it, not when a month is chosen.
  const [follow, setFollow] = useState(false)
  const current = useRef<HTMLButtonElement>(null)
  const firstDay = firstDayOfWeek(locale)
  const names = useMemo(() => fieldNames(locale), [locale])
  const weekdays = useMemo(() => weekdayHeads(locale, firstDay), [locale, firstDay])
  useEffect(() => {
    if (follow) current.current?.focus()
  }, [cursor, follow])

  const show = (day: string) => {
    setFollow(false)
    setCursor(day)
  }
  const [year, month] = [Number(cursor.slice(0, 4)), Number(cursor.slice(5, 7))]
  const lists = [
    <NativeSelect key="month" size="sm" className="ps-2.5 pe-8" aria-label={names.word('month')} value={month} onChange={(event) => show(addMonths(cursor, Number(event.target.value) - month))}>
      {names.months.map((name, index) => (
        <NativeSelectOption key={name} value={index + 1}>
          {asHeading(name, locale)}
        </NativeSelectOption>
      ))}
    </NativeSelect>,
    <YearSelect key="year" size="sm" value={year} today={today} onChange={(next) => show(addMonths(cursor, (next - year) * 12))} />,
  ]
  return (
    <div className="grid w-72 gap-2">
      <div className="flex items-center justify-between gap-1">
        <Button type="button" variant="ghost" size="icon-sm" aria-label={copy.previousMonth} onClick={() => show(addMonths(cursor, -1))}>
          <ChevronLeft className="rtl:rotate-180" aria-hidden />
        </Button>
        <div className="flex min-w-0 items-center gap-1">{names.yearFirst ? lists.reverse() : lists}</div>
        <Button type="button" variant="ghost" size="icon-sm" aria-label={copy.nextMonth} onClick={() => show(addMonths(cursor, 1))}>
          <ChevronRight className="rtl:rotate-180" aria-hidden />
        </Button>
      </div>
      <table
        role="grid"
        aria-label={asHeading(formatFieldDate(cursor, locale, 'month-year'), locale)}
        className="w-full table-fixed text-center text-sm"
        onKeyDown={(event) => {
          const next = dayForKey(cursor, event.key, { rtl: dir === 'rtl', shift: event.shiftKey, firstDay })
          if (!next) return
          event.preventDefault()
          setFollow(true)
          setCursor(next)
        }}
      >
        <thead>
          <tr>
            {weekdays.map((day) => (
              <th key={day.long} scope="col" abbr={day.long} className="pb-1 text-xs font-medium text-muted-foreground">
                {day.head}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {monthWeeks(cursor, firstDay).map((week, index) => (
            <tr key={index}>
              {week.map((day, column) => (
                <td key={column} className="p-0" aria-selected={day !== null && day === value}>
                  {day ? (
                    <button
                      ref={day === cursor ? current : undefined}
                      type="button"
                      tabIndex={day === cursor ? 0 : -1}
                      aria-label={formatFieldDate(day, locale, 'weekday-date')}
                      aria-current={day === today ? 'date' : undefined}
                      data-day={day}
                      data-choice
                      onClick={() => onPick(day)}
                      className={cn(
                        'tabular mx-auto flex size-9 items-center justify-center rounded-md outline-none hover:bg-muted focus-visible:ring-[3px] focus-visible:ring-ring/50',
                        day === today && 'font-semibold text-primary',
                        day === value && 'bg-primary font-semibold text-primary-foreground hover:bg-primary',
                      )}
                    >
                      {Number(day.slice(8))}
                    </button>
                  ) : null}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      <div className="flex justify-between gap-2 border-t border-border pt-2">
        <Button type="button" variant="ghost" size="sm" data-choice onClick={() => onPick(today)}>
          {dict.dashboard.calendarToday}
        </Button>
        {onClear ? (
          <Button type="button" variant="ghost" size="sm" data-choice onClick={onClear}>
            {copy.clear}
          </Button>
        ) : null}
      </div>
    </div>
  )
}

function YearSelect({ value, today, size, onChange }: { value: number; today: string; size?: 'sm'; onChange: (year: number) => void }) {
  const { locale } = useI18n()
  const names = useMemo(() => fieldNames(locale), [locale])
  const thisYear = Number(today.slice(0, 4))
  // A date far away has the years around it and those around today, not all of the centuries between.
  const years = [...new Set([value, thisYear].flatMap((middle) => Array.from({ length: 21 }, (_, index) => middle - 10 + index)))].filter((year) => year >= FIRST_YEAR && year <= LAST_YEAR).sort((a, b) => a - b)
  return (
    <NativeSelect size={size} className={size === 'sm' ? 'ps-2.5 pe-8' : undefined} aria-label={names.word('year')} value={value} onChange={(event) => onChange(Number(event.target.value))}>
      {years.map((year) => (
        <NativeSelectOption key={year} value={year}>
          {names.year(year)}
        </NativeSelectOption>
      ))}
    </NativeSelect>
  )
}

/** Picks a month; the value is YYYY-MM. */
export function MonthField({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  const { locale } = useI18n()
  const today = isoToday(useViewerTimeZone())
  const names = useMemo(() => fieldNames(locale), [locale])
  const [year, month] = [Number(value.slice(0, 4)), Number(value.slice(5, 7))]
  const set = (y: number, m: number) => onChange(monthValue(y, m))
  const thisMonth = today.slice(0, 7)
  const lists = [
    <NativeSelect key="month" aria-label={names.word('month')} value={month} onChange={(event) => set(year, Number(event.target.value))}>
      {names.months.map((name, index) => (
        <NativeSelectOption key={name} value={index + 1}>
          {asHeading(name, locale)}
        </NativeSelectOption>
      ))}
    </NativeSelect>,
    <YearSelect key="year" value={year} today={today} onChange={(next) => set(next, month)} />,
  ]
  return (
    <div className="grid gap-1.5">
      <div className="flex flex-wrap items-center gap-2">
        {names.yearFirst ? lists.reverse() : lists}
        {value === thisMonth ? null : (
          <Button type="button" variant="ghost" size="sm" onClick={() => onChange(thisMonth)}>
            {asHeading(names.thisMonth, locale)}
          </Button>
        )}
      </div>
      <DateEraHint value={value} style="month-year" />
    </div>
  )
}

const two = (value: number) => String(value).padStart(2, '0')
const HOURS = Array.from({ length: 24 }, (_, hour) => two(hour))
const MINUTES = Array.from({ length: 60 }, (_, minute) => two(minute))

/** Picks a time in 24 hours, as every page shows it; the value is HH:MM or ''. */
export function TimeField({ id, value, onChange, className, disabled, 'aria-label': label, ...aria }: ControlProps & { disabled?: boolean }) {
  const { locale } = useI18n()
  const names = useMemo(() => fieldNames(locale), [locale])
  // An automation set up through the API may say 9:30.
  const [hour = '', minute = ''] = value.split(':').map((part) => part && part.padStart(2, '0'))
  const list = (options: string[], chosen: string) => (
    <>
      {chosen ? null : <NativeSelectOption value="">--</NativeSelectOption>}
      {options.map((option) => (
        <NativeSelectOption key={option} value={option}>
          {option}
        </NativeSelectOption>
      ))}
    </>
  )
  const part = 'h-full appearance-none rounded-sm bg-transparent px-1.5 text-center outline-none focus-visible:bg-accent focus-visible:text-accent-foreground'
  return (
    // Hours come before minutes in every language, also in those read from right to left.
    <div
      dir="ltr"
      data-slot="time-field"
      data-disabled={disabled || undefined}
      className={cn(
        BOX,
        'tabular flex w-fit items-center px-1.5 focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50 has-[[aria-invalid=true]]:border-destructive data-[disabled]:opacity-50',
        className,
      )}
    >
      <select id={id} title={names.word('hour')} aria-label={label ? `${label}: ${names.word('hour')}` : undefined} disabled={disabled} className={part} value={hour} onChange={(event) => onChange(`${event.target.value}:${minute || '00'}`)} {...aria}>
        {list(HOURS, hour)}
      </select>
      <span aria-hidden>{names.timeSeparator}</span>
      <select title={names.word('minute')} aria-label={label ? `${label}: ${names.word('minute')}` : names.word('minute')} disabled={disabled} className={part} value={minute} onChange={(event) => onChange(`${hour || '00'}:${event.target.value}`)} {...aria}>
        {list(MINUTES, minute)}
      </select>
    </div>
  )
}

/** Picks a day and a time; the value is YYYY-MM-DDTHH:MM or ''. The time starts as `defaultTime` once a day is chosen. */
export function DateTimeField({ value, onChange, defaultTime, className, ...props }: DateFieldProps & { defaultTime: string }) {
  const { dict } = useI18n()
  const [day = '', time = ''] = value.split('T')
  return (
    <div className={cn('grid min-w-0 gap-1.5', className)}>
      <div className="flex min-w-0 items-start gap-2">
        <div className="grid min-w-0 flex-1 gap-1.5">
          <DateBox {...props} value={day} onChange={(next) => onChange(next ? `${next}T${time.slice(0, 5) || defaultTime}` : '')} />
        </div>
        <TimeField aria-label={[props['aria-label'], dict.scheduleDialog.time].filter(Boolean).join(': ')} aria-invalid={props['aria-invalid']} aria-describedby={props['aria-describedby']} disabled={!day} value={time.slice(0, 5)} onChange={(next) => onChange(`${day}T${next}`)} />
      </div>
      <DateEraHint value={day} />
    </div>
  )
}
