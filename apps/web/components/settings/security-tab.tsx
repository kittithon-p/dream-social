'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Check, Download, Laptop, Loader2, LogOut, Monitor as MonitorIcon, ShieldCheck, ShieldOff, Smartphone } from 'lucide-react'
import { useState } from 'react'
import { useForm } from 'react-hook-form'
import { toast } from 'sonner'

import { useApp } from '@/components/app/app-context'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { CopyButton } from '@/components/common/copy-button'
import { Field, FormError } from '@/components/common/field'
import { PasswordInput } from '@/components/common/password-input'
import { EmptyState, ErrorState, LoadingState } from '@/components/common/states'
import { TimeIn } from '@/components/common/time'
import { useI18n } from '@/components/providers/i18n-provider'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { useSessions, useSetUser } from '@/lib/api/hooks'
import { isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { unreadable } from '@/lib/api/query-state'
import type { Me, RecoveryCodeSet, Session, TotpSetup } from '@/lib/api/schemas'
import { formatDateTime } from '@/lib/datetime'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createChangePasswordSchema, createDisableTotpSchema, createOtpSchema } from '@/lib/forms/schemas'
import { useUnsaved } from '@/lib/hooks/use-unsaved'
import { describeUserAgent } from '@/lib/user-agent'
import { cn } from '@/lib/utils'

import { QrCode } from './qr-code'
import { ConnectedAppsCard } from './connected-apps-card'
import { SettingsCard } from './settings-card'

// The tab stays mounted while others are open: every request here forgets its password, code or answer when it is done
// (gcTime 0 and reset), so that nothing but what is on the page is kept.
export function SecurityTab() {
  return (
    <div className="grid gap-6">
      <TwoFactorCard />
      <PasswordCard />
      <SessionsCard />
      <ConnectedAppsCard />
    </div>
  )
}

function OtpInput(props: React.ComponentProps<typeof Input>) {
  return <Input inputMode="numeric" autoComplete="one-time-code" maxLength={7} className="tabular max-w-40 text-center font-mono text-lg tracking-[0.3em]" {...props} />
}

