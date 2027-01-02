'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery } from '@tanstack/react-query'
import { MailX } from 'lucide-react'
import Link from 'next/link'
import { useRouter, useSearchParams } from 'next/navigation'
import { useState } from 'react'
import { useForm } from 'react-hook-form'

import { roleName } from '@/lib/pages/roles'
import { useSignOut } from '@/components/app/use-sign-out'
import { Field, FormError } from '@/components/common/field'
import { PasswordInput } from '@/components/common/password-input'
import { ErrorState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useMe } from '@/lib/api/hooks'
import { browserTimeZone, isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { unreadable } from '@/lib/api/query-state'
import type { InvitationLookup } from '@/lib/api/schemas'
import { enterSignedIn, loginUrl, sameEmail } from '@/lib/auth-redirect'
import { formatDateTime } from '@/lib/datetime'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createInviteExistingSchema, createInviteNewUserSchema } from '@/lib/forms/schemas'
import { useOnce } from '@/lib/hooks/use-once'
import { useWorkspaceStore } from '@/lib/stores/workspace-store'

import { AuthFallback } from './auth-fallback'
import { AuthHeading } from './auth-frame'
import { SubmitButton } from './submit-button'

type AcceptBody = { token: string; display_name?: string; password?: string }

/**
 * Invitation flow (backend contract):
 * - signed in: POST {token} joins the current account.
 * - new user: POST {token, display_name, password} creates the account and a session.
 * - existing user, signed out: POST {token, password} joins and signs in; with mfa_required the person has joined too,
 *   but there is no session yet, and the link is used up. POST {token} alone → 401 sign_in_required.
 */
export function InviteAccept() {
  const { dict } = useI18n()
  const token = useSearchParams().get('token') ?? ''
  const lookup = useQuery({
    queryKey: queryKeys.invitationLookup(token),
    queryFn: () => api.invitations.lookup(token),
    enabled: token !== '',
    retry: false,
    meta: { skipAuthRedirect: true },
  })
  const me = useMe({ skipAuthRedirect: true })

  if (!token) return <InviteProblem message={dict.auth.inviteMissingToken} />
  if (lookup.isPending || me.isPending) return <AuthFallback />
  if (unreadable(lookup)) {
    if (isApiError(lookup.error) && lookup.error.status === 404) return <InviteProblem message={dict.auth.inviteInvalid} />
    return <ErrorState error={lookup.error} onRetry={() => void lookup.refetch()} />
  }
  const signedInEmail = me.data?.user.email ?? null
  return <InviteBody token={token} invitation={lookup.data} signedInEmail={signedInEmail} />
}

function InviteProblem({ message }: { message: string }) {
  const { dict } = useI18n()
  return (
    <div className="space-y-6">
      <MailX className="size-8 text-muted-foreground" aria-hidden />
      <AuthHeading title={dict.auth.inviteTitle} description={message} />
      <Link href="/login" className={buttonVariants({ variant: 'outline' })}>
        {dict.auth.backToLogin}
      </Link>
    </div>
  )
}

function useAccept(token: string, onFieldError: (error: unknown) => boolean) {
  const { dict, locale } = useI18n()
  const router = useRouter()
  const setWorkspace = useWorkspaceStore((state) => state.setWorkspace)
  const [formError, setFormError] = useState<string | null>(null)
  const accept = useOnce((body: AcceptBody) => api.invitations.accept(body))
  const mutation = useMutation({
    mutationFn: accept,
    gcTime: 0,
    onSettled: (): void => mutation.reset(), // the password is not kept with a finished request
    meta: { skipAuthRedirect: true },
    onMutate: () => setFormError(null),
    onSuccess: async (result, body) => {
      setWorkspace(result.workspace_id)
      if (result.mfa_required) {
        router.replace(loginUrl('/dashboard', 'invite_mfa'))
        return
      }
      // A new account (it sent a display name) keeps the language it was set up in.
      if ('display_name' in body && body.display_name) await api.me.update({ locale }).catch(() => undefined)
      await enterSignedIn('/dashboard')
    },
    onError: (error) => {
      if (isApiError(error) && error.code === 'sign_in_required') {
        router.push(loginUrl(`/invite?token=${encodeURIComponent(token)}`))
        return
      }
      if (onFieldError(error)) return
      setFormError(errorMessage(error, dict))
    },
  })
  return { mutation, formError }
}

