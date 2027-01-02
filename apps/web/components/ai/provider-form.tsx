'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { Field, FormError } from '@/components/common/field'
import { Waiting } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { AI_PROVIDER_TYPES, aiApi, type AiProvider, type AiProviderType } from '@/lib/api/ai'
import { errorHeadline, splitDetails } from '@/lib/errors'
import { useRevealProblem } from '@/lib/hooks/use-reveal-problem'
import { MAX_MODELS, needsBaseUrl, providerBody, providerDetailField, providerProblem, toModelRows, toModels, type ModelRow } from '@/lib/pages/ai'

export function ProviderForm({ provider, onDone }: { provider: AiProvider | null; onDone: () => void }) {
  const { dict } = useI18n()
  const copy = dict.aiPage
  const { workspaceId } = useApp()
  const queryClient = useQueryClient()
  const [type, setType] = useState<AiProviderType>((provider?.provider as AiProviderType) ?? 'openai')
  const [name, setName] = useState(provider?.name ?? '')
  const [baseUrl, setBaseUrl] = useState(provider?.base_url ?? '')
  // The key is held only while the form is open.
  const [apiKey, setApiKey] = useState('')
  const [rows, setRows] = useState<ModelRow[]>(() => (provider && provider.models.length > 0 ? toModelRows(provider.models) : [{ name: '', input: '', output: '' }]))
  const [defaultModel, setDefaultModel] = useState(provider?.default_model ?? '')
  const [isDefault, setIsDefault] = useState(provider?.is_default ?? false)
  const [enabled, setEnabled] = useState(provider?.enabled ?? true)
  const [problem, setProblem] = useState<ReturnType<typeof providerProblem>>(null)

  const save = useMutation({
    gcTime: 0,
    mutationFn: async () => {
      const { models } = toModels(rows)
      const body = providerBody({
        name: name.trim(),
        // Official services use their own address; the server refuses one.
        ...(needsBaseUrl(type) ? { base_url: baseUrl.trim() } : {}),
        api_key: apiKey.trim(),
        models,
        default_model: models.some((model) => model.name === defaultModel) ? defaultModel : (models[0]?.name ?? ''),
        is_default: isDefault,
        enabled,
      })
      if (provider) await aiApi.updateProvider(workspaceId, provider.id, body)
      else await aiApi.createProvider(workspaceId, { ...body, provider: type })
    },
    onSuccess: async () => {
      setApiKey('')
      toast.success(copy.saved)
      await queryClient.invalidateQueries({ queryKey: ['workspaces', workspaceId, 'ai'] })
      onDone()
    },
  })

  const submit = (event: React.FormEvent) => {
    event.preventDefault()
    const found = providerProblem({ name, rows, type, baseUrl, apiKey, isNew: !provider })
    setProblem(found)
    save.reset()
    if (!found) save.mutate()
  }
  const server = splitDetails(save.error, providerDetailField, dict)
  const errors: Record<string, string> = problem ? { [problem.field]: problem.problem === 'tooLong' ? dict.errors.fields.tooLong : copy[problem.problem] } : server.fields
  // A reason that belongs to no field stands beside the save button.
  const general = !save.isError || (Object.keys(server.fields).length > 0 && server.other.length === 0) ? null : [errorHeadline(save.error, dict), ...server.other].join(' ')
  const formRef = useRevealProblem(problem, save.error)
  const marked = (field: string) => (errors[field] ? { 'aria-invalid': true, 'aria-describedby': `provider-${field}` } : {})
  const reason = (field: string) =>
    errors[field] ? (
      <span id={`provider-${field}`} className="text-sm text-destructive">
        {errors[field]}
      </span>
    ) : null
  const setRow = (index: number, patch: Partial<ModelRow>) => setRows((current) => current.map((row, i) => (i === index ? { ...row, ...patch } : row)))

  return (
    <form method="post" ref={formRef} noValidate className="grid gap-4" onSubmit={submit}>
      <Field label={copy.type} required>
        {(control) => (
          <NativeSelect {...control} className="w-full" value={type} disabled={provider !== null} onChange={(event) => {
              setType(event.target.value as AiProviderType)
              // The key of one provider must not go to another.
              setApiKey('')
            }}
          >
            {AI_PROVIDER_TYPES.map((value) => (
              <NativeSelectOption key={value} value={value}>
                {copy.types[value]}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
      <Field label={copy.name} required error={errors.name}>
        {(control) => <Input {...control} value={name} maxLength={80} onChange={(event) => setName(event.target.value)} />}
      </Field>
      {needsBaseUrl(type) ? (
        <Field label={copy.baseUrl} hint={copy.baseUrlHint} required error={errors.baseUrl}>
          {(control) => <Input {...control} type="url" value={baseUrl} onChange={(event) => setBaseUrl(event.target.value)} />}
        </Field>
      ) : null}
      <Field label={copy.apiKey} hint={provider?.has_api_key ? copy.keySet : copy.keyHint} error={errors.apiKey}>
        {(control) => <Input {...control} type="password" autoComplete="off" spellCheck={false} value={apiKey} onChange={(event) => setApiKey(event.target.value)} />}
      </Field>
      <fieldset className="grid gap-3">
        <legend className="mb-1 text-sm font-medium">{copy.models}</legend>
        <p className="text-xs text-muted-foreground">{copy.priceHint}</p>
        {rows.map((row, index) => (
          <div key={index} className="grid gap-2 rounded-md border border-border p-3 sm:grid-cols-[minmax(0,1fr)_7rem_7rem_auto] sm:items-start">
            <label className="grid gap-1 text-xs">
              {copy.modelName}
              <Input {...marked(`model.${index}`)} value={row.name} maxLength={100} spellCheck={false} onChange={(event) => setRow(index, { name: event.target.value })} />
              {reason(`model.${index}`)}
            </label>
            <label className="grid gap-1 text-xs">
              {copy.inputPrice}
              <Input {...marked(`input.${index}`)} type="number" min={0} step="any" value={row.input} onChange={(event) => setRow(index, { input: event.target.value })} />
              {reason(`input.${index}`)}
            </label>
            <label className="grid gap-1 text-xs">
              {copy.outputPrice}
              <Input {...marked(`output.${index}`)} type="number" min={0} step="any" value={row.output} onChange={(event) => setRow(index, { output: event.target.value })} />
              {reason(`output.${index}`)}
            </label>
            <Button type="button" variant="ghost" size="icon-sm" className="sm:mt-6" aria-label={copy.removeModel} disabled={rows.length === 1} onClick={() => setRows((current) => current.filter((_, i) => i !== index))}>
              <Trash2 aria-hidden />
            </Button>
          </div>
        ))}
        <Button type="button" variant="outline" size="sm" className="justify-self-start" disabled={rows.length >= MAX_MODELS} onClick={() => setRows((current) => [...current, { name: '', input: '', output: '' }])}>
          <Plus aria-hidden />
          {copy.addModel}
        </Button>
      </fieldset>
      <Field label={copy.defaultModel}>
        {(control) => (
          <NativeSelect {...control} className="w-full" value={defaultModel} onChange={(event) => setDefaultModel(event.target.value)}>
            {toModels(rows).models.map((model) => (
              <NativeSelectOption key={model.name} value={model.name}>
                {model.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" checked={isDefault} onChange={(event) => setIsDefault(event.target.checked)} className="size-4 accent-[var(--primary)]" />
        {copy.isDefault}
      </label>
      <label className="flex items-center gap-2 text-sm">
        <input type="checkbox" checked={enabled} onChange={(event) => setEnabled(event.target.checked)} className="size-4 accent-[var(--primary)]" />
        {copy.enabled}
      </label>
      <FormError message={general} />
      <Button type="submit" disabled={save.isPending} aria-busy={save.isPending} className="justify-self-end">
        <Waiting pending={save.isPending}>{dict.common.save}</Waiting>
      </Button>
    </form>
  )
}
