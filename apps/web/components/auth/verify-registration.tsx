'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import Link from 'next/link'
import { useRouter, useSearchParams } from 'next/navigation'
import { useState } from 'react'
import { useForm } from 'react-hook-form'

import { Field, FormError } from '@/components/common/field'
import { PasswordInput } from '@/components/common/password-input'
import { useI18n } from '@/components/providers/i18n-provider'
import { buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { isApiError } from '@/lib/api/client'
import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { unreadable } from '@/lib/api/query-state'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createVerifyRegistrationSchema } from '@/lib/forms/schemas'

import { AuthFallback } from './auth-fallback'
import { AuthHeading } from './auth-frame'
import { SubmitButton } from './submit-button'

/** Opened from the e-mail link. Nothing is sent until the form is submitted, so loading it cannot use up the token. */
export function VerifyRegistration() {
  const { dict, locale } = useI18n()
  const token = useSearchParams().get('token') ?? ''
  const router = useRouter()
  const queryClient = useQueryClient()
  const [failure, setFailure] = useState<{ message: string; code: string } | null>(null)
  const form = useForm({ resolver: zodResolver(createVerifyRegistrationSchema(dict)), defaultValues: { display_name: '', workspace_name: '', password: '', confirm: '' } })
  // Shown before anything is chosen, so a link meant for someone else is recognised.
  const account = useQuery({ queryKey: ['auth', 'registration', token], queryFn: () => api.auth.lookupRegistration(token), enabled: token !== '', retry: false, gcTime: 0, meta: { skipAuthRedirect: true } })
  const mutation = useMutation({
    gcTime: 0,
    onSettled: (): void => mutation.reset(), // the password is not kept with a finished request
    mutationFn: (values: { display_name: string; workspace_name: string; password: string }) => api.auth.verifyRegistration({ token, ...values }),
    meta: { skipAuthRedirect: true },
    onSuccess: async () => {
      // Keep the language the person signed up in.
      await api.me.update({ locale }).catch(() => undefined)
      await queryClient.invalidateQueries({ queryKey: queryKeys.me })
      router.replace('/dashboard')
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['display_name', 'workspace_name', 'password'], dict)
      setFailure(applied ? null : { message: errorMessage(error, dict), code: isApiError(error) ? error.code : '' })
    },
  })
  const again = (
    <Link href="/register" className={buttonVariants({ variant: 'outline' })}>
      {dict.signUp.again}
    </Link>
  )

  if (!token) {
    return (
      <div className="space-y-6">
        <AuthHeading title={dict.signUp.verifyTitle} description={dict.signUp.missingToken} />
        {again}
      </div>
    )
  }
  if (account.isPending) return <AuthFallback />
  if (unreadable(account)) {
    return (
      <div className="space-y-6">
        <AuthHeading title={dict.signUp.verifyTitle} description={errorMessage(account.error, dict)} />
        {again}
      </div>
    )
  }
  const { errors } = form.formState
  return (
    <div>
      <AuthHeading title={dict.signUp.verifyTitle} description={dict.signUp.verifySubtitle} />
      <form
        noValidate
        className="space-y-4"
        onSubmit={form.handleSubmit(({ confirm: _confirm, ...values }) => {
          setFailure(null)
          mutation.mutate(values)
        })}
      >
        <div className="rounded-md border border-border bg-muted/50 px-3 py-2.5 text-sm">
          <p className="text-muted-foreground">{dict.signUp.verifyFor}</p>
          <p dir="ltr" className="font-semibold break-all text-start">{account.data.email}</p>
          <p className="mt-1 text-muted-foreground">{dict.signUp.notYou}</p>
        </div>
        {/* Lets password managers store the new password under this address. */}
        <input type="email" autoComplete="username" value={account.data.email} readOnly hidden />
        <FormError message={failure?.message ?? null} />
        {failure?.code === 'invalid_token' ? again : null}
        {failure?.code === 'email_taken' ? (
          <Link href="/login" className={buttonVariants({ variant: 'outline' })}>
            {dict.auth.signIn}
          </Link>
        ) : null}
        <Field label={dict.auth.displayName} error={errors.display_name?.message} required>
          {(props) => <Input {...props} autoComplete="name" autoFocus {...form.register('display_name')} />}
        </Field>
        <Field label={dict.auth.workspaceName} error={errors.workspace_name?.message} required>
          {(props) => <Input {...props} autoComplete="organization" {...form.register('workspace_name')} />}
        </Field>
        <Field label={dict.auth.password} hint={dict.auth.passwordHint} error={errors.password?.message} required>
          {(props) => <PasswordInput {...props} autoComplete="new-password" {...form.register('password')} />}
        </Field>
        <Field label={dict.auth.confirmPassword} error={errors.confirm?.message} required>
          {(props) => <PasswordInput {...props} autoComplete="new-password" {...form.register('confirm')} />}
        </Field>
        <SubmitButton pending={mutation.isPending} pendingLabel={dict.common.creating}>
          {dict.auth.registerSubmit}
        </SubmitButton>
      </form>
    </div>
  )
}
