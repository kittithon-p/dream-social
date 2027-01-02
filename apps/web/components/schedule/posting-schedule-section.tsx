'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Plus, Save, Trash2 } from 'lucide-react'
import Link from 'next/link'
import { useId, useRef, useState, type Ref } from 'react'
import { toast } from 'sonner'

import { useViewerTimeZone } from '@/components/app/app-context'
import { FormSection } from '@/components/brands/brand-form'
import { IconButton } from '@/components/common/icon-button'
import { ErrorState, LoadingState } from '@/components/common/states'
import { Waiting } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { TimeField } from '@/components/ui/date-field'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { useSocialAccounts } from '@/lib/api/content-hooks'
import { postingScheduleApi, postingScheduleKey, usePostingSchedule, type NewlyCovered, type PostingPeriods, type PostingSchedule, type SlotInput } from '@/lib/api/posting-schedule'
import { takeOver, unreadable } from '@/lib/api/query-state'
import { formatClock, formatDateTime } from '@/lib/datetime'
import { errorMessage } from '@/lib/errors'
import { focusFirstInvalid } from '@/lib/forms/focus-invalid'
import { useUnsaved } from '@/lib/hooks/use-unsaved'

import { NewlyCoveredNotice } from './newly-covered-notice'
import { PeriodsEditor } from './periods-editor'
import { useWeekdayNames, WeekdayPicker } from './weekdays'

const KINDS = ['feed', 'reel', 'story', 'poster', 'carousel', 'video', 'text'] as const

/** Posting times, blackout periods and holidays of one brand, on the brand page. */
export function PostingScheduleSection({ workspaceId, brandId, canManage }: { workspaceId: string; brandId: string; canManage: boolean }) {
  const { dict, t } = useI18n()
  const copy = dict.postingSchedule
  const schedule = usePostingSchedule(workspaceId, brandId)
  const [covered, setCovered] = useState<NewlyCovered | null>(null)
  // Where the keyboard goes when the notice is closed; the save button itself is disabled by then.
  const saveArea = useRef<HTMLDivElement>(null)
  return (
    <FormSection id="brand-schedule" title={copy.title} hint={copy.hint}>
      {schedule.isPending ? (
        <LoadingState rows={3} />
      ) : unreadable(schedule) ? (
        <ErrorState error={schedule.error} onRetry={() => void schedule.refetch()} compact />
      ) : (
        <>
          <p className="text-xs text-muted-foreground">{t(copy.zone, { timezone: schedule.data.timezone })}</p>
          <AffectedPosts data={schedule.data} />
          <Slots workspaceId={workspaceId} brandId={brandId} data={schedule.data} canManage={canManage} />
          <Periods
            key={JSON.stringify(schedule.data.brand)}
            workspaceId={workspaceId}
            brandId={brandId}
            data={schedule.data}
            canManage={canManage}
            saveArea={saveArea}
            onSaved={(next) => setCovered(next.newly_affected?.count ? next.newly_affected : null)}
          />
          {covered ? (
            <NewlyCoveredNotice
              workspaceId={workspaceId}
              brandId={brandId}
              covered={covered}
              onClose={() => {
                setCovered(null)
                saveArea.current?.focus()
              }}
            />
          ) : null}
        </>
      )}
    </FormSection>
  )
}

/** Scheduled posts that now fall inside a blackout or holiday: they are not moved, so the page says which. */
function AffectedPosts({ data }: { data: PostingSchedule }) {
  const { dict, t, locale } = useI18n()
  const timeZone = useViewerTimeZone()
  if (data.affected.count === 0) return null
  return (
    <Alert role="status">
      <AlertTitle>{t(dict.postingSchedule.affected, { count: data.affected.count })}</AlertTitle>
      <AlertDescription>
        <p>{dict.postingSchedule.affectedHint}</p>
        <ul className="mt-2 grid gap-1">
          {data.affected.posts.map((post) => (
            <li key={`${post.post_id}-${post.social_account_id}`} suppressHydrationWarning>
              <Link href={`/posts/new?post=${encodeURIComponent(post.post_id)}`} className="underline underline-offset-4">
                <bdi>{post.title || dict.postingSchedule.untitled}</bdi>
              </Link>{' '}
              · {formatDateTime(post.scheduled_at, { locale, timeZone })}
            </li>
          ))}
        </ul>
      </AlertDescription>
    </Alert>
  )
}

function useSaved(workspaceId: string, brandId: string) {
  const { dict } = useI18n()
  const queryClient = useQueryClient()
  return {
    onSuccess: async (next: PostingSchedule) => {
      await takeOver(queryClient, postingScheduleKey(workspaceId, brandId), next)
      toast.success(dict.postingSchedule.saved)
    },
    onError: (error: unknown) => {
      toast.error(errorMessage(error, dict))
    },
  }
}

type PartProps = { workspaceId: string; brandId: string; data: PostingSchedule; canManage: boolean }

