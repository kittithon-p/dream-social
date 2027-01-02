'use client'

import { useMutation, useQuery } from '@tanstack/react-query'
import { X } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { useApp, useViewerTimeZone } from '@/components/app/app-context'
import { FormError } from '@/components/common/field'
import { Waiting } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { NextSlotPreview } from '@/components/schedule/next-slot-preview'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DateField, TimeField } from '@/components/ui/date-field'
import { Label } from '@/components/ui/label'
import { isApiError } from '@/lib/api/client'
import { contentApi } from '@/lib/api/content-endpoints'
import { postPreviewQuery, whileBlocked } from '@/lib/api/content-hooks'
import type { PostVersion, ScheduleResponse } from '@/lib/api/content-schemas'
import { blockingIssues, contentIssues, isVersionConflict, ruleViolations, type ContentIssue, type RuleViolation } from '@/lib/composer/errors'
import { buildSchedulePayload, defaultScheduleSlot, utcToZonedLocal, type ScheduleMode } from '@/lib/composer/schedule'
import { formatDateTime } from '@/lib/datetime'
import { errorMessage } from '@/lib/errors'
import { cn } from '@/lib/utils'

import { ContentIssueList, RuleViolationList } from './rule-violations'
import { useInvalidateContent } from './use-content-invalidate'
import { TermsFor } from '../composer/account-settings'
import { VersionText } from './version-text'

/** Names the request, so that a page behind the dialog knows of it also after the dialog was closed. */
export const scheduleMutation = (postId: string) => ['schedule-post', postId]

export interface ScheduleDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  postId: string
  /** The version shown to the person; another current version is refused. */
  versionId?: string | null
  /** Shown above the form, for example that a reviewer has not decided yet. */
  notice?: string | null
  /** Nobody has approved this version: what it sends to each account is shown, and has to be there, before it gets a time. */
  read?: PostVersion
  /** Where the version goes: some platforms want their terms next to the button. */
  targets: PostVersion['targets']
  /** target id → account name, to label rule violations. */
  accountNames: ReadonlyMap<string, string>
  reschedule?: boolean
  initialAt?: string | null
  onScheduled?: (result: ScheduleResponse) => void
  /** Somebody else saved another version in the meantime; the dialog has closed. */
  onConflict?: (lockVersion: string) => void
}

