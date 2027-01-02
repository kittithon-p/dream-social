'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Save, Undo2 } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { ErrorState, LoadingState } from '@/components/common/states'
import { Waiting } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { postingScheduleApi, postingScheduleKey, usePostingSchedule, type NewlyCovered, type PostingRules, type PostingSchedule } from '@/lib/api/posting-schedule'
import { takeOver, unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'

import { NewlyCoveredNotice } from './newly-covered-notice'
import { PeriodsEditor } from './periods-editor'

export interface AccountRulesDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  workspaceId: string
  brandId: string
  accountId: string
  accountName: string
}

/** Limits of one account where they differ from the brand's. */
export function AccountRulesDialog(props: AccountRulesDialogProps) {
  const { dict, t } = useI18n()
  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t(dict.postingSchedule.accountTitle, { name: props.accountName })}</DialogTitle>
          <DialogDescription>{dict.postingSchedule.accountHint}</DialogDescription>
        </DialogHeader>
        {props.open ? <Loaded {...props} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function Loaded(props: AccountRulesDialogProps) {
  const schedule = usePostingSchedule(props.workspaceId, props.brandId)
  if (schedule.isPending) return <LoadingState rows={4} />
  if (unreadable(schedule)) return <ErrorState error={schedule.error} onRetry={() => void schedule.refetch()} compact />
  return <RulesForm {...props} schedule={schedule.data} />
}

const NUMBERS = [
  ['min_interval_minutes', 'minInterval', 10080],
  ['daily_post_limit', 'dailyLimit', 1000],
  ['reels_min_lead_minutes', 'reelsLead', 10080],
  ['duplicate_window_days', 'duplicateDays', 365],
] as const

function RulesForm({ workspaceId, brandId, accountId, onOpenChange, schedule }: AccountRulesDialogProps & { schedule: PostingSchedule }) {
  const { dict } = useI18n()
  const copy = dict.postingSchedule
  const id = useId()
  const queryClient = useQueryClient()
  const own = schedule.accounts.find((a) => a.social_account_id === accountId)
  // A new set of rules starts with the brand's numbers; its blackouts and holidays apply anyway.
  const [value, setValue] = useState<PostingRules>(() => {
    const { social_account_id: _, ...rules } = own ?? { ...schedule.brand, blackouts: [], holidays: [], social_account_id: accountId }
    return rules
  })
  const [covered, setCovered] = useState<NewlyCovered | null>(null)
  const done = async (next: PostingSchedule) => {
    await takeOver(queryClient, postingScheduleKey(workspaceId, brandId), next)
    toast.success(copy.saved)
    // The dialog stays to say what the saved periods have newly covered.
    if (next.newly_affected?.count) setCovered(next.newly_affected)
    else onOpenChange(false)
  }
  const onError = (error: unknown) => {
    toast.error(errorMessage(error, dict))
  }
  const save = useMutation({ mutationFn: () => postingScheduleApi.saveAccount(workspaceId, brandId, accountId, value), onSuccess: done, onError })
  const follow = useMutation({ mutationFn: () => postingScheduleApi.followBrand(workspaceId, brandId, accountId), onSuccess: done, onError })
  const busy = save.isPending || follow.isPending

  if (covered) return <NewlyCoveredNotice workspaceId={workspaceId} brandId={brandId} covered={covered} onClose={() => onOpenChange(false)} />

  return (
    <form
      method="post"
      className="grid gap-5"
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate()
      }}
    >
      {own ? null : <p className="text-sm text-muted-foreground">{copy.followsBrand}</p>}
      <div className="grid gap-3 sm:grid-cols-2">
        {NUMBERS.map(([field, label, max]) => (
          <div key={field} className="grid content-start gap-1.5">
            <Label htmlFor={`${id}-${field}`}>{copy[label]}</Label>
            <Input id={`${id}-${field}`} type="number" min={0} max={max} required value={value[field]} onChange={(event) => setValue({ ...value, [field]: Number(event.target.value) })} />
          </div>
        ))}
      </div>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" className="size-4 accent-[var(--primary)]" checked={value.block_expired_content} onChange={(event) => setValue({ ...value, block_expired_content: event.target.checked })} />
        {copy.blockExpired}
      </label>
      <PeriodsEditor value={value} timeZone={schedule.timezone} onChange={(periods) => setValue({ ...value, ...periods })} />
      <DialogFooter>
        {own ? (
          <Button type="button" variant="outline" disabled={busy} onClick={() => follow.mutate()}>
            <Undo2 aria-hidden />
            {copy.followBrand}
          </Button>
        ) : null}
        <Button type="submit" disabled={busy} aria-busy={busy}>
          <Waiting pending={save.isPending} icon={<Save aria-hidden />}>{copy.saveAccount}</Waiting>
        </Button>
      </DialogFooter>
    </form>
  )
}
