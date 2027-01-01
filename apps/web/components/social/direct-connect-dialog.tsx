'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { Field, FormError } from '@/components/common/field'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { contentApi } from '@/lib/api/content-endpoints'
import { contentKeys } from '@/lib/api/content-keys'
import { focusFirstInvalid } from '@/lib/forms/focus-invalid'
import type { ConnectCallback } from '@/lib/api/content-schemas'
import { providerLabel } from '@/lib/composer/capabilities'
import { validationDetails } from '@/lib/composer/errors'
import { fieldText } from '@/lib/i18n/field-text'
import { errorHeadline } from '@/lib/errors'
import { useLeft } from '@/lib/hooks/use-left'
import { brandToShow, CONNECT_MUTATION, DIRECT_CONNECT_FIELDS, isSafeAuthorizeUrl, missingFields, type DirectProvider, type Reconnect } from '@/lib/pages/social'
import { useWorkspaceStore } from '@/lib/stores/workspace-store'

import { Candidates } from './callback-view'
import { ConnectBrand, useBrandOpen } from './connect-brand'

/** LINE, Bluesky, Mastodon and Buffer do not start from a plain OAuth redirect: they need a few values first. */
export function DirectConnectDialog({ provider, brandId, reconnect, onClose }: { provider: DirectProvider | null; brandId: string; reconnect?: Reconnect; onClose: () => void }) {
  const { dict, t } = useI18n()
  return (
    <Dialog open={provider !== null} onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-md">
        {provider ? (
          <>
            <DialogHeader>
              <DialogTitle>{t(dict.socialAccounts.connect.button, { platform: providerLabel(provider, dict) })}</DialogTitle>
              <DialogDescription>{dict.directConnect.help[provider]}</DialogDescription>
            </DialogHeader>
            <ConnectForm key={provider} provider={provider} initialBrandId={brandId} reconnect={reconnect} onDone={onClose} />
          </>
        ) : null}
      </DialogContent>
    </Dialog>
  )
}

function ConnectForm({ provider, initialBrandId, reconnect, onDone }: { provider: DirectProvider; initialBrandId: string; reconnect?: Reconnect; onDone: () => void }) {
  const { dict, t } = useI18n()
  const { workspaceId, setBrand, brands } = useApp()
  const queryClient = useQueryClient()
  const copy = dict.directConnect
  const [brandId, setBrandId] = useState(initialBrandId)
  const brandOpen = useBrandOpen(brandId)
  const archived = !brandOpen && brands.some((brand) => brand.id === brandId)
  // Secrets live only in this component and vanish when the dialog closes.
  const [values, setValues] = useState<Record<string, string>>({})
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [failure, setFailure] = useState<string | null>(null)
  // What a Buffer key offers: the channels to choose from, in the same list the sign-in of other platforms ends at.
  const [offered, setOffered] = useState<ConnectCallback | null>(null)
  const value = (name: string) => (values[name] ?? '').trim()

  const closed = useLeft()

  const connect = useMutation({
    mutationKey: CONNECT_MUTATION,
    gcTime: 0,
    mutationFn: async () => {
      const api = contentApi.socialAccounts
      if (provider === 'mastodon') return { redirect: await api.connectMastodon(workspaceId, { brand_id: brandId, instance: value('instance') }) }
      if (provider === 'buffer_ig') return { redirect: null, offered: await api.connectBuffer(workspaceId, { brand_id: brandId, api_key: value('api_key') }) }
      if (provider === 'line_oa') await api.connectLine(workspaceId, { brand_id: brandId, channel_id: value('channel_id'), channel_secret: value('channel_secret') })
      else await api.connectBluesky(workspaceId, { brand_id: brandId, handle: value('handle'), app_password: value('app_password'), ...(value('server') ? { server: value('server') } : {}) })
      return { redirect: null }
    },
    onSuccess: async ({ redirect, offered: channels }) => {
      if (channels) {
        setOffered(channels)
        return
      }
      if (redirect) {
        // Closed meanwhile: leaving the page now would come out of nowhere.
        if (closed.current) return
        if (!isSafeAuthorizeUrl(redirect.authorize_url)) {
          setFailure(dict.states.errorTitle)
          return
        }
        toast.info(t(dict.socialAccounts.connect.redirecting, { platform: providerLabel(provider, dict) }))
        window.location.assign(redirect.authorize_url)
        return
      }
      toast.success(copy.connected)
      // Closed meanwhile: the person may be looking at another brand or have another dialog open by now.
      const show = closed.current ? null : brandToShow(useWorkspaceStore.getState().brandId, [brandId])
      if (show) setBrand(show)
      await queryClient.invalidateQueries({ queryKey: contentKeys.socialAccountsRoot(workspaceId) })
      if (!closed.current) onDone()
    },
    // Secrets are dropped as soon as the request is over, whatever its outcome.
    onSettled: (): void => {
      setValues((current) => Object.fromEntries(Object.entries(current).filter(([name]) => !DIRECT_CONNECT_FIELDS[provider].some((field) => field.name === name && field.secret))))
      connect.reset()
    },
    onError: (error) => {
      setErrors(Object.fromEntries(Object.entries(validationDetails(error)).map(([name, message]) => [name, fieldText(message, dict)])))
      setFailure(errorHeadline(error, dict))
    },
  })

  if (offered) return <Candidates result={offered} onDone={onDone} />

  return (
    <form
      noValidate
      className="grid gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        setFailure(null)
        const missing = missingFields(provider, values)
        setErrors(Object.fromEntries(missing.map((name) => [name, dict.validation.required])))
        if (missing.length > 0) focusFirstInvalid(event.currentTarget)
        else if (brandOpen) connect.mutate()
      }}
    >
      {/* Another account would be added as a new one, and the broken one would stay as it is. */}
      <p className="rounded-md border border-border bg-muted/50 px-3 py-2 text-sm">
        {reconnect ? t(provider === 'mastodon' ? dict.platformApps.reconnectLogin : dict.platformApps.reconnectValues, { account: reconnect.name }) : dict.socialAccounts.modeHint}
      </p>
      <FormError message={failure ?? (archived ? dict.statusReasons.brand_inactive : null)} />
      <ConnectBrand brandId={brandId} onChange={reconnect ? undefined : setBrandId} disabled={connect.isPending} />
      {DIRECT_CONNECT_FIELDS[provider].map((field) => (
        <Field key={field.name} label={copy.fields[field.name]} error={errors[field.name]} required={field.required} optional={!field.required}>
          {(control) => (
            <Input
              {...control}
              type={field.secret ? 'password' : 'text'}
              autoComplete="off"
              spellCheck={false}
              placeholder={field.placeholder}
              value={values[field.name] ?? ''}
              onChange={(event) => setValues((current) => ({ ...current, [field.name]: event.target.value }))}
            />
          )}
        </Field>
      ))}
      <Button type="submit" disabled={connect.isPending || !brandOpen} aria-busy={connect.isPending} className="justify-self-end">
        {connect.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
        {copy.submit}
      </Button>
    </form>
  )
}