/** Schedule / reschedule: pick a local date-time (viewer IANA zone → UTC), next free slot, or append to the queue. */
export function ScheduleDialog(props: ScheduleDialogProps) {
  const { dict, t } = useI18n()
  // The reason of a refusal is shown in the form: it stays open until the answer is there.
  const [sending, setSending] = useState(false)
  return (
    <Dialog open={props.open} onOpenChange={(open) => (sending && !open ? undefined : props.onOpenChange(open))}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{props.reschedule ? dict.scheduleDialog.rescheduleTitle : dict.scheduleDialog.title}</DialogTitle>
          <TimeZoneDescription render={(timezone) => t(dict.scheduleDialog.description, { timezone })} />
        </DialogHeader>
        {props.open ? <ScheduleForm {...props} onSending={setSending} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function TimeZoneDescription({ render }: { render: (timezone: string) => string }) {
  const timeZone = useViewerTimeZone()
  return <DialogDescription>{render(timeZone)}</DialogDescription>
}

function ScheduleForm({ postId, versionId, notice, read, targets, accountNames, initialAt, onOpenChange, onScheduled, onConflict, onSending }: ScheduleDialogProps & { onSending: (sending: boolean) => void }) {
  const { dict, t, locale } = useI18n()
  const { workspaceId } = useApp()
  const timeZone = useViewerTimeZone()
  const invalidate = useInvalidateContent()
  const baseId = useId()
  const [initial] = useState(() => (initialAt ? utcToZonedLocal(initialAt, timeZone) : null) ?? defaultScheduleSlot(new Date(), timeZone))
  const [mode, setMode] = useState<ScheduleMode>('at')
  const [date, setDate] = useState(initial.date)
  const [time, setTime] = useState(initial.time)
  const [inputError, setInputError] = useState<string | null>(null)
  const [violations, setViolations] = useState<RuleViolation[]>([])
  const [issues, setIssues] = useState<ContentIssue[]>([])
  const [serverError, setServerError] = useState<{ message: string } | null>(null)

  const checkedId = read?.id ?? versionId
  const check = useQuery({ ...postPreviewQuery(workspaceId, postId, checkedId ?? 'none'), enabled: Boolean(checkedId), refetchInterval: whileBlocked })
  // Nobody plans what cannot be read yet, or what the server refuses. The reason stands with the text, or below the time.
  const notReady = check.data?.blocking === true || (read !== undefined && check.data === undefined)
  const refused = read ? [] : blockingIssues(check.data)

  const preview = mode === 'at' ? buildSchedulePayload({ mode, date, time, timeZone }, new Date(0)) : null
  const utcPreview = preview?.ok && preview.payload.mode === 'at' ? preview.payload.at : null

  const mutation = useMutation({
    mutationKey: scheduleMutation(postId),
    mutationFn: (payload: Parameters<typeof contentApi.posts.schedule>[2]) => contentApi.posts.schedule(workspaceId, postId, payload, versionId),
    onMutate: () => onSending(true),
    onSuccess: async (result) => {
      onSending(false)
      toast.success(t(dict.scheduleDialog.scheduled, { count: result.targets.length }))
      onScheduled?.(result)
      await invalidate()
      onOpenChange(false)
    },
    onError: (error) => {
      onSending(false)
      if (isVersionConflict(error)) {
        // The new text has to be looked at before it gets a time.
        onOpenChange(false)
        if (onConflict) onConflict(isApiError(error) ? (error.details.lock_version ?? '?') : '?')
        else toast.error(errorMessage(error, dict))
        void invalidate()
        return
      }
      setViolations(ruleViolations(error))
      setIssues(contentIssues(error))
      // The list of violations says what is wrong; the API's own message is English, for developers.
      setServerError({ message: errorMessage(error, dict) })
    },
  })

  const submit = (event: React.FormEvent) => {
    event.preventDefault()
    setViolations([])
    setIssues([])
    setServerError(null)
    const built = buildSchedulePayload({ mode, date, time, timeZone })
    if (!built.ok) {
      setInputError(dict.scheduleDialog.errors[built.error])
      return
    }
    setInputError(null)
    mutation.mutate(built.payload)
  }

  const modes: ScheduleMode[] = ['at', 'next_slot', 'queue']
  return (
    <form method="post" onSubmit={submit} className="space-y-4" noValidate>
      {notice ? <p className="rounded-md border border-warning/30 bg-warning-subtle px-3 py-2 text-sm text-warning-subtle-foreground">{notice}</p> : null}
      {read ? (
        <div className="max-h-56 overflow-y-auto">
          <VersionText postId={postId} versionId={read.id} version={read} issues />
        </div>
      ) : null}
      <fieldset className="grid gap-2">
        <legend className="sr-only">{dict.scheduleDialog.title}</legend>
        {modes.map((option) => (
          <label
            key={option}
            className={cn(
              'flex cursor-pointer items-start gap-3 rounded-md border px-3 py-2.5 text-sm transition-colors',
              mode === option ? 'border-primary bg-accent text-accent-foreground' : 'border-border hover:bg-muted',
            )}
          >
            <input type="radio" name={`${baseId}-mode`} value={option} checked={mode === option} onChange={() => setMode(option)} className="mt-1 size-4 accent-[var(--primary)]" />
            <span className="grid gap-0.5">
              <span className="font-medium">{dict.scheduleDialog.modes[option]}</span>
              <span className="text-xs text-muted-foreground">{dict.scheduleDialog.modeHints[option]}</span>
            </span>
          </label>
        ))}
      </fieldset>
      {mode === 'at' ? (
        <div className="grid items-start gap-3 sm:grid-cols-2">
          <div className="grid gap-1.5">
            <Label htmlFor={`${baseId}-date`}>{dict.scheduleDialog.date}</Label>
            <DateField id={`${baseId}-date`} value={date} onChange={setDate} required aria-invalid={inputError ? true : undefined} />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor={`${baseId}-time`}>{dict.scheduleDialog.time}</Label>
            <TimeField id={`${baseId}-time`} aria-label={dict.scheduleDialog.time} value={time} onChange={setTime} aria-invalid={inputError ? true : undefined} />
          </div>
          <p className="text-xs text-muted-foreground sm:col-span-2">
            {t(dict.scheduleDialog.timezone, { timezone: timeZone })}
            {utcPreview ? <span> · {t(dict.scheduleDialog.utcPreview, { utc: formatDateTime(utcPreview, { locale, timeZone: 'UTC' }) })}</span> : null}
          </p>
        </div>
      ) : null}
      {mode === 'next_slot' ? <NextSlotPreview workspaceId={workspaceId} postId={postId} timeZone={timeZone} accountNames={accountNames} /> : null}
      <FormError message={inputError} />
      <RuleViolationList violations={violations} accountNames={accountNames} />
      <ContentIssueList issues={issues.length > 0 ? issues : refused} accountNames={accountNames} />
      {serverError && violations.length === 0 && issues.length === 0 ? <FormError message={serverError.message} /> : null}
      {read ? null : <TermsFor targets={targets} />}
      <DialogFooter>
        <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={mutation.isPending}>
          <X aria-hidden />
          {dict.common.cancel}
        </Button>
        <Button type="submit" disabled={mutation.isPending || notReady} aria-busy={mutation.isPending}>
          <Waiting pending={mutation.isPending} label={dict.scheduleDialog.confirming}>{dict.scheduleDialog.confirm}</Waiting>
        </Button>
      </DialogFooter>
    </form>
  )
}
