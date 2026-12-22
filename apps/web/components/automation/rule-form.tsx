'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { Field, FormError } from '@/components/common/field'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Textarea } from '@/components/ui/textarea'
import { ACTIONS, automationApi, OPERATORS, THRESHOLD_METRICS, TRIGGERS, type Action, type Automation, type Condition, type ConditionField, type Trigger } from '@/lib/api/automation'
import { useSocialAccounts } from '@/lib/api/content-hooks'
import { errorMessage } from '@/lib/errors'
import { intlLocale } from '@/lib/i18n'
import { newCondition, ruleProblem, toDraft, toRule, type RuleDraft } from '@/lib/pages/automation'

export function RuleForm({ rule, onDone, onSecret }: { rule: Automation | null; onDone: () => void; onSecret: (rule: Automation) => void }) {
  const { dict, locale } = useI18n()
  const copy = dict.automationPage
  const { workspaceId, brands, selectedBrand, can } = useApp()
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<RuleDraft>(() => toDraft(rule, selectedBrand?.id ?? brands[0]?.id ?? ''))
  const [problem, setProblem] = useState<string | null>(null)
  const patch = (value: Partial<RuleDraft>) => setDraft((current) => ({ ...current, ...value }))
  const accounts = useSocialAccounts(workspaceId, draft.brandId || undefined, can('social_accounts.read') && Boolean(draft.brandId))
  const webhooks = useQuery({ queryKey: ['workspaces', workspaceId, 'automation-webhooks'], queryFn: () => automationApi.webhooks(workspaceId) })
  const brandHooks = (webhooks.data ?? []).filter((hook) => hook.brand_id === draft.brandId)

  const save = useMutation({
    gcTime: 0,
    mutationFn: async () => {
      const body = toRule(draft)
      const saved = rule ? await automationApi.replace(workspaceId, rule.id, body) : await automationApi.create(workspaceId, body)
      if (saved.webhook_secret) onSecret(saved)
    },
    onSuccess: async () => {
      toast.success(copy.saved)
      await queryClient.invalidateQueries({ queryKey: ['workspaces', workspaceId, 'automations'] })
      onDone()
    },
  })

  // 2023-12-31 was a Sunday, matching weekday 0.
  const weekday = (day: number) => new Intl.DateTimeFormat(intlLocale(locale), { weekday: 'short', timeZone: 'UTC' }).format(new Date(Date.UTC(2023, 11, 31 + day)))
  const setCondition = (index: number, value: Condition) => patch({ conditions: draft.conditions.map((condition, i) => (i === index ? value : condition)) })
  const setAction = (index: number, value: Partial<Action>) => patch({ actions: draft.actions.map((action, i) => (i === index ? { ...action, ...value } : action)) })

  return (
    <form
      noValidate
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        const found = ruleProblem(draft)
        setProblem(found ? copy.problems[found] : null)
        if (!found) save.mutate()
      }}
    >
      <FormError message={problem ?? (save.isError ? errorMessage(save.error, dict) : null)} />
      <Field label={copy.brand} required>
        {(control) => (
          <NativeSelect {...control} className="w-full" value={draft.brandId} disabled={rule !== null} onChange={(event) => patch({ brandId: event.target.value, actions: [{ type: 'create_draft' }] })}>
            {brands.map((brand) => (
              <NativeSelectOption key={brand.id} value={brand.id}>
                {brand.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
      <Field label={copy.name} required>
        {(control) => <Input {...control} value={draft.name} maxLength={120} onChange={(event) => patch({ name: event.target.value })} />}
      </Field>
      <Field label={copy.description} optional>
        {(control) => <Input {...control} value={draft.description} maxLength={2000} onChange={(event) => patch({ description: event.target.value })} />}
      </Field>
      <Field label={copy.when} required>
        {(control) => (
          <NativeSelect {...control} className="w-full" value={draft.trigger} onChange={(event) => patch({ trigger: event.target.value as Trigger })}>
            {TRIGGERS.map((value) => (
              <NativeSelectOption key={value} value={value}>
                {copy.triggers[value]}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
      {draft.trigger === 'scheduled_time' ? (
        <>
          <Field label={copy.time} hint={copy.timeHint}>
            {(control) => <Input {...control} type="time" value={draft.time} onChange={(event) => patch({ time: event.target.value })} />}
          </Field>
          <fieldset className="flex flex-wrap gap-3 text-sm">
            <legend className="mb-1 text-sm font-medium">{copy.weekdays}</legend>
            {[1, 2, 3, 4, 5, 6, 0].map((day) => (
              <label key={day} className="flex items-center gap-1.5">
                <input type="checkbox" className="size-4 accent-[var(--primary)]" checked={draft.weekdays.includes(day)} onChange={(event) => patch({ weekdays: event.target.checked ? [...draft.weekdays, day] : draft.weekdays.filter((value) => value !== day) })} />
                {weekday(day)}
              </label>
            ))}
            <p className="w-full text-xs text-muted-foreground">{copy.everyDay}</p>
          </fieldset>
        </>
      ) : null}
      {draft.trigger === 'deadline_approaching' || draft.trigger === 'token_expiring' ? (
        <Field label={copy.daysBefore}>{(control) => <Input {...control} type="number" min={0} max={60} value={draft.daysBefore} onChange={(event) => patch({ daysBefore: event.target.value })} />}</Field>
      ) : null}
      {draft.trigger === 'engagement_threshold' ? (
        <div className="grid gap-3 sm:grid-cols-3">
          <Field label={copy.metric}>
            {(control) => (
              <NativeSelect {...control} className="w-full" value={draft.metric} onChange={(event) => patch({ metric: event.target.value })}>
                {THRESHOLD_METRICS.map((value) => (
                  <NativeSelectOption key={value} value={value}>
                    {value === 'engagement_rate' ? copy.engagementRate : dict.analyticsPage.metrics[value]}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            )}
          </Field>
          <Field label={copy.atLeast}>{(control) => <Input {...control} type="number" min={0} step="any" value={draft.atLeast} onChange={(event) => patch({ atLeast: event.target.value })} />}</Field>
          <Field label={copy.windowDays}>{(control) => <Input {...control} type="number" min={1} max={90} value={draft.windowDays} onChange={(event) => patch({ windowDays: event.target.value })} />}</Field>
        </div>
      ) : null}
      {draft.trigger === 'webhook_received' ? <p className="text-sm text-muted-foreground">{copy.webhookNote}</p> : null}

      <fieldset className="grid gap-2">
        <legend className="mb-1 text-sm font-medium">{copy.conditions}</legend>
        <p className="text-xs text-muted-foreground">{copy.conditionsHint}</p>
        {draft.conditions.map((condition, index) =>
          condition.any ? (
            <p key={index} className="rounded-md border border-border p-2 text-xs text-muted-foreground">{copy.anyGroup}</p>
          ) : (
            <div key={index} className="grid gap-2 rounded-md border border-border p-2 sm:grid-cols-[1fr_1fr_1fr_auto]">
              <NativeSelect aria-label={copy.field} value={condition.field} onChange={(event) => setCondition(index, newCondition(event.target.value as ConditionField))}>
                {Object.keys(OPERATORS).map((field) => (
                  <NativeSelectOption key={field} value={field}>
                    {(copy.fields as Record<string, string>)[field]}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
              <NativeSelect aria-label={copy.operator} value={condition.op} onChange={(event) => setCondition(index, { ...condition, op: event.target.value })}>
                {(OPERATORS[condition.field as ConditionField] ?? []).map((op) => (
                  <NativeSelectOption key={op} value={op}>
                    {(copy.operators as Record<string, string>)[op]}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
              <Input
                aria-label={copy.value}
                type={condition.field === 'time' ? 'time' : condition.field === 'date' && condition.op !== 'weekday_is' ? 'date' : condition.field === 'budget_remaining' || condition.op === 'weekday_is' ? 'number' : 'text'}
                placeholder={condition.op === 'weekday_is' ? copy.weekdayNumber : undefined}
                value={condition.value}
                onChange={(event) => setCondition(index, { ...condition, value: event.target.value })}
              />
              <Button type="button" variant="ghost" size="icon-sm" aria-label={copy.removeCondition} onClick={() => patch({ conditions: draft.conditions.filter((_, i) => i !== index) })}>
                <Trash2 aria-hidden />
              </Button>
            </div>
          ),
        )}
        <Button type="button" variant="outline" size="sm" className="justify-self-start" onClick={() => patch({ conditions: [...draft.conditions, newCondition('tag')] })}>
          <Plus aria-hidden />
          {copy.addCondition}
        </Button>
      </fieldset>

      <fieldset className="grid gap-3">
        <legend className="mb-1 text-sm font-medium">{copy.then}</legend>
        {draft.actions.map((action, index) => (
          <div key={index} className="grid gap-2 rounded-md border border-border p-3">
            <div className="flex gap-2">
              <NativeSelect aria-label={copy.action} className="w-full" value={action.type} onChange={(event) => setAction(index, { type: event.target.value })}>
                {ACTIONS.map((value) => (
                  <NativeSelectOption key={value} value={value}>
                    {copy.actions[value]}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
              <Button type="button" variant="ghost" size="icon-sm" aria-label={copy.removeAction} disabled={draft.actions.length === 1} onClick={() => patch({ actions: draft.actions.filter((_, i) => i !== index) })}>
                <Trash2 aria-hidden />
              </Button>
            </div>
            {action.type === 'create_reminder' ? (
              <label className="grid gap-1 text-xs">
                {copy.daysBefore}
                <Input type="number" min={0} max={60} value={action.days_before ?? 1} onChange={(event) => setAction(index, { days_before: Number(event.target.value) })} />
              </label>
            ) : null}
            {action.type === 'create_draft' || action.type === 'update_post' || action.type === 'create_reminder' ? (
              <label className="grid gap-1 text-xs">
                {copy.template}
                <Textarea rows={3} maxLength={2000} value={action.template ?? ''} placeholder="{{title}} {{url}}" onChange={(event) => setAction(index, { template: event.target.value })} />
              </label>
            ) : null}
            {action.type === 'create_draft' ? (
              <label className="flex items-center gap-2 text-sm">
                <input type="checkbox" className="size-4 accent-[var(--primary)]" checked={action.use_ai ?? false} onChange={(event) => setAction(index, { use_ai: event.target.checked })} />
                {copy.useAi}
              </label>
            ) : null}
            {/* Only an article brings a picture; a value saved earlier stays visible whatever the trigger is now. */}
            {action.type === 'create_draft' && (draft.trigger.startsWith('article_') || action.attach_picture) ? (
              <div className="grid gap-0.5">
                <label className="flex items-center gap-2 text-sm">
                  <input type="checkbox" className="size-4 accent-[var(--primary)]" checked={action.attach_picture ?? false} aria-describedby={`picture-hint-${index}`} onChange={(event) => setAction(index, { attach_picture: event.target.checked })} />
                  {copy.attachPicture}
                </label>
                <p id={`picture-hint-${index}`} className="ps-6 text-xs text-muted-foreground">{copy.attachPictureHint}</p>
              </div>
            ) : null}
            {(action.type === 'create_draft' || action.type === 'create_reminder') && (accounts.data?.length ?? 0) > 0 ? (
              <fieldset className="flex flex-wrap gap-3 text-sm">
                <legend className="mb-1 text-xs">{copy.accounts}</legend>
                {accounts.data?.map((account) => (
                  <label key={account.id} className="flex items-center gap-1.5">
                    <input
                      type="checkbox"
                      className="size-4 accent-[var(--primary)]"
                      checked={action.account_ids?.includes(account.id) ?? false}
                      onChange={(event) => setAction(index, { account_ids: event.target.checked ? [...(action.account_ids ?? []), account.id] : (action.account_ids ?? []).filter((id) => id !== account.id) })}
                    />
                    <bdi>{account.display_name}</bdi>
                  </label>
                ))}
              </fieldset>
            ) : null}
            {action.type === 'send_notification' ? (
              <label className="grid gap-1 text-xs">
                {copy.message}
                <Input maxLength={500} value={action.message ?? ''} onChange={(event) => setAction(index, { message: event.target.value })} />
              </label>
            ) : null}
            {action.type === 'call_webhook' ? (
              <NativeSelect aria-label={copy.webhook} className="w-full" value={action.webhook_id ?? ''} onChange={(event) => setAction(index, { webhook_id: event.target.value })}>
                <NativeSelectOption value="">{brandHooks.length === 0 ? copy.noWebhooks : copy.pickWebhook}</NativeSelectOption>
                {brandHooks.map((hook) => (
                  <NativeSelectOption key={hook.id} value={hook.id}>
                    {hook.name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            ) : null}
          </div>
        ))}
        <Button type="button" variant="outline" size="sm" className="justify-self-start" disabled={draft.actions.length >= 10} onClick={() => patch({ actions: [...draft.actions, { type: 'send_notification' }] })}>
          <Plus aria-hidden />
          {copy.addAction}
        </Button>
      </fieldset>
      <Field label={copy.maxPerHour}>{(control) => <Input {...control} type="number" min={1} max={10000} value={draft.maxPerHour} onChange={(event) => patch({ maxPerHour: event.target.value })} />}</Field>
      {rule === null ? (
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-4 accent-[var(--primary)]" checked={draft.paused} onChange={(event) => patch({ paused: event.target.checked })} />
          {copy.startPaused}
        </label>
      ) : null}
      <Button type="submit" disabled={save.isPending || !draft.brandId} aria-busy={save.isPending} className="justify-self-end">
        {save.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
        {dict.common.save}
      </Button>
    </form>
  )
}
