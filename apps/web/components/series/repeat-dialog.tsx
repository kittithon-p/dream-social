'use client'

import { useMutation } from '@tanstack/react-query'
import { Plus, Repeat, Trash2, X } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { FormError } from '@/components/common/field'
import { IconButton } from '@/components/common/icon-button'
import { Waiting } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { TermsFor } from '@/components/composer/account-settings'
import { useInvalidateContent } from '@/components/posts/use-content-invalidate'
import { WeekdayPicker } from '@/components/schedule/weekdays'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DateField, DateTimeField, TimeField } from '@/components/ui/date-field'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { seriesApi, type SeriesPreview, type SeriesRule } from '@/lib/api/series'
import { isVersionConflict } from '@/lib/composer/errors'
import { formatDateTime, safeTimeZone } from '@/lib/datetime'
import { errorMessage } from '@/lib/errors'
import { usePost } from '@/lib/api/content-hooks'
import { suggestedStart, timeReasons } from '@/lib/pages/series'

interface Props {
  /** The version the person looked at when they asked, or null while closed; another current version is refused. */
  versionId: string | null
  onClose: () => void
  postId: string
  onCreated: (seriesId: string) => void
}

/** Repeat a post: several dates, or a rule with an end. The number of posts and the first times are shown before saving. */
export function RepeatDialog(props: Props) {
  const { dict } = useI18n()
  // The reason of a refusal is shown in the form: it stays open until the answer is there.
  const [sending, setSending] = useState(false)
  return (
    <Dialog open={props.versionId !== null} onOpenChange={(open) => (open || sending ? undefined : props.onClose())}>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{dict.series.repeatTitle}</DialogTitle>
          <DialogDescription>{dict.series.repeatHint}</DialogDescription>
        </DialogHeader>
        {props.versionId !== null ? <RepeatForm {...props} onSending={setSending} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function RepeatForm({ postId, versionId, onClose, onCreated, onSending }: Props & { onSending: (sending: boolean) => void }) {
  const { dict, t, locale } = useI18n()
  const copy = dict.series
  const { workspaceId, brands } = useApp()
  const invalidate = useInvalidateContent()
  const id = useId()
  const [kind, setKind] = useState<SeriesRule['kind']>('weekly')
  // null: nothing typed yet, so the suggestion shows. A field the person empties stays empty.
  const [dates, setDates] = useState<(string | null)[]>([null])
  const [start, setStart] = useState<string | null>(null)
  const [time, setTime] = useState('10:00')
  const [interval, setEvery] = useState(1)
  const [weekdays, setWeekdays] = useState<number[]>([])
  const [endBy, setEndBy] = useState<'count' | 'until'>('count')
  const [count, setCount] = useState(4)
  const [until, setUntil] = useState('')
  const [preview, setPreview] = useState<{ rule: SeriesRule; data: SeriesPreview } | null>(null)
  const [error, setError] = useState<string | null>(null)

  // Offered until the person types a day of their own: tomorrow by the brand's clock, or the next chosen weekday.
  const post = usePost(workspaceId, postId)
  const timeZone = safeTimeZone(brands.find((brand) => brand.id === post.data?.post.brand_id)?.timezone)
  const suggested = suggestedStart(new Date(), timeZone, kind === 'weekly' ? weekdays : [])
  const startValue = start ?? suggested
  const dateValue = (value: string | null, index: number) => value ?? (index === 0 ? `${suggested}T10:00` : '')

  const rule: SeriesRule =
    kind === 'dates'
      ? { kind, dates: dates.map((d, i) => dateValue(d, i)).filter(Boolean).map((d) => d.replace('T', ' ')) }
      : { kind, start: startValue, time, interval, ...(kind === 'weekly' && weekdays.length > 0 ? { weekdays } : {}), ...(endBy === 'count' ? { count } : { until }) }
  const fresh = preview !== null && JSON.stringify(preview.rule) === JSON.stringify(rule)

  const check = useMutation({
    mutationFn: (asked: SeriesRule) => seriesApi.preview(workspaceId, postId, asked),
    onSuccess: (data, asked) => {
      setError(null)
      // The times belong to the rule that was sent; another one typed meanwhile has to be checked again.
      setPreview({ rule: asked, data })
    },
    onError: (e) => setError(errorMessage(e, dict)),
  })
  const create = useMutation({
    mutationFn: () => seriesApi.create(workspaceId, postId, rule, versionId),
    onMutate: () => onSending(true),
    onSuccess: async (series) => {
      onSending(false)
      toast.success(copy.created)
      await invalidate()
      onClose()
      onCreated(series.id)
    },
    onError: (e) => {
      onSending(false)
      if (!isVersionConflict(e)) return setError(errorMessage(e, dict))
      // The new text has to be looked at before it is repeated.
      onClose()
      toast.error(errorMessage(e, dict))
      void invalidate()
    },
  })
  const reasons = timeReasons(dict)

  return (
    <form
      method="post"
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (fresh) create.mutate()
        else check.mutate(rule)
      }}
    >
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-kind`}>{copy.kind}</Label>
        <NativeSelect id={`${id}-kind`} value={kind} onChange={(event) => setKind(event.target.value as SeriesRule['kind'])}>
          {(['weekly', 'daily', 'monthly', 'dates'] as const).map((k) => (
            <NativeSelectOption key={k} value={k}>
              {copy.kinds[k]}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </div>
      {kind === 'dates' ? (
        <div className="grid gap-2">
          {dates.map((value, index) => (
            <div key={index} className="flex items-start gap-2">
              <DateTimeField className="flex-1" aria-label={t(copy.dateNumber, { number: index + 1 })} value={dateValue(value, index)} defaultTime="10:00" timeZone={timeZone} required onChange={(next) => setDates(dates.map((d, i) => (i === index ? next : d)))} />
              {dates.length > 1 ? <IconButton label={t(copy.removeDate, { number: index + 1 })} icon={Trash2} destructive onClick={() => setDates(dates.filter((_, i) => i !== index))} /> : null}
            </div>
          ))}
          <div>
            <Button type="button" variant="outline" size="sm" disabled={dates.length >= 50} onClick={() => setDates([...dates, ''])}>
              <Plus aria-hidden />
              {copy.addDate}
            </Button>
          </div>
        </div>
      ) : (
        <>
          <div className="grid gap-3 sm:grid-cols-3">
            <div className="grid gap-1.5">
              <Label htmlFor={`${id}-start`}>{copy.start}</Label>
              <DateField id={`${id}-start`} required timeZone={timeZone} value={startValue} onChange={setStart} />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor={`${id}-time`}>{dict.scheduleDialog.time}</Label>
              <TimeField id={`${id}-time`} aria-label={dict.scheduleDialog.time} value={time} onChange={setTime} />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor={`${id}-every`}>{copy.interval[kind]}</Label>
              <Input id={`${id}-every`} type="number" min={1} max={12} required value={interval} onChange={(event) => setEvery(Number(event.target.value))} />
            </div>
          </div>
          {kind === 'weekly' ? <WeekdayPicker label={copy.weekdays} value={weekdays} onChange={setWeekdays} /> : null}
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="grid gap-1.5">
              <Label htmlFor={`${id}-end`}>{copy.end}</Label>
              <NativeSelect id={`${id}-end`} value={endBy} onChange={(event) => setEndBy(event.target.value as 'count' | 'until')}>
                <NativeSelectOption value="count">{copy.endCount}</NativeSelectOption>
                <NativeSelectOption value="until">{copy.endUntil}</NativeSelectOption>
              </NativeSelect>
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor={`${id}-limit`}>{endBy === 'count' ? copy.endCount : copy.endUntil}</Label>
              {endBy === 'count' ? (
                <Input id={`${id}-limit`} type="number" min={1} max={100} required value={count} onChange={(event) => setCount(Number(event.target.value))} />
              ) : (
                <DateField id={`${id}-limit`} required timeZone={timeZone} value={until} onChange={setUntil} />
              )}
            </div>
          </div>
        </>
      )}
      <FormError message={error} />
      {fresh ? (
        <div className="grid gap-1 rounded-md border border-border p-3 text-sm" role="status">
          <p className="font-medium">{t(copy.willCreate, { count: preview.data.count })}</p>
          <ul className="grid gap-0.5">
            {preview.data.first.map((item) => (
              <li key={item.local}>
                {formatDateTime(item.at, { locale, timeZone: preview.data.timezone })}
                {item.refused.length > 0 ? <span className="text-warning-subtle-foreground"> · {item.refused.map((code) => reasons[code] ?? code).join(', ')}</span> : null}
              </li>
            ))}
          </ul>
          {preview.data.warnings?.includes('x_identical_text') ? <p className="text-xs text-warning-subtle-foreground">{copy.xIdentical}</p> : null}
          <p className="text-xs text-muted-foreground">{t(copy.zone, { timezone: preview.data.timezone })}</p>
        </div>
      ) : null}
      {fresh ? <TermsFor targets={post.data?.version.targets ?? []} /> : null}
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onClose} disabled={create.isPending}>
          <X aria-hidden />
          {dict.common.cancel}
        </Button>
        <Button type="submit" disabled={check.isPending || create.isPending}>
          <Waiting pending={check.isPending || create.isPending} icon={<Repeat aria-hidden />}>{fresh ? copy.create : copy.showTimes}</Waiting>
        </Button>
      </DialogFooter>
    </form>
  )
}
