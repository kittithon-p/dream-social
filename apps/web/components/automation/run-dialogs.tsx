'use client'

import { ChevronDown, History as HistoryIcon, Play, RotateCw } from 'lucide-react'
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { toast } from 'sonner'

import { Glyph } from '@/components/common/glyph'
import { useApp } from '@/components/app/app-context'
import { FormError } from '@/components/common/field'
import { RefreshFailed } from '@/components/common/refresh-failed'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { Time } from '@/components/common/time'
import { ToneBadge } from '@/components/posts/status-badge'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { automationApi, type Automation, type DryRun } from '@/lib/api/automation'
import { usePosts } from '@/lib/api/content-hooks'
import { integrationsApi } from '@/lib/api/integrations'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'
import { actionIcon, statusIcon } from '@/lib/icons/map'
import { weekdayName } from '@/lib/pages/automation'

function Steps({ checks, steps }: { checks: DryRun['checks']; steps: DryRun['steps'] }) {
  const { dict, locale } = useI18n()
  const copy = dict.automationPage
  const fields = copy.fields as Record<string, string>
  const operators = copy.operators as Record<string, string>
  return (
    <div className="space-y-2">
      {checks.length > 0 ? (
        <ul className="space-y-1">
          {checks.map((check, index) => (
            <li key={index} className="flex items-start justify-between gap-2">
              <span>{check.condition.any ? copy.anyGroup : `${fields[check.condition.field ?? ''] ?? check.condition.field} ${operators[check.condition.op ?? ''] ?? check.condition.op} ${check.condition.op === 'weekday_is' ? weekdayName(Number(check.condition.value), locale) : check.condition.value}`}</span>
              <ToneBadge tone={check.result ? 'success' : 'warning'} status={check.result ? 'met' : 'not_met'}>{check.result ? copy.met : copy.notMet}</ToneBadge>
            </li>
          ))}
        </ul>
      ) : null}
      <ol className="space-y-1">
        {steps.map((step, index) => (
          <li key={index} className="rounded-md border border-border px-3 py-2">
            <p className="flex flex-wrap items-center justify-between gap-2">
              <span className="flex items-center gap-1.5 font-medium">
                <StepGlyph action={step.type} />
                {(copy.actions as Record<string, string>)[step.type] ?? step.type}
              </span>
              <span className="flex items-center gap-1 text-xs text-muted-foreground">
                <StatusGlyph status={step.status} />
                {(copy.stepStatuses as Record<string, string>)[step.status] ?? step.status}
              </span>
            </p>
            {step.detail ? <p dir="auto" className="text-xs break-words text-muted-foreground">{step.detail}</p> : null}
          </li>
        ))}
      </ol>
    </div>
  )
}

