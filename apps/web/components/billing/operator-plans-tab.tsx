'use client'

import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Archive, Pencil, Plus } from 'lucide-react'
import { useId, useState } from 'react'
import { toast } from 'sonner'

import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { IconButton } from '@/components/common/icon-button'
import { ErrorState, LoadingState } from '@/components/common/states'
import { Kept } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { FEATURE_KEYS, LIMIT_KEYS, plansApi, type Plan, type PlanWorkspace } from '@/lib/api/plans'
import { unreadable } from '@/lib/api/query-state'
import { errorMessage } from '@/lib/errors'
import { useDebouncedValue } from '@/lib/hooks/use-debounced-value'

const plansKey = ['operator', 'plans'] as const

export function useOperatorPlans(enabled: boolean) {
  return useQuery({ queryKey: plansKey, queryFn: plansApi.list, enabled, retry: false })
}

export function OperatorPlansTab() {
  const { dict, t } = useI18n()
  const copy = dict.planPage.operator
  const query = useOperatorPlans(true)
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState<Plan | 'new' | null>(null)
  const [archiving, setArchiving] = useState<Plan | null>(null)
  const archive = useMutation({
    mutationFn: (code: string) => plansApi.archive(code),
    onSuccess: async () => {
      setArchiving(null)
      await queryClient.invalidateQueries({ queryKey: plansKey })
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  if (query.isPending) return <LoadingState rows={4} />
  if (unreadable(query)) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  return (
    <div className="max-w-3xl space-y-10">
      <section aria-labelledby="operator-plans" className="space-y-3">
        <h2 id="operator-plans" className="text-lg font-semibold">
          {copy.plans}
        </h2>
        <Button type="button" size="sm" onClick={() => setEditing('new')}>
          <Plus aria-hidden />
          {copy.newPlan}
        </Button>
        <ul className="divide-y divide-border rounded-lg border border-border bg-card">
          {query.data.map((plan) => (
            <li key={plan.code} className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm">
              <div className="min-w-0 flex-1">
                <p className="truncate font-medium">{plan.name}</p>
                <p className="font-mono text-xs text-muted-foreground">
                  {plan.code}
                  {plan.archived ? ` · ${copy.archived}` : ''}
                </p>
              </div>
              <IconButton label={`${copy.edit}: ${plan.name}`} icon={Pencil} onClick={() => setEditing(plan)} />
              {plan.archived ? null : <IconButton label={`${copy.archive}: ${plan.name}`} icon={Archive} onClick={() => setArchiving(plan)} />}
            </li>
          ))}
        </ul>
      </section>
      <Workspaces plans={query.data} />
      <Dialog open={editing !== null} onOpenChange={(open) => (open ? undefined : setEditing(null))}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{editing === 'new' ? copy.newPlan : copy.edit}</DialogTitle>
            <DialogDescription>{copy.formHint}</DialogDescription>
          </DialogHeader>
          {editing ? <PlanForm plan={editing === 'new' ? null : editing} onDone={() => setEditing(null)} /> : null}
        </DialogContent>
      </Dialog>
      <ConfirmDialog open={archiving !== null} onOpenChange={(open) => (open ? undefined : setArchiving(null))} title={copy.archiveTitle} description={t(copy.archiveBody, { name: archiving?.name ?? '' })} confirmLabel={copy.archive} pending={archive.isPending} onConfirm={() => archiving && archive.mutate(archiving.code)} />
    </div>
  )
}

function PlanForm({ plan, onDone }: { plan: Plan | null; onDone: () => void }) {
  const { dict } = useI18n()
  const copy = dict.planPage.operator
  const names = dict.planPage.limitNames as Record<string, string>
  const features = dict.planPage.featureNames as Record<string, string>
  const queryClient = useQueryClient()
  const id = useId()
  const [code, setCode] = useState(plan?.code ?? '')
  const [name, setName] = useState(plan?.name ?? '')
  const [priceId, setPriceId] = useState(plan?.price_id ?? '')
  const [limits, setLimits] = useState<Record<string, string>>(Object.fromEntries(LIMIT_KEYS.map((key) => [key, plan?.limits[key] === undefined ? '' : String(plan.limits[key])])))
  const [off, setOff] = useState<string[]>(FEATURE_KEYS.filter((key) => plan?.features[key] === false))
  const save = useMutation({
    mutationFn: () =>
      plansApi.save(code.trim(), {
        name: name.trim(),
        // An empty box means no limit, which is said by leaving the key out.
        limits: Object.fromEntries(Object.entries(limits).filter(([, value]) => value !== '').map(([key, value]) => [key, Number(value)])),
        features: Object.fromEntries(off.map((key) => [key, false])),
        price_id: priceId.trim() || undefined,
      }),
    onSuccess: async () => {
      toast.success(copy.saved)
      onDone()
      await queryClient.invalidateQueries({ queryKey: plansKey })
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  return (
    <form
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        if (code.trim() && name.trim()) save.mutate()
      }}
    >
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="grid gap-1.5">
          <Label htmlFor={`${id}-code`}>{copy.code}</Label>
          <Input id={`${id}-code`} dir="ltr" value={code} maxLength={40} pattern="[a-z0-9_-]+" required readOnly={plan !== null} onChange={(event) => setCode(event.target.value)} />
        </div>
        <div className="grid gap-1.5">
          <Label htmlFor={`${id}-name`}>{copy.name}</Label>
          <Input id={`${id}-name`} value={name} maxLength={80} required onChange={(event) => setName(event.target.value)} />
        </div>
      </div>
      <fieldset className="grid gap-3 sm:grid-cols-2">
        <legend className="mb-1 text-sm font-medium">{copy.limits}</legend>
        {LIMIT_KEYS.map((key) => (
          <div key={key} className="grid content-start gap-1">
            <Label htmlFor={`${id}-${key}`} className="text-xs font-normal">
              {names[key]}
            </Label>
            <Input id={`${id}-${key}`} type="number" min={0} step={key === 'ai_usd_per_month' ? '0.01' : '1'} value={limits[key]} placeholder={copy.noLimit} onChange={(event) => setLimits((current) => ({ ...current, [key]: event.target.value }))} />
          </div>
        ))}
      </fieldset>
      <fieldset className="grid gap-2">
        <legend className="mb-1 text-sm font-medium">{copy.features}</legend>
        {FEATURE_KEYS.map((key) => (
          <div key={key} className="flex items-center gap-2">
            <Checkbox id={`${id}-${key}`} checked={!off.includes(key)} onCheckedChange={(value) => setOff((current) => (value === true ? current.filter((entry) => entry !== key) : [...current, key]))} />
            <Label htmlFor={`${id}-${key}`} className="font-normal">
              {features[key]}
            </Label>
          </div>
        ))}
      </fieldset>
      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-price`}>{copy.priceId}</Label>
        <Input id={`${id}-price`} dir="ltr" value={priceId} maxLength={200} onChange={(event) => setPriceId(event.target.value)} />
      </div>
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onDone}>
          {dict.common.cancel}
        </Button>
        <Button type="submit" disabled={!code.trim() || !name.trim() || save.isPending}>
          {dict.common.save}
        </Button>
      </DialogFooter>
    </form>
  )
}

function Workspaces({ plans }: { plans: Plan[] }) {
  const { dict } = useI18n()
  const copy = dict.planPage.operator
  const [search, setSearch] = useState('')
  const q = useDebouncedValue(search.trim(), 300)
  const query = useQuery({ queryKey: ['operator', 'workspaces', q], queryFn: () => plansApi.workspaces(q), placeholderData: keepPreviousData })
  return (
    <section aria-labelledby="operator-workspaces" className="space-y-3">
      <h2 id="operator-workspaces" className="text-lg font-semibold">
        {copy.workspaces}
      </h2>
      <Input type="search" className="max-w-xs" value={search} placeholder={copy.search} aria-label={copy.search} onChange={(event) => setSearch(event.target.value)} />
      {query.isPending ? (
        <LoadingState rows={3} />
      ) : unreadable(query) ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : (
        <Kept busy={query.isPlaceholderData}>
          <ul className="divide-y divide-border rounded-lg border border-border bg-card">
            {query.data.map((workspace) => (
              <WorkspaceRow key={workspace.id} workspace={workspace} plans={plans} />
            ))}
          </ul>
        </Kept>
      )}
    </section>
  )
}

function WorkspaceRow({ workspace, plans }: { workspace: PlanWorkspace; plans: Plan[] }) {
  const { dict } = useI18n()
  const copy = dict.planPage.operator
  const queryClient = useQueryClient()
  const assign = useMutation({
    mutationFn: (code: string) => (code ? plansApi.assign(workspace.id, code) : plansApi.unassign(workspace.id)),
    onSuccess: async () => {
      toast.success(copy.saved)
      await queryClient.invalidateQueries({ queryKey: ['operator', 'workspaces'] })
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  return (
    <li className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm">
      <div className="min-w-0 flex-1 basis-52">
        <p dir="auto" className="truncate font-medium">{workspace.name}</p>
        <p className="text-xs text-muted-foreground">
          {workspace.plan.name || dict.planPage.noPlan}
          {workspace.subscription_status ? ` · ${(dict.planPage.statuses as Record<string, string>)[workspace.subscription_status] ?? workspace.subscription_status}` : ''}
        </p>
      </div>
      <NativeSelect aria-label={`${copy.override}: ${workspace.name}`} value={workspace.override_plan ?? ''} disabled={assign.isPending} onChange={(event) => assign.mutate(event.target.value)}>
        <NativeSelectOption value="">{copy.noOverride}</NativeSelectOption>
        {plans
          .filter((plan) => !plan.archived || plan.code === workspace.override_plan)
          .map((plan) => (
            <NativeSelectOption key={plan.code} value={plan.code}>
              {plan.name}
            </NativeSelectOption>
          ))}
      </NativeSelect>
    </li>
  )
}
