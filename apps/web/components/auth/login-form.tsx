'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import Link from 'next/link'
import { useRouter, useSearchParams } from 'next/navigation'
import { useState } from 'react'
import { useForm } from 'react-hook-form'

import { Field, FormError } from '@/components/common/field'
import { PasswordInput } from '@/components/common/password-input'
import { useI18n } from '@/components/providers/i18n-provider'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useAuthConfig } from '@/lib/api/hooks'
import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { safeNextPath } from '@/lib/auth-redirect'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createLoginSchema } from '@/lib/forms/schemas'
import type { Dictionary } from '@/lib/i18n'
import { cn } from '@/lib/utils'

import { AuthHeading } from './auth-frame'
import { SubmitButton } from './submit-button'

function googleErrorMessage(code: string | null, dict: Dictionary): string | null {
  if (!code) return null
  const messages = dict.errors.google as Record<string, string>
  return messages[code] ?? dict.errors.google.oauth_failed
}

export function LoginForm() {
  const { dict } = useI18n()
  const router = useRouter()
  const searchParams = useSearchParams()
  const queryClient = useQueryClient()
  const next = safeNextPath(searchParams.get('next'))
  const reason = searchParams.get('reason')
  const unverified = searchParams.get('error') === 'account_unverified'
  // That one is not a failure to show in red: the next step is in the person's mail.
  const googleError = unverified ? null : googleErrorMessage(searchParams.get('error'), dict)
  const config = useAuthConfig()
  const [formError, setFormError] = useState<string | null>(null)

  const form = useForm({ resolver: zodResolver(createLoginSchema(dict)), defaultValues: { email: '', password: '' } })
  const mutation = useMutation({
    mutationFn: api.auth.login,
    gcTime: 0,
    onSettled: (): void => mutation.reset(), // the password is not kept with a finished request
    meta: { skipAuthRedirect: true },
    onSuccess: async (result) => {
      if (result.mfa_required) {
        router.push(`/login/mfa?next=${encodeURIComponent(next)}`)
        return
      }
      await queryClient.invalidateQueries({ queryKey: queryKeys.me })
      router.replace(next)
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['email', 'password'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
      form.setValue('password', '')
      form.setFocus('password')
    },
  })
  const { errors } = form.formState

  return (
    <div>
      <AuthHeading title={dict.auth.loginTitle} description={dict.auth.loginSubtitle} />
      <div className="space-y-4">
        {reason === 'expired' ? (
          <Alert>
            <AlertDescription>{dict.auth.sessionExpired}</AlertDescription>
          </Alert>
        ) : null}
        {unverified ? (
          <Alert role="status">
            <AlertDescription>{dict.signUp.unverifiedGoogle}</AlertDescription>
          </Alert>
        ) : null}
        {reason === 'invite_mfa' ? (
          <Alert>
            <AlertDescription>{dict.auth.inviteMfaNext}</AlertDescription>
          </Alert>
        ) : null}
        {reason === 'signed_out' ? (
          <p role="status" className="text-sm text-muted-foreground">
            {dict.auth.signedOut}
          </p>
        ) : null}
        <FormError message={googleError} />

        {config.data?.google_enabled ? (
          <>
            <a href={api.auth.googleStartUrl(next)} className={cn(buttonVariants({ variant: 'outline', size: 'lg' }), 'w-full bg-card')}>
              <GoogleGlyph />
              {dict.auth.signInWithGoogle}
            </a>
            <div className="flex items-center gap-3 text-xs text-muted-foreground" aria-hidden>
              <span className="h-px flex-1 bg-border" />
              {dict.auth.or}
              <span className="h-px flex-1 bg-border" />
            </div>
          </>
        ) : null}
        {config.isError ? <p className="text-xs text-muted-foreground">{dict.auth.configError}</p> : null}

        <form
          noValidate
          className="space-y-4"
          onSubmit={form.handleSubmit((values) => {
            setFormError(null)
            mutation.mutate(values)
          })}
        >
          <FormError message={formError} />
          <Field label={dict.auth.email} error={errors.email?.message} required>
            {(props) => <Input {...props} type="email" autoComplete="username" inputMode="email" autoFocus {...form.register('email')} />}
          </Field>
          <Field label={dict.auth.password} error={errors.password?.message} required>
            {(props) => <PasswordInput {...props} autoComplete="current-password" {...form.register('password')} />}
          </Field>
          <div className="flex justify-end">
            <Link href="/forgot-password" className="text-sm font-medium text-primary underline-offset-4 hover:underline">
              {dict.auth.forgotPassword}
            </Link>
          </div>
          <SubmitButton pending={mutation.isPending} pendingLabel={dict.auth.signingIn}>
            {dict.auth.signIn}
          </SubmitButton>
        </form>

        {config.data?.signup_enabled ? (
          <p className="text-center text-sm text-muted-foreground">
            {dict.auth.noAccount}{' '}
            <Link href="/register" className="font-medium text-primary underline-offset-4 hover:underline">
              {dict.auth.register}
            </Link>
          </p>
        ) : null}
      </div>
    </div>
  )
}

function GoogleGlyph() {
  return (
    <svg viewBox="0 0 24 24" className="size-4" aria-hidden>
      <path fill="#4285F4" d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.76h3.56c2.08-1.92 3.28-4.74 3.28-8.09Z" />
      <path fill="#34A853" d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.56-2.76c-.98.66-2.24 1.06-3.72 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84A11 11 0 0 0 12 23Z" />
      <path fill="#FBBC05" d="M5.84 14.11A6.6 6.6 0 0 1 5.5 12c0-.73.13-1.44.34-2.11V7.05H2.18A11 11 0 0 0 1 12c0 1.78.43 3.45 1.18 4.95l3.66-2.84Z" />
      <path fill="#EA4335" d="M12 5.38c1.62 0 3.06.56 4.2 1.64l3.15-3.15A10.6 10.6 0 0 0 12 1 11 11 0 0 0 2.18 7.05l3.66 2.84C6.71 7.31 9.14 5.38 12 5.38Z" />
    </svg>
  )
}