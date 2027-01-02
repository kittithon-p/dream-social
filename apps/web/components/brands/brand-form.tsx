'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Lock, X } from 'lucide-react'
import { useRouter } from 'next/navigation'
import { useEffect, useRef, useState } from 'react'
import { Controller, useForm, useWatch, type Control, type FieldPath } from 'react-hook-form'
import { toast } from 'sonner'

import { BottomBar } from '@/components/common/bottom-bar'
import { Field, FormError } from '@/components/common/field'
import { TimezoneSelect } from '@/components/common/timezone-select'
import { useApp } from '@/components/app/app-context'
import { Waiting } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { takeOver } from '@/lib/api/query-state'
import type { Brand } from '@/lib/api/schemas'
import { applyFieldErrors, errorHeadline, errorMessage } from '@/lib/errors'
import { resetKeepingTyped } from '@/lib/forms/keep-typed'
import {
  BRAND_FORM_FIELDS,
  brandFormToInput,
  brandToFormValues,
  createBrandSchema,
  defaultBrandValues,
  slugify,
  type BrandFormOutput,
  type BrandFormValues,
} from '@/lib/forms/schemas'
import { useLeft } from '@/lib/hooks/use-left'
import { useRevealProblem } from '@/lib/hooks/use-reveal-problem'
import { beforeLeaving } from '@/lib/unsaved'
import { useUnsaved } from '@/lib/hooks/use-unsaved'
import { CONTENT_LANGUAGES, languageName } from '@/lib/i18n/language'
import { brandsUsingColor } from '@/lib/pages/brands'
import { cn } from '@/lib/utils'

type BrandPath = FieldPath<BrandFormValues>

function getError(errors: Record<string, unknown>, path: string): string | undefined {
  let node: unknown = errors
  for (const part of path.split('.')) {
    if (typeof node !== 'object' || node === null) return undefined
    node = (node as Record<string, unknown>)[part]
  }
  if (typeof node === 'object' && node !== null && 'message' in node) {
    const message = (node as { message?: unknown }).message
    return typeof message === 'string' ? message : undefined
  }
  return undefined
}

export function FormSection({ id, title, hint, children, className }: { id: string; title: string; hint?: string; children: React.ReactNode; className?: string }) {
  return (
    <section aria-labelledby={id} className={cn('grid gap-6 border-b border-border py-8 first:pt-0 last:border-b-0 lg:grid-cols-[16rem_minmax(0,1fr)]', className)}>
      <div className="space-y-1">
        <h2 id={id} className="font-semibold">
          {title}
        </h2>
        {hint ? <p className="text-sm text-muted-foreground">{hint}</p> : null}
      </div>
      <div className="grid min-w-0 gap-5">{children}</div>
    </section>
  )
}

function NumberInput({ control, name, ...rest }: { control: Control<BrandFormValues>; name: BrandPath } & Omit<React.ComponentProps<'input'>, 'name' | 'type' | 'value' | 'onChange'>) {
  return (
    <Controller
      control={control}
      name={name}
      render={({ field }) => (
        <Input
          {...rest}
          type="number"
          inputMode="numeric"
          name={field.name}
          ref={field.ref}
          onBlur={field.onBlur}
          className="tabular max-w-40"
          value={typeof field.value === 'number' && Number.isFinite(field.value) ? field.value : ''}
          onChange={(event) => field.onChange(event.target.value === '' ? Number.NaN : event.target.valueAsNumber)}
        />
      )}
    />
  )
}

function SwitchRow({ control, name, label, hint, disabled }: { control: Control<BrandFormValues>; name: BrandPath; label: string; hint?: string; disabled?: boolean }) {
  const id = `switch-${name.replace(/\./g, '-')}`
  return (
    <Controller
      control={control}
      name={name}
      render={({ field }) => (
        <div className="flex items-start justify-between gap-4 rounded-md border border-border px-4 py-3">
          <div className="space-y-0.5">
            <label htmlFor={id} className="text-sm font-medium">
              {label}
            </label>
            {hint ? (
              <p id={`${id}-hint`} className="text-xs text-muted-foreground">
                {hint}
              </p>
            ) : null}
          </div>
          <Switch
            id={id}
            ref={field.ref}
            checked={Boolean(field.value)}
            onCheckedChange={field.onChange}
            onBlur={field.onBlur}
            disabled={disabled}
            aria-describedby={hint ? `${id}-hint` : undefined}
          />
        </div>
      )}
    />
  )
}