function Periods({ workspaceId, brandId, data, canManage, saveArea, onSaved }: PartProps & { saveArea: Ref<HTMLDivElement>; onSaved: (next: PostingSchedule) => void }) {
  const { dict } = useI18n()
  const saved = useSaved(workspaceId, brandId)
  const [value, setValue] = useState<PostingPeriods>({ blackouts: data.brand.blackouts, holidays: data.brand.holidays })
  const changed = JSON.stringify(value) !== JSON.stringify({ blackouts: data.brand.blackouts, holidays: data.brand.holidays })
  useUnsaved(changed && canManage)
  const save = useMutation({
    mutationFn: () => postingScheduleApi.savePeriods(workspaceId, brandId, value),
    ...saved,
    onSuccess: async (next) => {
      await saved.onSuccess(next)
      onSaved(next)
    },
  })
  return (
    <>
      <PeriodsEditor value={value} onChange={setValue} timeZone={data.timezone} readOnly={!canManage} />
      {canManage ? (
        <div ref={saveArea} tabIndex={-1} className="outline-none">
          <Button type="button" disabled={!changed || save.isPending} aria-busy={save.isPending} onClick={() => save.mutate()}>
            <Waiting pending={save.isPending} icon={<Save aria-hidden />}>{dict.postingSchedule.savePeriods}</Waiting>
          </Button>
        </div>
      ) : null}
    </>
  )
}

function Slots({ workspaceId, brandId, data, canManage }: PartProps) {
  const { dict, t, locale } = useI18n()
  const copy = dict.postingSchedule
  const names = useWeekdayNames()
  const id = useId()
  const accounts = useSocialAccounts(workspaceId, brandId)
  const saved = useSaved(workspaceId, brandId)
  const [days, setDays] = useState<number[]>([])
  const [noDay, setNoDay] = useState(false)
  const [time, setTime] = useState('10:00')
  const [account, setAccount] = useState('')
  const [kind, setKind] = useState('')
  // The time, account and kind stay for the next slot, so only a change since the last one is something typed.
  const typed = JSON.stringify([time, account, kind])
  const [added, setAdded] = useState(typed)
  useUnsaved(canManage && (days.length > 0 || typed !== added))
  const add = useMutation({
    mutationFn: (input: SlotInput) => postingScheduleApi.addSlots(workspaceId, brandId, input),
    ...saved,
  })
  const remove = useMutation({ mutationFn: (slotId: string) => postingScheduleApi.removeSlot(workspaceId, brandId, slotId), ...saved })
  const accountName = (accountId: string) => accounts.data?.find((a) => a.id === accountId)?.display_name ?? copy.oneAccount
  const kinds = dict.contentKinds as Record<string, string>

  return (
    <div className="grid gap-3">
      <div>
        <h3 className="text-sm font-semibold">{copy.slots}</h3>
        <p className="text-xs text-muted-foreground">{copy.slotsHint}</p>
      </div>
      {data.slots.length === 0 ? (
        <p className="text-sm text-muted-foreground">{copy.noSlots}</p>
      ) : (
        <ul className="divide-y divide-border rounded-md border border-border bg-card">
          {data.slots.map((slot) => {
            const label = `${names[slot.weekday]} ${formatClock(slot.time, locale)}`
            return (
              <li key={slot.id} className="flex items-center gap-3 px-3 py-1.5 text-sm">
                <span className="flex-1">
                  <span className="font-medium" suppressHydrationWarning>{label}</span>
                  <span className="text-muted-foreground">
                    {' · '}
                    <bdi>{slot.social_account_id ? accountName(slot.social_account_id) : copy.allAccounts}</bdi>
                    {slot.content_kind ? ` · ${kinds[slot.content_kind] ?? slot.content_kind}` : ''}
                  </span>
                </span>
                {canManage ? <IconButton label={t(copy.removeItem, { item: label })} icon={Trash2} destructive pending={remove.isPending && remove.variables === slot.id} onClick={() => remove.mutate(slot.id)} /> : null}
              </li>
            )
          })}
        </ul>
      )}
      {canManage ? (
        <form
          method="post"
          className="grid gap-3 rounded-md border border-border p-3"
          onSubmit={(event) => {
            event.preventDefault()
            setNoDay(days.length === 0)
            if (days.length === 0) focusFirstInvalid(event.currentTarget)
            if (days.length === 0 || !time) return
            add.mutate({ weekdays: days, time, social_account_id: account || undefined, content_kind: kind || undefined }, {
              onSuccess: () => {
                setDays([])
                setAdded(typed)
              },
            })
          }}
        >
          <WeekdayPicker label={copy.days} value={days} onChange={setDays} error={noDay && days.length === 0 ? copy.pickDay : undefined} />
          <div className="flex flex-wrap items-end gap-3">
            <div className="grid gap-1.5">
              <Label htmlFor={`${id}-time`}>{copy.time}</Label>
              <TimeField id={`${id}-time`} aria-label={copy.time} value={time} onChange={setTime} />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor={`${id}-account`}>{copy.account}</Label>
              <NativeSelect id={`${id}-account`} value={account} onChange={(event) => setAccount(event.target.value)}>
                <NativeSelectOption value="">{copy.allAccounts}</NativeSelectOption>
                {(accounts.data ?? []).map((a) => (
                  <NativeSelectOption key={a.id} value={a.id}>
                    {a.display_name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor={`${id}-kind`}>{copy.contentKind}</Label>
              <NativeSelect id={`${id}-kind`} value={kind} onChange={(event) => setKind(event.target.value)}>
                <NativeSelectOption value="">{copy.anyKind}</NativeSelectOption>
                {KINDS.map((k) => (
                  <NativeSelectOption key={k} value={k}>
                    {kinds[k] ?? k}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </div>
            <Button type="submit" variant="outline" size="sm" disabled={add.isPending}>
              <Waiting pending={add.isPending} icon={<Plus aria-hidden />}>{copy.addSlot}</Waiting>
            </Button>
          </div>
        </form>
      ) : null}
    </div>
  )
}