function PasswordCard() {
  const { dict } = useI18n()
  const { user } = useApp()
  const queryClient = useQueryClient()
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({
    resolver: zodResolver(createChangePasswordSchema(dict)),
    defaultValues: { current_password: '', new_password: '', confirm: '' },
  })
  const mutation = useMutation({
    gcTime: 0,
    onSettled: (): void => mutation.reset(),
    mutationFn: (values: { current_password: string; new_password: string }) => api.me.changePassword(values),
    onSuccess: async () => {
      form.reset()
      toast.success(dict.settings.password.changed)
      await queryClient.invalidateQueries({ queryKey: queryKeys.sessions })
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['current_password', 'new_password'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })
  const { errors, dirtyFields } = form.formState
  // The browser may fill in the current password by itself.
  useUnsaved(Boolean(dirtyFields.new_password || dirtyFields.confirm), { keptOn: '/settings', ofUser: true })

  return (
    <SettingsCard id="password-card" title={dict.settings.password.title} description={dict.settings.password.description}>
      {!user.has_password ? (
        <p className="text-sm text-muted-foreground">{dict.settings.password.googleOnly}</p>
      ) : (
        <form
          noValidate
          className="grid max-w-md gap-4"
          onSubmit={form.handleSubmit(({ current_password, new_password }) => {
            setFormError(null)
            mutation.mutate({ current_password, new_password })
          })}
        >
          <FormError message={formError} />
          <input type="email" name="username" autoComplete="username" value={user.email} readOnly hidden />
          <Field label={dict.auth.currentPassword} error={errors.current_password?.message} required>
            {(props) => <PasswordInput {...props} autoComplete="current-password" {...form.register('current_password')} />}
          </Field>
          <Field label={dict.auth.newPassword} hint={dict.auth.passwordHint} error={errors.new_password?.message} required>
            {(props) => <PasswordInput {...props} autoComplete="new-password" {...form.register('new_password')} />}
          </Field>
          <Field label={dict.auth.confirmPassword} error={errors.confirm?.message} required>
            {(props) => <PasswordInput {...props} autoComplete="new-password" {...form.register('confirm')} />}
          </Field>
          <div>
            <Button type="submit" disabled={mutation.isPending} aria-busy={mutation.isPending}>
              {mutation.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
              {mutation.isPending ? dict.common.saving : dict.settings.password.submit}
            </Button>
          </div>
        </form>
      )}
    </SettingsCard>
  )
}

type CodesAge = { recovery_codes_at?: string | null }

/** Another set was made after this one. */
const codesReplaced = (shown: CodesAge, now: CodesAge) => Boolean(shown.recovery_codes_at && now.recovery_codes_at && Date.parse(now.recovery_codes_at) > Date.parse(shown.recovery_codes_at))

/** Whether codes on the page can no longer be used; an older API tells no age, so they are taken as good. */
const codesVoid = (shown: CodesAge, now: CodesAge & { totp_enabled: boolean }) => !now.totp_enabled || now.recovery_codes_at === null || codesReplaced(shown, now)

function TwoFactorCard() {
  const { dict } = useI18n()
  const { user } = useApp()
  const setUser = useSetUser()
  const [setup, setSetup] = useState<TotpSetup | null>(null)
  const [codes, setCodes] = useState<RecoveryCodeSet | null>(null)
  const [gone, setGone] = useState<'codesReplaced' | 'codesUsed' | null>(null)
  const [disableOpen, setDisableOpen] = useState(false)
  const [regenerateOpen, setRegenerateOpen] = useState(false)
  // Changed elsewhere: a code to scan is void, and so are recovery codes still on the page once it is turned off.
  const [on, setOn] = useState(user.totp_enabled)
  if (on !== user.totp_enabled) {
    setOn(user.totp_enabled)
    setSetup(null)
    if (!user.totp_enabled) setCodes(null)
  }
  // Another set was made elsewhere, so the one on the page no longer works.
  if (codes && codesReplaced(codes, user)) {
    setCodes(null)
    setGone('codesReplaced')
  }
  // It turned null while codes are on the page: the last one was used. An older API sends no such field at all.
  const [madeAt, setMadeAt] = useState(user.recovery_codes_at)
  if (madeAt !== user.recovery_codes_at) {
    setMadeAt(user.recovery_codes_at)
    if (codes && user.recovery_codes_at === null) {
      setCodes(null)
      setGone('codesUsed')
    }
  }
  const show = (made: RecoveryCodeSet) => {
    setGone(null)
    setCodes(made)
    void setUser({ totp_enabled: true, recovery_codes_at: made.recovery_codes_at })
  }

  const start = useMutation({
    gcTime: 0,
    onSettled: (): void => start.reset(),
    mutationFn: api.me.setupTotp,
    onSuccess: setSetup,
    onError: (error) => {
      if (isApiError(error) && error.code === 'totp_already_enabled') void setUser({ totp_enabled: true })
      toast.error(errorMessage(error, dict))
    },
  })

  const status = (
    <Badge variant={user.totp_enabled ? 'secondary' : 'outline'} className={cn('gap-1', user.totp_enabled ? 'text-success' : 'text-warning')}>
      {user.totp_enabled ? <ShieldCheck aria-hidden /> : <ShieldOff aria-hidden />}
      {user.totp_enabled ? dict.settings.twoFactor.statusOn : dict.settings.twoFactor.statusOff}
    </Badge>
  )

  return (
    <SettingsCard id="twofactor-card" title={dict.settings.twoFactor.title} description={dict.settings.twoFactor.description} aside={status}>
      {gone && user.totp_enabled ? (
        <p role="status" className="mb-4 text-sm text-warning">
          {dict.settings.twoFactor[gone]}
        </p>
      ) : null}
      {codes ? (
        <RecoveryCodes codes={codes.recovery_codes} madeAt={codes.recovery_codes_at} onDone={() => setCodes(null)} />
      ) : user.totp_enabled ? (
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="outline" onClick={() => setRegenerateOpen(true)}>
            {dict.settings.twoFactor.regenerate}
          </Button>
          <Button type="button" variant="ghost" className="text-destructive hover:text-destructive" onClick={() => setDisableOpen(true)}>
            {dict.settings.twoFactor.disable}
          </Button>
        </div>
      ) : setup ? (
        <EnableTotp
          setup={setup}
          onCancel={() => setSetup(null)}
          onEnabled={(made) => {
            setSetup(null)
            show(made)
          }}
        />
      ) : (
        <Button type="button" onClick={() => start.mutate()} disabled={start.isPending} aria-busy={start.isPending}>
          {start.isPending ? <Loader2 className="animate-spin" aria-hidden /> : <ShieldCheck aria-hidden />}
          {start.isPending ? dict.settings.twoFactor.starting : dict.settings.twoFactor.start}
        </Button>
      )}

      <Dialog open={regenerateOpen} onOpenChange={setRegenerateOpen}>
        <DialogContent>
          {regenerateOpen ? (
            <RegenerateForm
              onDone={(made) => {
                setRegenerateOpen(false)
                show(made)
              }}
            />
          ) : null}
        </DialogContent>
      </Dialog>
      <Dialog open={disableOpen} onOpenChange={setDisableOpen}>
        <DialogContent>
          {disableOpen ? (
            <DisableForm
              onDone={() => {
                setDisableOpen(false)
                void setUser({ totp_enabled: false, recovery_codes_at: null })
              }}
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </SettingsCard>
  )
}

function manualSecret(secret: string): string {
  return secret.replace(/(.{4})/g, '$1 ').trim()
}

function EnableTotp({ setup, onCancel, onEnabled }: { setup: TotpSetup; onCancel: () => void; onEnabled: (made: RecoveryCodeSet) => void }) {
  const { dict } = useI18n()
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({ resolver: zodResolver(createOtpSchema(dict)), defaultValues: { code: '' } })
  const mutation = useMutation({
    gcTime: 0,
    onSettled: (): void => mutation.reset(),
    mutationFn: (code: string) => api.me.enableTotp({ code }),
    onSuccess: (result) => {
      toast.success(dict.settings.twoFactor.enabled)
      onEnabled(result)
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['code'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
      form.setValue('code', '')
      form.setFocus('code')
    },
  })
  return (
    <div className="grid gap-6 md:grid-cols-[auto_minmax(0,1fr)]">
      <div className="space-y-3">
        <p className="text-sm font-medium">{dict.settings.twoFactor.step1}</p>
        <QrCode value={setup.otpauth_url} label={dict.settings.twoFactor.qrAlt} />
        <p className="max-w-48 text-xs text-muted-foreground">{dict.settings.twoFactor.step1Hint}</p>
      </div>
      <div className="grid content-start gap-5">
        <div className="grid gap-1.5">
          <p className="text-sm text-muted-foreground">{dict.settings.twoFactor.manualEntry}</p>
          <div className="flex flex-wrap items-center gap-2">
            <code className="rounded-md bg-muted px-3 py-2 font-mono text-sm break-all">{manualSecret(setup.secret)}</code>
            <CopyButton value={setup.secret} />
          </div>
        </div>
        <form
          noValidate
          className="grid gap-3"
          onSubmit={form.handleSubmit((values) => {
            setFormError(null)
            mutation.mutate(values.code)
          })}
        >
          <FormError message={formError} />
          <Field label={dict.settings.twoFactor.step2} error={form.formState.errors.code?.message} required>
            {(props) => <OtpInput {...props} autoFocus {...form.register('code')} />}
          </Field>
          <div className="flex flex-wrap gap-2">
            <Button type="submit" disabled={mutation.isPending} aria-busy={mutation.isPending}>
              {mutation.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
              {mutation.isPending ? dict.settings.twoFactor.enabling : dict.settings.twoFactor.enable}
            </Button>
            <Button type="button" variant="ghost" onClick={onCancel} disabled={mutation.isPending}>
              {dict.settings.twoFactor.cancelSetup}
            </Button>
          </div>
        </form>
      </div>
    </div>
  )
}

/** How long keeping the codes waits for the server. They are shown only once, so without an answer they can still be kept. */
const CODES_CHECK_MS = 4000

function RecoveryCodes({ codes, madeAt, onDone }: { codes: string[]; madeAt?: string | null; onDone: () => void }) {
  const { dict, t, locale } = useI18n()
  const { user } = useApp()
  const queryClient = useQueryClient()
  const [saved, setSaved] = useState(false)
  const [checking, setChecking] = useState(false)
  const text = codes.join('\n')
  useUnsaved(!saved, { keptOn: '/settings', ofUser: true, codes: true })

  /** Asks whether these codes still count. When they do not, the card takes them off the page and says why. */
  async function stillCount(): Promise<boolean> {
    await Promise.race([queryClient.refetchQueries({ queryKey: queryKeys.me, exact: true }), new Promise((resolve) => setTimeout(resolve, CODES_CHECK_MS))])
    const now = queryClient.getQueryData<Me>(queryKeys.me)?.user
    return !now || !codesVoid({ recovery_codes_at: madeAt }, now)
  }

  async function download() {
    setChecking(true)
    const valid = await stillCount()
    setChecking(false)
    if (!valid) return
    const header = t(dict.settings.twoFactor.fileHeader, {
      email: user.email,
      date: formatDateTime(madeAt ?? new Date(), { locale, timeZone: user.timezone }),
    })
    const blob = new Blob([`${header}\n\n${text}\n`], { type: 'text/plain;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = 'dream-social-recovery-codes.txt'
    anchor.click()
    URL.revokeObjectURL(url)
  }

  return (
    <div role="region" aria-labelledby="recovery-title" className="grid gap-4">
      <div className="space-y-1">
        <h3 id="recovery-title" className="font-medium">
          {dict.settings.twoFactor.recoveryTitle}
        </h3>
        <p className="text-sm text-muted-foreground">{dict.settings.twoFactor.recoveryBody}</p>
      </div>
      <ol className="grid max-w-md grid-cols-2 gap-x-6 gap-y-1.5 rounded-md border border-border bg-muted/50 p-4 font-mono text-sm">
        {codes.map((code) => (
          <li key={code} className="tabular">
            {code}
          </li>
        ))}
      </ol>
      <div className="flex flex-wrap gap-2">
        {/* Browsers allow copying only right at the click, so the question to the server comes after it. */}
        <CopyButton value={text} label={dict.settings.twoFactor.copyAll} onCopied={() => void stillCount()} />
        <Button type="button" variant="outline" size="sm" onClick={() => void download()} disabled={checking} aria-busy={checking}>
          {checking ? <Loader2 className="animate-spin" aria-hidden /> : <Download aria-hidden />}
          {dict.settings.twoFactor.downloadTxt}
        </Button>
      </div>
      <div className="flex items-center gap-2">
        <Checkbox id="recovery-ack" checked={saved} onCheckedChange={(value) => setSaved(value === true)} />
        <Label htmlFor="recovery-ack" className="text-sm font-normal">
          {dict.settings.twoFactor.recoveryAck}
        </Label>
      </div>
      <div>
        <Button type="button" onClick={onDone} disabled={!saved}>
          <Check aria-hidden />
          {dict.apiKeys.done}
        </Button>
      </div>
    </div>
  )
}

function RegenerateForm({ onDone }: { onDone: (made: RecoveryCodeSet) => void }) {
  const { dict } = useI18n()
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({ resolver: zodResolver(createOtpSchema(dict)), defaultValues: { code: '' } })
  const mutation = useMutation({
    gcTime: 0,
    onSettled: (): void => mutation.reset(),
    mutationFn: (code: string) => api.me.regenerateRecoveryCodes({ code }),
    onSuccess: (result) => {
      toast.success(dict.settings.twoFactor.regenerated)
      onDone(result)
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['code'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })
  return (
    <form
      noValidate
      className="grid gap-4"
      onSubmit={form.handleSubmit((values) => {
        setFormError(null)
        mutation.mutate(values.code)
      })}
    >
      <DialogHeader>
        <DialogTitle>{dict.settings.twoFactor.regenerate}</DialogTitle>
        <DialogDescription>{dict.settings.twoFactor.regenerateBody}</DialogDescription>
      </DialogHeader>
      <FormError message={formError} />
      <Field label={dict.settings.twoFactor.code} error={form.formState.errors.code?.message} required>
        {(props) => <OtpInput {...props} autoFocus {...form.register('code')} />}
      </Field>
      <DialogFooter>
        <Button type="submit" disabled={mutation.isPending} aria-busy={mutation.isPending}>
          {mutation.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
          {dict.common.confirm}
        </Button>
      </DialogFooter>
    </form>
  )
}

function DisableForm({ onDone }: { onDone: () => void }) {
  const { dict } = useI18n()
  const { user } = useApp()
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({ resolver: zodResolver(createDisableTotpSchema(dict, user.has_password)), defaultValues: { password: '', code: '' } })
  const mutation = useMutation({
    gcTime: 0,
    onSettled: (): void => mutation.reset(),
    mutationFn: (values: { password: string; code: string }) =>
      api.me.disableTotp(user.has_password ? { code: values.code, password: values.password } : { code: values.code }),
    onSuccess: () => {
      toast.success(dict.settings.twoFactor.disabledToast)
      onDone()
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['password', 'code'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })
  const { errors } = form.formState
  return (
    <form
      noValidate
      className="grid gap-4"
      onSubmit={form.handleSubmit((values) => {
        setFormError(null)
        mutation.mutate(values)
      })}
    >
      <DialogHeader>
        <DialogTitle>{dict.settings.twoFactor.disable}</DialogTitle>
        <DialogDescription>{user.has_password ? dict.settings.twoFactor.disableBody : dict.settings.twoFactor.disableBodyNoPassword}</DialogDescription>
      </DialogHeader>
      <FormError message={formError} />
      {user.has_password ? (
        <Field label={dict.auth.password} error={errors.password?.message} required>
          {(props) => <PasswordInput {...props} autoComplete="current-password" autoFocus {...form.register('password')} />}
        </Field>
      ) : null}
      <Field label={dict.settings.twoFactor.code} error={errors.code?.message} required>
        {(props) => <OtpInput {...props} autoFocus={!user.has_password} {...form.register('code')} />}
      </Field>
      <DialogFooter>
        <Button type="submit" variant="destructive" disabled={mutation.isPending} aria-busy={mutation.isPending}>
          {mutation.isPending ? <Loader2 className="animate-spin" aria-hidden /> : null}
          {dict.settings.twoFactor.disable}
        </Button>
      </DialogFooter>
    </form>
  )
}

function SessionsCard() {
  const { dict, t } = useI18n()
  const queryClient = useQueryClient()
  const sessions = useSessions()
  const [confirmOthers, setConfirmOthers] = useState(false)

  const revokeOne = useMutation({
    mutationFn: (session: Session) => api.me.revokeSession(session.id),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.sessions })
      toast.success(dict.settings.sessions.revokedOne)
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  const revokeOthers = useMutation({
    mutationFn: api.me.revokeOtherSessions,
    onSuccess: async (result) => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.sessions })
      toast.success(t(dict.settings.sessions.revokedMany, { count: result.revoked }))
      setConfirmOthers(false)
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })

  const list = [...(sessions.data ?? [])].sort((a, b) => Number(b.current) - Number(a.current) || b.last_seen_at.localeCompare(a.last_seen_at))
  const others = list.filter((session) => !session.current).length

  return (
    <SettingsCard
      id="sessions-card"
      title={dict.settings.sessions.title}
      description={dict.settings.sessions.description}
      aside={
        others > 0 ? (
          <Button type="button" variant="outline" size="sm" onClick={() => setConfirmOthers(true)}>
            <LogOut aria-hidden />
            {dict.settings.sessions.revokeOthers}
          </Button>
        ) : null
      }
    >
      {sessions.isPending ? (
        <LoadingState rows={2} />
      ) : unreadable(sessions) ? (
        <ErrorState error={sessions.error} onRetry={() => void sessions.refetch()} compact />
      ) : list.length === 0 ? (
        <EmptyState icon={MonitorIcon} title={dict.settings.sessions.empty} />
      ) : (
        <ul className="divide-y divide-border">
          {list.map((session) => {
            const device = describeUserAgent(session.user_agent)
            const Icon = device.mobile ? Smartphone : Laptop
            const method = session.auth_method === 'google' ? dict.settings.sessions.methods.google : dict.settings.sessions.methods.password
            const pending = revokeOne.isPending && revokeOne.variables?.id === session.id
            return (
              <li key={session.id} className="flex flex-col gap-3 py-3 first:pt-0 last:pb-0 sm:flex-row sm:items-center">
                <Icon className="hidden size-5 shrink-0 text-muted-foreground sm:block" aria-hidden />
                <div className="min-w-0 flex-1 space-y-0.5">
                  <p className="flex flex-wrap items-center gap-2 text-sm font-medium">
                    {device.label || dict.settings.sessions.unknownDevice}
                    {session.current ? <Badge variant="secondary">{dict.settings.sessions.current}</Badge> : null}
                  </p>
                  <p className="text-xs text-muted-foreground">
                    <span className="font-mono">{session.ip || dict.common.dash}</span> · {t(dict.settings.sessions.via, { method })}
                  </p>
                  <p className="text-xs text-muted-foreground">
                    <TimeIn text={dict.settings.sessions.lastSeen} value={session.last_seen_at} relative />
                    {' · '}
                    <TimeIn text={dict.settings.sessions.expires} value={session.expires_at} style="date" />
                  </p>
                </div>
                {session.current ? null : (
                  <Button type="button" variant="ghost" size="sm" onClick={() => revokeOne.mutate(session)} disabled={pending} aria-busy={pending}>
                    {pending ? <Loader2 className="animate-spin" aria-hidden /> : <LogOut aria-hidden />}
                    {dict.settings.sessions.revoke}
                    <span className="sr-only">: {device.label}</span>
                  </Button>
                )}
              </li>
            )
          })}
        </ul>
      )}
      <ConfirmDialog
        open={confirmOthers}
        onOpenChange={setConfirmOthers}
        title={dict.settings.sessions.revokeOthersTitle}
        description={dict.settings.sessions.revokeOthersBody}
        confirmLabel={dict.settings.sessions.revokeOthers}
        pending={revokeOthers.isPending}
        onConfirm={() => revokeOthers.mutate()}
      />
    </SettingsCard>
  )
}
