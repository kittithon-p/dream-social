'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { FormError } from '@/components/common/field'
import { LoadingState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { integrationsApi, SHEET_FIELDS, type Integration, type SheetField, type SheetPreview } from '@/lib/api/integrations'
import { errorMessage } from '@/lib/errors'
import { codeText } from '@/lib/i18n/server-text'
import { guessColumns, sheetConfig } from '@/lib/pages/integrations'

import { integrationsKey } from './integration-form'

export function SheetDialog({ integration, open, onClose }: { integration: Integration; open: boolean; onClose: () => void }) {
  const { dict } = useI18n()
  const copy = dict.integrationsPage.sheet
  return (
    <Dialog open={open} onOpenChange={(next) => (next ? undefined : onClose())}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{copy.title}</DialogTitle>
          <DialogDescription>{copy.intro}</DialogDescription>
        </DialogHeader>
        {open ? <Body integration={integration} onClose={onClose} /> : null}
      </DialogContent>
    </Dialog>
  )
}

function Body({ integration, onClose }: { integration: Integration; onClose: () => void }) {
  const { dict, t } = useI18n()
  const copy = dict.integrationsPage.sheet
  const { workspaceId } = useApp()
  const queryClient = useQueryClient()
  const [columns, setColumns] = useState<Partial<Record<SheetField, string>> | null>(null)
  const [existing, setExisting] = useState(false)
  const [missingChoice, setMissingChoice] = useState(false)
  const config = sheetConfig(integration.config)
  const refresh = () => queryClient.invalidateQueries({ queryKey: integrationsKey(workspaceId) })

  const preview = useMutation({
    mutationFn: async (mapping: Partial<Record<SheetField, string>> | null) => {
      // Saving a changed mapping pauses the source on the server, so only save when it really changed.
      if (mapping && JSON.stringify(mapping) !== JSON.stringify(config.columns ?? {})) {
        await integrationsApi.update(workspaceId, integration.id, { config: { ...config, columns: mapping } })
        await refresh()
      }
      return integrationsApi.preview(workspaceId, integration.id)
    },
    onSuccess: (result) => setColumns((current) => current ?? guessColumns(result.headers, config.columns)),
  })
  const activate = useMutation({
    mutationFn: () => integrationsApi.activate(workspaceId, integration.id, existing),
    onSuccess: async () => {
      toast.success(copy.activated)
      await refresh()
      onClose()
    },
  })
  const { mutate } = preview
  useEffect(() => mutate(null), [mutate])

  const data: SheetPreview | undefined = preview.data
  const mapping = columns ?? {}
  // The rows shown are only those of the saved mapping.
  const unsaved = JSON.stringify(mapping) !== JSON.stringify(config.columns ?? {})
  const ready = data !== undefined && data.missing_fields.length === 0 && !unsaved
  const failure = activate.error ?? preview.error

  return (
    <div className="grid min-w-0 gap-4 text-sm">
      <FormError message={failure ? errorMessage(failure, dict) : missingChoice ? copy.needKeyTitle : null} />
      {preview.isPending && !data ? <LoadingState rows={3} /> : null}
      {data ? (
        <fieldset className="grid gap-2 sm:grid-cols-2">
          <legend className="mb-1 font-medium">{copy.mapping}</legend>
          {SHEET_FIELDS.map((field) => (
            <label key={field} className="grid gap-1 text-xs">
              {copy.fields[field]}
              {field === 'key' || field === 'title' ? ' *' : ''}
              <NativeSelect
                className="w-full"
                value={mapping[field] ?? ''}
                onChange={(event) => {
                  const next = { ...mapping, [field]: event.target.value }
                  if (!event.target.value) delete next[field]
                  setColumns(next)
                }}
              >
                <NativeSelectOption value="">{copy.none}</NativeSelectOption>
                {data.headers.filter(Boolean).map((header) => (
                  <NativeSelectOption key={header} value={header}>
                    {header}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            </label>
          ))}
        </fieldset>
      ) : null}
      {data && !ready ? (
        <Button
          type="button"
          className="justify-self-start"
          disabled={preview.isPending}
          onClick={() => {
            const missing = !mapping.key || !mapping.title
            setMissingChoice(missing)
            if (!missing) preview.mutate(mapping)
          }}
        >
          {preview.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
          {copy.check}
        </Button>
      ) : null}
      {ready ? (
        <>
          <p role="status" className="font-medium">
            {t(copy.summary, { total: data.total, new: data.new, changed: data.changed, invalid: data.invalid })}
          </p>
          <div className="max-h-64 overflow-auto rounded-md border border-border">
            <table className="w-full text-xs">
              <thead>
                <tr className="border-b border-border [&>th]:px-2 [&>th]:py-1.5 [&>th]:text-start">
                  <th scope="col">{copy.row}</th>
                  <th scope="col">{copy.fields.title}</th>
                  <th scope="col">{copy.state}</th>
                </tr>
              </thead>
              <tbody className="[&_td]:px-2 [&_td]:py-1.5 [&_td]:align-top [&_tr]:border-b [&_tr]:border-border">
                {data.rows.map((row) => (
                  <tr key={row.row}>
                    <td className="tabular">{row.row}</td>
                    <td className="break-words">
                      <bdi>{row.title || row.key}</bdi>
                    </td>
                    <td>
                      {(copy.states as Record<string, string>)[row.state] ?? row.state}
                      {row.reason ? <span className="block text-destructive">{codeText(dict.errors.codes, row.reason, {}, dict) ?? row.reason}</span> : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {data.total > data.rows.length ? <p className="text-xs text-muted-foreground">{copy.firstRows}</p> : null}
          {integration.status === 'active' ? null : (
            <>
              {!integration.last_synced_at && data.drafts_if_import_existing > 0 ? (
                <fieldset className="grid gap-2">
                  <legend className="mb-1 font-medium">{copy.which}</legend>
                  <label className="flex items-center gap-2">
                    <input type="radio" name="import-existing" className="size-4 accent-[var(--primary)]" checked={!existing} onChange={() => setExisting(false)} />
                    {copy.later}
                  </label>
                  <label className="flex items-center gap-2">
                    <input type="radio" name="import-existing" className="size-4 accent-[var(--primary)]" checked={existing} onChange={() => setExisting(true)} />
                    {t(copy.existing, { count: data.drafts_if_import_existing })}
                  </label>
                  {existing ? <p className="text-xs text-muted-foreground">{t(copy.perCheck, { count: data.drafts_per_poll })}</p> : null}
                </fieldset>
              ) : null}
              <Button type="button" className="justify-self-end" disabled={activate.isPending} onClick={() => activate.mutate()}>
                {activate.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
                {copy.activate}
              </Button>
            </>
          )}
        </>
      ) : null}
    </div>
  )
}