export function DryRunDialog({ rule, onClose }: { rule: Automation | null; onClose: () => void }) {
  const { dict } = useI18n()
  const copy = dict.automationPage
  return (
    <Dialog open={rule !== null} onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{copy.dryRun}</DialogTitle>
          <DialogDescription>{copy.dryRunIntro}</DialogDescription>
        </DialogHeader>
        {rule ? <DryRunBody rule={rule} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function DryRunBody({ rule }: { rule: Automation }) {
  const { dict } = useI18n()
  const copy = dict.automationPage
  const { workspaceId } = useApp()
  const usesArticle = rule.trigger_type.startsWith('article_') || rule.trigger_type === 'deadline_approaching'
  const usesPost = rule.trigger_type.startsWith('post_') || rule.trigger_type === 'engagement_threshold'
  const [sample, setSample] = useState('')
  const articles = useQuery({ queryKey: ['workspaces', workspaceId, 'articles', 'sample', rule.brand_id], queryFn: () => integrationsApi.articles(workspaceId, { brand_id: rule.brand_id }), enabled: usesArticle })
  const posts = usePosts(workspaceId, { brand_id: rule.brand_id }, usesPost)
  const options = usesArticle ? (articles.data?.data ?? []) : (posts.data?.pages[0]?.data ?? [])
  const run = useMutation({
    mutationFn: () => automationApi.dryRun(workspaceId, rule.id, sample ? (usesArticle ? { article_id: sample } : { post_id: sample }) : {}),
  })
  return (
    <div className="grid gap-3 text-sm">
      {usesArticle || usesPost ? (
        <label className="grid gap-1">
          {usesArticle ? copy.sampleArticle : copy.samplePost}
          <NativeSelect className="w-full" value={sample} onChange={(event) => setSample(event.target.value)}>
            <NativeSelectOption value="">{copy.noSample}</NativeSelectOption>
            {options.map((item) => (
              <NativeSelectOption key={item.id} value={item.id}>
                {item.title || item.id.slice(0, 8)}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </label>
      ) : null}
      <FormError message={run.isError ? errorMessage(run.error, dict) : null} />
      <Button type="button" className="justify-self-start" disabled={run.isPending} onClick={() => run.mutate()}>
        <Play aria-hidden />
        {copy.runTest}
      </Button>
      {run.data ? (
        <div className="space-y-2" role="status">
          <p className="font-semibold">{run.data.would_run ? copy.wouldRun : copy.wouldNotRun}</p>
          {run.data.reason ? <p className="text-muted-foreground">{run.data.reason}</p> : null}
          <Steps checks={run.data.checks} steps={run.data.steps} />
        </div>
      ) : null}
    </div>
  )
}

export function RunsDialog({ rule, onClose }: { rule: Automation | null; onClose: () => void }) {
  const { dict } = useI18n()
  const copy = dict.automationPage
  return (
    <Dialog open={rule !== null} onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{copy.history}</DialogTitle>
          <DialogDescription dir="auto">{rule?.name}</DialogDescription>
        </DialogHeader>
        {rule ? <RunsBody rule={rule} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function RunsBody({ rule }: { rule: Automation }) {
  const { dict } = useI18n()
  const copy = dict.automationPage
  const { workspaceId, can } = useApp()
  const queryClient = useQueryClient()
  const key = ['workspaces', workspaceId, 'automations', rule.id, 'runs']
  const query = useInfiniteQuery({
    queryKey: key,
    queryFn: ({ pageParam }) => automationApi.runs(workspaceId, rule.id, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (page) => page.nextCursor,
  })
  const retry = useMutation({
    mutationFn: (runId: string) => automationApi.retry(workspaceId, rule.id, runId),
    onSuccess: async () => {
      toast.success(copy.retried)
      await queryClient.invalidateQueries({ queryKey: key })
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  if (query.isPending) return <LoadingState rows={3} />
  if (unreadable(query)) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  const runs = query.data.pages.flatMap((page) => page.data)
  if (runs.length === 0) return <EmptyState icon={HistoryIcon} title={copy.noRuns} />
  const statuses = copy.runStatuses as Record<string, string>
  return (
    <div className="space-y-3 text-sm">
      <ul className="space-y-3">
        {runs.map((run) => (
          <li key={run.id} className="space-y-2 rounded-md border border-border p-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <Time value={run.started_at} />
              <ToneBadge tone={run.status === 'succeeded' ? 'success' : run.status === 'failed' ? 'danger' : 'warning'} status={run.status}>{statuses[run.status] ?? run.status}</ToneBadge>
            </div>
            {run.error ? <p dir="auto" className="text-xs break-words text-destructive">{run.error}</p> : null}
            <Steps checks={run.output?.checks ?? []} steps={run.output?.steps ?? []} />
            {run.status === 'failed' && can('automation.manage') ? (
              <Button type="button" variant="outline" size="sm" disabled={retry.isPending} onClick={() => retry.mutate(run.id)}>
                <RotateCw aria-hidden />
                {copy.retry}
              </Button>
            ) : null}
          </li>
        ))}
      </ul>
      <RefreshFailed query={query} />
      {query.hasNextPage ? (
        <Button type="button" variant="outline" size="sm" disabled={query.isFetchingNextPage} onClick={() => void query.fetchNextPage()}>
          <ChevronDown aria-hidden />
          {dict.common.loadMore}
        </Button>
      ) : null}
    </div>
  )
}

function StepGlyph({ action }: { action: string }) {
  return <Glyph icon={actionIcon(action)} className="size-4 shrink-0" />
}

function StatusGlyph({ status }: { status: string }) {
  return <Glyph icon={statusIcon(status)} className="size-3 shrink-0" />
}