export function BrandForm({ mode, brand, workspaceId, workspaceTimezone, readOnly }: { mode: 'create' | 'edit'; brand?: Brand; workspaceId: string; workspaceTimezone: string; readOnly: boolean }) {
  const { dict, t, locale } = useI18n()
  const router = useRouter()
  const left = useLeft()
  const queryClient = useQueryClient()
  const [formError, setFormError] = useState<string | null>(null)
  const [slugTouched, setSlugTouched] = useState(mode === 'edit')

  const form = useForm<BrandFormValues, unknown, BrandFormOutput>({
    resolver: zodResolver(createBrandSchema(dict)),
    defaultValues: brand ? brandToFormValues(brand) : defaultBrandValues(workspaceTimezone, locale),
    disabled: readOnly,
  })
  // The brand can change under the form, by a save here or by somebody else: fields nobody touched follow it, typed ones stay.
  const known = useRef(brand ? { at: brand.updated_at, values: brandToFormValues(brand) } : null)
  useEffect(() => {
    if (!brand || !known.current || known.current.at === brand.updated_at) return
    const values = brandToFormValues(brand)
    if (readOnly) form.reset(values)
    else resetKeepingTyped(form, known.current.values, values)
    known.current = { at: brand.updated_at, values }
  }, [brand, form, readOnly])
  const { errors, isDirty } = form.formState
  useUnsaved(isDirty && !readOnly)
  const err = (path: BrandPath) => getError(errors as Record<string, unknown>, path)
  const approvalMode = useWatch({ control: form.control, name: 'approval_policy.mode' })
  const viaApiKey = useWatch({ control: form.control, name: 'approval_policy.via_api_key' })
  const color = useWatch({ control: form.control, name: 'color' })
  const { brands } = useApp()
  const sharing = brandsUsingColor(brands.filter((other) => other.status === 'active'), color ?? '', brand?.id)

  // Archiving holds everything scheduled: say so before it is saved.
  const archiving = useWatch({ control: form.control, name: 'status' }) === 'archived' && brand?.status !== 'archived'
  const mutation = useMutation({
    mutationFn: ({ values }: { values: BrandFormOutput; typed: BrandFormValues }) =>
      mode === 'create'
        ? api.brands.create(workspaceId, brandFormToInput(values, 'create'))
        : api.brands.update(workspaceId, brand?.id ?? '', brandFormToInput(values, 'edit')),
    onSuccess: async (saved, { typed }) => {
      // Before the form takes the answer over: an older copy arriving in between would count as a change by somebody else.
      await takeOver(queryClient, queryKeys.brand(workspaceId, saved.id), saved)
      if (mode === 'edit') {
        const values = brandToFormValues(saved)
        resetKeepingTyped(form, typed, values)
        known.current = { at: saved.updated_at, values }
      } else {
        // Saved: nothing asks about it any more, however long the page of the new brand takes.
        resetKeepingTyped(form, typed, typed)
      }
      // The list refreshes on its own: waiting for it would leave a slow connection with no sign that the brand exists.
      void queryClient.invalidateQueries({ queryKey: queryKeys.brands(workspaceId) })
      if (mode === 'create') {
        toast.success(t(dict.brands.created, { name: saved.name }))
        if (!left.current) router.replace(`/brands/${saved.id}`)
      } else {
        toast.success(t(dict.brands.updated, { name: saved.name }))
      }
    },
    onError: (error) => {
      const { applied, unmatched } = applyFieldErrors(error, form.setError, BRAND_FORM_FIELDS, dict)
      const extra = Object.entries(unmatched).map(([key, message]) => `${key}: ${message}`).join(' · ')
      setFormError(applied && !extra ? null : [errorHeadline(error, dict), extra].filter(Boolean).join(' — '))
      if (!applied) toast.error(errorMessage(error, dict))
    },
  })

  // The form is locked until the answer is there, so the field a refusal is about can take the focus only afterwards.
  const formRef = useRevealProblem(null, isApiError(mutation.error) && mutation.error.status === 422 ? mutation.error : null)

  const nameField = form.register('name', {
    onChange: (event: React.ChangeEvent<HTMLInputElement>) => {
      if (!slugTouched) form.setValue('slug', slugify(event.target.value), { shouldValidate: form.formState.isSubmitted })
    },
  })

  return (
    <form
      method="post"
      ref={formRef}
      noValidate
      onSubmit={form.handleSubmit((values) => {
        setFormError(null)
        // A copy: the lists and groups of the form are changed in place.
        mutation.mutate({ values, typed: structuredClone(form.getValues()) })
      })}
    >
      {/* The page of the new brand opens with the answer, so nothing typed until then could be kept. */}
      <fieldset disabled={mode === 'create' && mutation.isPending} className="min-w-0 space-y-2">
        <FormError message={formError} />

        <FormSection id="brand-general" title={dict.brands.sections.general} hint={dict.brands.sections.generalHint}>
          <div className="grid gap-5 sm:grid-cols-2">
            <Field label={dict.brands.fields.name} error={err('name')} required>
              {(props) => <Input {...props} autoComplete="off" {...nameField} />}
            </Field>
            <Field label={dict.brands.fields.slug} hint={dict.brands.fields.slugHint} error={err('slug')} optional={mode === 'create'} required={mode === 'edit'}>
              {(props) => (
                <Input
                  {...props}
                  className="font-mono"
                  spellCheck={false}
                  autoCapitalize="none"
                  {...form.register('slug', { onChange: () => setSlugTouched(true) })}
                />
              )}
            </Field>
          </div>
          <Field
            label={dict.brands.fields.color}
            hint={
              <>
                {dict.brands.fields.colorHint}
                {sharing.length > 0 ? (
                  <span className="block text-warning-subtle-foreground">{t(dict.brandColor.shared, { brands: sharing.map((other) => other.name).join(', ') })}</span>
                ) : null}
              </>
            } error={err('color')} required>
            {(props) => (
              <div className="flex items-center gap-3">
                <Controller
                  control={form.control}
                  name="color"
                  render={({ field }) => (
                    <input
                      type="color"
                      aria-label={dict.brands.fields.color}
                      value={/^#[0-9A-Fa-f]{6}$/.test(field.value) ? field.value : '#354FCC'}
                      onChange={(event) => field.onChange(event.target.value.toUpperCase())}
                      disabled={field.disabled}
                      className="h-9 w-12 cursor-pointer rounded-md border border-input bg-transparent p-1 disabled:cursor-not-allowed"
                    />
                  )}
                />
                <Input {...props} className="max-w-32 font-mono uppercase" maxLength={7} spellCheck={false} {...form.register('color')} />
                <span className="hidden items-center gap-2 rounded-full border border-border px-2.5 py-1 text-xs sm:inline-flex" aria-hidden>
                  <span className="size-2.5 rounded-full" style={{ backgroundColor: /^#[0-9A-Fa-f]{6}$/.test(color) ? color : 'transparent' }} />
                  {form.getValues('name') || dict.brands.fields.name}
                </span>
              </div>
            )}
          </Field>
          <Field label={dict.brands.fields.description} error={err('description')} optional>
            {(props) => <Textarea {...props} rows={3} {...form.register('description')} />}
          </Field>
          <div className="grid gap-5 sm:grid-cols-2">
            <Field label={dict.brands.fields.timezone} error={err('timezone')} required>
              {(props) => (
                <Controller
                  control={form.control}
                  name="timezone"
                  render={({ field }) => (
                    <TimezoneSelect {...props} ref={field.ref} value={field.value} name={field.name} onBlur={field.onBlur} disabled={field.disabled} onChange={(event) => field.onChange(event.target.value)} />
                  )}
                />
              )}
            </Field>
            <Field label={dict.brands.fields.defaultLanguage} hint={dict.contentLanguage.hint} error={err('default_language')} required>
              {(props) => (
                <>
                  <Input {...props} list="content-languages" spellCheck={false} autoCapitalize="none" {...form.register('default_language')} />
                  <datalist id="content-languages">
                    {CONTENT_LANGUAGES.map((tag) => (
                      <option key={tag} value={tag} suppressHydrationWarning>
                        {languageName(tag, locale)}
                      </option>
                    ))}
                  </datalist>
                </>
              )}
            </Field>
          </div>
          {mode === 'edit' ? (
            <Field label={dict.brands.fields.status} hint={archiving ? dict.brands.archiveWarning : undefined} error={err('status')}>
              {(props) => (
                <NativeSelect {...props} className="w-full sm:w-60" {...form.register('status')}>
                  <NativeSelectOption value="active">{dict.common.active}</NativeSelectOption>
                  <NativeSelectOption value="archived">{dict.common.archived}</NativeSelectOption>
                </NativeSelect>
              )}
            </Field>
          ) : null}
        </FormSection>

        <FormSection id="brand-guidelines" title={dict.brands.sections.guidelines} hint={dict.brands.sections.guidelinesHint}>
          <Field label={dict.brands.fields.guidelines} error={err('guidelines')} optional>
            {(props) => <Textarea {...props} rows={6} {...form.register('guidelines')} />}
          </Field>
        </FormSection>

        <FormSection id="brand-ai" title={dict.brands.sections.ai} hint={dict.brands.sections.aiHint}>
          <Field label={dict.brands.fields.systemPrompt} hint={dict.brands.fields.systemPromptHint} error={err('ai_settings.system_prompt')} optional>
            {(props) => <Textarea {...props} rows={4} {...form.register('ai_settings.system_prompt')} />}
          </Field>
          <div className="grid gap-5 sm:grid-cols-2">
            <Field label={dict.brands.fields.toneOfVoice} error={err('ai_settings.tone_of_voice')} optional>
              {(props) => <Textarea {...props} rows={3} {...form.register('ai_settings.tone_of_voice')} />}
            </Field>
            <Field label={dict.brands.fields.targetAudience} error={err('ai_settings.target_audience')} optional>
              {(props) => <Textarea {...props} rows={3} {...form.register('ai_settings.target_audience')} />}
            </Field>
          </div>
          <Field label={dict.brands.fields.forbiddenWords} hint={dict.brands.fields.forbiddenWordsHint} error={err('ai_settings.forbidden_words')} optional>
            {(props) => <Textarea {...props} rows={3} {...form.register('ai_settings.forbidden_words')} />}
          </Field>
          <div className="grid gap-5 sm:grid-cols-2">
            <Field label={dict.brands.fields.hashtagRules} error={err('ai_settings.hashtag_rules')} optional>
              {(props) => <Textarea {...props} rows={3} {...form.register('ai_settings.hashtag_rules')} />}
            </Field>
            <Field label={dict.brands.fields.ctaRules} error={err('ai_settings.cta_rules')} optional>
              {(props) => <Textarea {...props} rows={3} {...form.register('ai_settings.cta_rules')} />}
            </Field>
            <Field label={dict.brands.fields.logoRules} error={err('ai_settings.logo_rules')} optional>
              {(props) => <Textarea {...props} rows={3} {...form.register('ai_settings.logo_rules')} />}
            </Field>
            <Field label={dict.brands.fields.contentGuidelines} error={err('ai_settings.content_guidelines')} optional>
              {(props) => <Textarea {...props} rows={3} {...form.register('ai_settings.content_guidelines')} />}
            </Field>
          </div>
          <div className="grid gap-5 sm:grid-cols-2">
            <Field label={dict.brands.fields.model} hint={dict.brands.fields.modelHint} error={err('ai_settings.model')} optional>
              {(props) => <Input {...props} className="font-mono" spellCheck={false} {...form.register('ai_settings.model')} />}
            </Field>
            <Field label={dict.brands.fields.monthlyBudget} hint={dict.brands.fields.monthlyBudgetHint} error={err('ai_settings.monthly_budget_usd')}>
              {(props) => <NumberInput {...props} control={form.control} name="ai_settings.monthly_budget_usd" min={0} step="any" />}
            </Field>
          </div>
        </FormSection>

        <FormSection id="brand-publishing" title={dict.brands.sections.publishing} hint={dict.brands.sections.publishingHint}>
          <div className="grid gap-5 sm:grid-cols-3">
            <Field label={dict.brands.fields.minInterval} hint={dict.brands.fields.minIntervalHint} error={err('publishing_rules.min_interval_minutes')} required>
              {(props) => <NumberInput {...props} control={form.control} name="publishing_rules.min_interval_minutes" min={0} max={10080} step={1} />}
            </Field>
            <Field label={dict.brands.fields.dailyLimit} hint={dict.brands.fields.dailyLimitHint} error={err('publishing_rules.daily_post_limit')} required>
              {(props) => <NumberInput {...props} control={form.control} name="publishing_rules.daily_post_limit" min={0} max={1000} step={1} />}
            </Field>
            <Field label={dict.brands.fields.reelsLead} hint={dict.brands.fields.reelsLeadHint} error={err('publishing_rules.reels_min_lead_minutes')} required>
              {(props) => <NumberInput {...props} control={form.control} name="publishing_rules.reels_min_lead_minutes" min={0} max={10080} step={1} />}
            </Field>
          </div>
          <div className="grid gap-3">
            <SwitchRow control={form.control} name="publishing_rules.duplicate_check" label={dict.brands.fields.duplicateCheck} disabled={readOnly} />
            <SwitchRow control={form.control} name="publishing_rules.block_expired_content" label={dict.brands.fields.blockExpired} disabled={readOnly} />
          </div>
        </FormSection>

        <FormSection id="brand-approval" title={dict.brands.sections.approval} hint={dict.brands.sections.approvalHint}>
          <fieldset className="grid gap-2" disabled={readOnly}>
            <legend className="mb-1.5 text-sm font-medium">{dict.brands.fields.approvalMode}</legend>
            <div className="grid gap-2 sm:grid-cols-3">
              {(['manual', 'risk_based', 'automatic'] as const).map((option) => (
                <label
                  key={option}
                  className={cn(
                    'flex cursor-pointer flex-col gap-1 rounded-md border p-3 text-sm transition-colors has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-ring has-[:disabled]:cursor-not-allowed',
                    approvalMode === option ? 'border-primary bg-accent text-accent-foreground' : 'border-border hover:bg-muted',
                  )}
                >
                  <span className="flex items-center gap-2 font-medium">
                    <input type="radio" value={option} className="size-4 accent-[var(--primary)]" {...form.register('approval_policy.mode')} />
                    {dict.brands.approvalModes[option]}
                  </span>
                  <span className={cn('text-xs', approvalMode === option ? 'text-accent-foreground/80' : 'text-muted-foreground')}>{dict.brands.approvalModeHints[option]}</span>
                </label>
              ))}
            </div>
            {err('approval_policy.mode') ? <p className="text-sm text-destructive">{err('approval_policy.mode')}</p> : null}
          </fieldset>
          <Field label={dict.brands.fields.approvalLevels} hint={dict.brands.fields.approvalLevelsHint} error={err('approval_policy.levels')} required>
            {(props) => <NumberInput {...props} control={form.control} name="approval_policy.levels" min={0} max={5} step={1} />}
          </Field>
          <fieldset className="grid gap-2" disabled={readOnly}>
            <legend className="mb-1.5 text-sm font-medium">{dict.brands.fields.viaApiKey}</legend>
            <div className="grid gap-2 sm:grid-cols-2">
              {(['approve', 'wait'] as const).map((option) => (
                <label
                  key={option}
                  className={cn(
                    'flex cursor-pointer flex-col gap-1 rounded-md border p-3 text-sm transition-colors has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-ring has-[:disabled]:cursor-not-allowed',
                    viaApiKey === option ? 'border-primary bg-accent text-accent-foreground' : 'border-border hover:bg-muted',
                  )}
                >
                  <span className="flex items-center gap-2 font-medium">
                    <input type="radio" value={option} className="size-4 accent-[var(--primary)]" {...form.register('approval_policy.via_api_key')} />
                    {dict.brands.viaApiKeyOptions[option]}
                  </span>
                  <span className={cn('text-xs', viaApiKey === option ? 'text-accent-foreground/80' : 'text-muted-foreground')}>{dict.brands.viaApiKeyHints[option]}</span>
                </label>
              ))}
            </div>
            {err('approval_policy.via_api_key') ? <p className="text-sm text-destructive">{err('approval_policy.via_api_key')}</p> : null}
          </fieldset>
          <div className="flex items-start justify-between gap-4 rounded-md border border-border bg-muted/50 px-4 py-3">
            <div className="space-y-0.5">
              <p id="ai-self-approval-label" className="flex items-center gap-2 text-sm font-medium">
                <Lock className="size-3.5 text-muted-foreground" aria-hidden />
                {dict.brands.fields.aiSelfApproval}
              </p>
              <p id="ai-self-approval-hint" className="text-xs text-muted-foreground">
                {dict.brands.fields.aiSelfApprovalHint}
              </p>
            </div>
            <Switch checked={false} disabled aria-labelledby="ai-self-approval-label" aria-describedby="ai-self-approval-hint" />
          </div>
          <SwitchRow
            control={form.control}
            name="approval_policy.require_different_approver"
            label={dict.brands.fields.requireDifferentApprover}
            hint={dict.brands.fields.requireDifferentApproverHint}
            disabled={readOnly}
          />
        </FormSection>

        {readOnly ? null : (
          <BottomBar className="gap-3">
            {mode === 'edit' && isDirty ? <p className="me-auto text-sm text-muted-foreground" role="status">{dict.brands.unsaved}</p> : null}
            <Button type="button" variant="outline" onClick={() => (mode === 'create' ? beforeLeaving(() => router.push('/brands')) : form.reset())} disabled={mutation.isPending || (mode === 'edit' && !isDirty)}>
              <X aria-hidden />
              {dict.common.cancel}
            </Button>
            <Button type="submit" disabled={mutation.isPending || (mode === 'edit' && !isDirty)} aria-busy={mutation.isPending}>
              <Waiting pending={mutation.isPending} label={dict.common.saving}>{mode === 'create' ? dict.brands.create : dict.common.saveChanges}</Waiting>
            </Button>
          </BottomBar>
        )}
      </fieldset>
    </form>
  )
}
