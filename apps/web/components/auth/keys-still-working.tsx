'use client'

import { Ban } from 'lucide-react'
import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'

import { FormError } from '@/components/common/field'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { api, type RemainingKeys } from '@/lib/api/endpoints'
import { errorMessage } from '@/lib/errors'

/** Shown after a password reset: whoever had the account may also have made a key. */
export function KeysStillWorking({ remaining }: { remaining: RemainingKeys }) {
  const { dict, t } = useI18n()
  const copy = dict.remainingKeys
  const [keys, setKeys] = useState(remaining.api_keys)
  const [selected, setSelected] = useState<string[]>([])
  const [revokedSome, setRevokedSome] = useState(false)
  const revoke = useMutation({
    mutationFn: (ids: string[]) => api.auth.revokeKeysAfterReset({ revoke_token: remaining.revoke_token, key_ids: ids }),
    meta: { skipAuthRedirect: true },
    onSuccess: (_result, ids) => {
      setKeys((current) => current.filter((key) => !ids.includes(key.id)))
      setSelected([])
      setRevokedSome(true)
    },
  })
  return (
    <section aria-labelledby="remaining-keys" className="space-y-3 rounded-lg border border-warning/30 bg-card p-4 text-sm">
      <h2 id="remaining-keys" className="font-semibold">
        {copy.title}
      </h2>
      <p className="text-muted-foreground">{copy.body}</p>
      <ul className="space-y-2">
        {keys.map((key) => (
          <li key={key.id}>
            <label className="flex items-start gap-2.5">
              <input
                type="checkbox"
                className="mt-1 size-4 accent-[var(--primary)]"
                checked={selected.includes(key.id)}
                onChange={(event) => setSelected((current) => (event.target.checked ? [...current, key.id] : current.filter((id) => id !== key.id)))}
              />
              <span className="min-w-0">
                <bdi className="block font-medium break-words">{key.name}</bdi>
                <span className="block text-xs text-muted-foreground">{t(copy.meta, { workspace: key.workspace_name, prefix: key.prefix })}</span>
                <span className="block text-xs text-muted-foreground">{key.last_used_at ? t(copy.lastUsed, { at: key.last_used_at }) : copy.neverUsed}</span>
              </span>
            </label>
          </li>
        ))}
      </ul>
      <FormError message={revoke.isError ? errorMessage(revoke.error, dict) : null} />
      {revokedSome ? <p role="status">{t(copy.revoked, { count: keys.length })}</p> : null}
      {keys.length > 0 ? (
        <Button type="button" variant="destructive" size="sm" disabled={selected.length === 0 || revoke.isPending} onClick={() => revoke.mutate(selected)}>
          <Ban aria-hidden />
          {copy.revoke}
        </Button>
      ) : null}
      <p className="text-xs text-muted-foreground">{copy.later}</p>
    </section>
  )
}
