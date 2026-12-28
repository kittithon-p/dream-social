'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Lock } from 'lucide-react'
import Link from 'next/link'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { ErrorState, LoadingState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { EMAIL_CHOICES, noticesApi, type EmailChoice, type NotificationPreferences } from '@/lib/api/notifications'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'
import { formatClock } from '@/lib/datetime'
import { editedPreferences, NO_EDITS, remainingEdits, withoutPutBack, type PreferenceEdits } from '@/lib/pages/notification-preferences'

const preferencesKey = (workspaceId: string) => ['workspaces', workspaceId, 'notification-preferences'] as const

export function NotificationsTab() {
  const { workspaceId } = useApp()
  const query = useQuery({ queryKey: preferencesKey(workspaceId), queryFn: () => noticesApi.preferences(workspaceId) })
  if (query.isPending) return <LoadingState rows={6} />
  if (unreadable(query)) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  // Keyed by workspace, not by fetch time: a refetch must not throw away choices that are not saved yet.
  return <Preferences key={workspaceId} saved={query.data} />
}

function Preferences({ saved }: { saved: NotificationPreferences }) {
  const { dict, t, locale } = useI18n()
  const { workspaceId } = useApp()
  const copy = dict.noticePreferences
  const queryClient = useQueryClient()
  const id = useId()
  const [edits, setEdits] = useState<PreferenceEdits>(NO_EDITS)
  const [laidOver, setLaidOver] = useState(saved)
  const { kinds, digest, changed } = editedPreferences(saved, edits)
  const names = dict.noticeKinds as Record<string, { title: string; hint: string }>
  const save = useMutation({
    mutationFn: (_sent: PreferenceEdits) =>
      // A locked kind cannot be changed, and sending it would be refused.
      noticesApi.savePreferences(workspaceId, { kinds: kinds.filter((entry) => !entry.locked).map(({ kind, in_app, email }) => ({ kind, in_app, email })), digest }),
    onSuccess: (result, sent) => {
      toast.success(copy.saved)
      queryClient.setQueryData(preferencesKey(workspaceId), result)
      setEdits((current) => withoutPutBack(remainingEdits(current, sent), result))
    },
    onError: (error) => {
      toast.error(errorMessage(error, dict))
      setEdits((current) => withoutPutBack(current, saved))
    },
  })
  // A choice that somebody saved elsewhere too is no longer one of this page: kept, it would cover the next change made there.
  if (saved !== laidOver && !save.isPending) {
    setLaidOver(saved)
    setEdits(withoutPutBack(edits, saved))
  }
  // While a save is under way the saved copy is about to change: a choice put back then is a change of its own.
  const edit = (change: (current: PreferenceEdits) => PreferenceEdits) => setEdits((current) => (save.isPending ? change(current) : withoutPutBack(change(current), saved)))
  const set = (kind: string, patch: { in_app?: boolean; email?: EmailChoice }) => edit((current) => ({ ...current, kinds: { ...current.kinds, [kind]: { ...current.kinds[kind], ...patch } } }))
  const setDigest = (patch: { enabled?: boolean; hour?: number }) => edit((current) => ({ ...current, digest: { ...current.digest, ...patch } }))
  // The hours of a day, written as this language writes a time.
  const hourName = (hour: number) => formatClock(`${hour}:00`, locale)

  return (
    <form
      className="max-w-3xl space-y-8"
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate(edits)
      }}
    >
      {!saved.email_enabled ? <p role="status" className="rounded-md border border-warning/30 bg-warning-subtle px-3 py-2 text-sm text-warning-subtle-foreground">{copy.noEmail}</p> : null}
      <section aria-labelledby={`${id}-kinds`} className="space-y-2">
        <h2 id={`${id}-kinds`} className="text-lg font-semibold">
          {copy.title}
        </h2>
        <p className="text-sm text-muted-foreground">{copy.intro}</p>
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {kinds.map((entry) => {
            const name = names[entry.kind]?.title ?? entry.kind
            return (
              <li key={entry.kind} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3 text-sm">
                <div className="min-w-0 flex-1 basis-60">
                  <p className="flex items-center gap-1.5 font-medium">
                    {name}
                    {entry.locked ? <Lock className="size-3.5 text-muted-foreground" aria-hidden /> : null}
                  </p>
                  <p id={`${id}-${entry.kind}-hint`} className="text-xs text-muted-foreground">
                    {names[entry.kind]?.hint}
                    {entry.locked ? ` ${copy.locked}` : ''}
                  </p>
                </div>
                <div className="flex items-center gap-2">
                  <Checkbox id={`${id}-${entry.kind}-app`} checked={entry.in_app} disabled={entry.locked} aria-label={t(copy.inAppFor, { kind: name })} onCheckedChange={(value) => set(entry.kind, { in_app: value === true })} />
                  <Label htmlFor={`${id}-${entry.kind}-app`} className="font-normal">
                    {copy.inApp}
                  </Label>
                </div>
                <NativeSelect size="sm" aria-label={t(copy.emailFor, { kind: name })} aria-describedby={`${id}-${entry.kind}-hint`} value={entry.email} disabled={entry.locked || !saved.email_enabled} onChange={(event) => set(entry.kind, { email: event.target.value as EmailChoice })}>
                  {EMAIL_CHOICES.map((value) => (
                    <NativeSelectOption key={value} value={value}>
                      {copy.email[value]}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              </li>
            )
          })}
        </ul>
      </section>
      <section aria-labelledby={`${id}-digest`} className="space-y-3 text-sm">
        <h2 id={`${id}-digest`} className="text-lg font-semibold">
          {copy.digest}
        </h2>
        <div className="flex items-center gap-2">
          <Checkbox id={`${id}-enabled`} checked={digest.enabled} disabled={!saved.email_enabled} onCheckedChange={(value) => setDigest({ enabled: value === true })} />
          <Label htmlFor={`${id}-enabled`} className="font-normal">
            {copy.digestEnabled}
          </Label>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Label htmlFor={`${id}-hour`}>{copy.hour}</Label>
          <NativeSelect id={`${id}-hour`} value={digest.hour} disabled={!digest.enabled || !saved.email_enabled} onChange={(event) => setDigest({ hour: Number(event.target.value) })}>
            {Array.from({ length: 24 }, (_, hour) => (
              <NativeSelectOption key={hour} value={hour}>
                {hourName(hour)}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </div>
        <p className="text-muted-foreground">
          {t(copy.zone, { zone: saved.digest.timezone })}{' '}
          <Link href="/settings?tab=profile" className="text-primary underline underline-offset-2">
            {copy.changeZone}
          </Link>
        </p>
      </section>
      <Button type="submit" disabled={!changed || save.isPending}>
        {dict.common.save}
      </Button>
    </form>
  )
}