function InviteBody({ token, invitation, signedInEmail }: { token: string; invitation: InvitationLookup; signedInEmail: string | null }) {
  const { dict, t, locale } = useI18n()
  return (
    <div>
      <AuthHeading
        title={dict.auth.inviteTitle}
        description={t(dict.auth.inviteSummary, { workspace: invitation.workspace_name, role: roleName({ key: invitation.role_key, name: invitation.role_name }, dict.roleNames) })}
      />
      <dl className="mb-6 grid gap-1 rounded-md border border-border bg-card px-4 py-3 text-sm">
        <div className="flex justify-between gap-4">
          <dt className="text-muted-foreground">{dict.auth.email}</dt>
          <dd dir="auto" className="truncate font-medium">{invitation.email}</dd>
        </div>
        {invitation.expires_at ? (
          <div className="flex justify-between gap-4">
            <dt className="text-muted-foreground">{dict.auth.inviteExpiresLabel}</dt>
            <dd>{formatDateTime(invitation.expires_at, { locale, timeZone: browserTimeZone() })}</dd>
          </div>
        ) : null}
      </dl>
      {signedInEmail && !sameEmail(signedInEmail, invitation.email) ? (
        <OtherAccount token={token} invited={invitation.email} signedIn={signedInEmail} />
      ) : signedInEmail ? (
        <SignedInAccept token={token} email={signedInEmail} />
      ) : invitation.user_exists ? (
        <ExistingUserAccept token={token} email={invitation.email} />
      ) : (
        <NewUserAccept token={token} email={invitation.email} />
      )}
    </div>
  )
}

function SignedInAccept({ token, email }: { token: string; email: string }) {
  const { dict, t } = useI18n()
  const { mutation, formError } = useAccept(token, () => false)
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">{t(dict.auth.inviteSignedInAs, { email })}</p>
      <FormError message={formError} />
      <form
        method="post"
        onSubmit={(event) => {
          event.preventDefault()
          mutation.mutate({ token })
        }}
      >
        <SubmitButton pending={mutation.isPending} pendingLabel={dict.auth.inviteAccepting}>
          {dict.auth.inviteAccept}
        </SubmitButton>
      </form>
    </div>
  )
}

/** The server only lets the invited address accept, so another account gets a way out instead of the button. */
function OtherAccount({ token, invited, signedIn }: { token: string; invited: string; signedIn: string }) {
  const { dict, t } = useI18n()
  const signOut = useSignOut(`/invite?token=${encodeURIComponent(token)}`)
  return (
    <div className="space-y-4">
      <p className="text-sm break-words text-muted-foreground">{t(dict.auth.inviteOtherAccount, { invited, email: signedIn })}</p>
      <form
        method="post"
        onSubmit={(event) => {
          event.preventDefault()
          signOut.mutate()
        }}
      >
        <SubmitButton pending={signOut.isPending} pendingLabel={dict.auth.inviteSigningOut}>
          {dict.auth.inviteSignOutContinue}
        </SubmitButton>
      </form>
    </div>
  )
}

function ExistingUserAccept({ token, email }: { token: string; email: string }) {
  const { dict } = useI18n()
  const form = useForm({ resolver: zodResolver(createInviteExistingSchema(dict)), defaultValues: { password: '' } })
  const { mutation, formError } = useAccept(token, (error) => applyFieldErrors(error, form.setError, ['password'], dict).applied)
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">{dict.auth.inviteExistingUser}</p>
      <form method="post" noValidate className="space-y-4" onSubmit={form.handleSubmit((values) => mutation.mutate({ token, password: values.password }))}>
        <FormError message={formError} />
        <input type="email" name="username" autoComplete="username" value={email} readOnly hidden />
        <Field label={dict.auth.password} error={form.formState.errors.password?.message} required>
          {(props) => <PasswordInput {...props} autoComplete="current-password" autoFocus {...form.register('password')} />}
        </Field>
        <SubmitButton pending={mutation.isPending} pendingLabel={dict.auth.inviteAccepting}>
          {dict.auth.inviteAccept}
        </SubmitButton>
      </form>
      <Link href={loginUrl(`/invite?token=${encodeURIComponent(token)}`)} className="block text-center text-sm text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
        {dict.auth.inviteOtherSignIn}
      </Link>
    </div>
  )
}

function NewUserAccept({ token, email }: { token: string; email: string }) {
  const { dict } = useI18n()
  const form = useForm({ resolver: zodResolver(createInviteNewUserSchema(dict)), defaultValues: { display_name: '', password: '', confirm: '' } })
  const { mutation, formError } = useAccept(token, (error) => applyFieldErrors(error, form.setError, ['display_name', 'password'], dict).applied)
  const { errors } = form.formState
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">{dict.auth.inviteNewUser}</p>
      <form
        method="post"
        noValidate
        className="space-y-4"
        onSubmit={form.handleSubmit((values) => mutation.mutate({ token, display_name: values.display_name, password: values.password }))}
      >
        <FormError message={formError} />
        <input type="email" name="username" autoComplete="username" value={email} readOnly hidden />
        <Field label={dict.auth.displayName} error={errors.display_name?.message} required>
          {(props) => <Input {...props} autoComplete="name" autoFocus {...form.register('display_name')} />}
        </Field>
        <Field label={dict.auth.password} hint={dict.auth.passwordHint} error={errors.password?.message} required>
          {(props) => <PasswordInput {...props} autoComplete="new-password" {...form.register('password')} />}
        </Field>
        <Field label={dict.auth.confirmPassword} error={errors.confirm?.message} required>
          {(props) => <PasswordInput {...props} autoComplete="new-password" {...form.register('confirm')} />}
        </Field>
        <SubmitButton pending={mutation.isPending} pendingLabel={dict.auth.inviteAccepting}>
          {dict.auth.inviteCreateAccount}
        </SubmitButton>
      </form>
    </div>
  )
}
