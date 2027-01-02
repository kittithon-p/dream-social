'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { CircleCheck } from 'lucide-react'
import Link from 'next/link'
import { useSearchParams } from 'next/navigation'
import { useState } from 'react'
import { useForm } from 'react-hook-form'

import { Field, FormError } from '@/components/common/field'
import { PasswordInput } from '@/components/common/password-input'
import { useI18n } from '@/components/providers/i18n-provider'
import { buttonVariants } from '@/components/ui/button'
import { api, type RemainingKeys } from '@/lib/api/endpoints'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createResetSchema } from '@/lib/forms/schemas'

import { AuthHeading } from './auth-frame'
import { KeysStillWorking } from './keys-still-working'
import { SubmitButton } from './submit-button'

export function ResetPasswordForm() {
  const { dict } = useI18n()
  const token = useSearchParams().get('token') ?? ''
  const [done, setDone] = useState<{ keys: RemainingKeys | null } | null>(null)
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({ resolver: zodResolver(createResetSchema(dict)), defaultValues: { password: '', confirm: '' } })
  const mutation = useMutation({
    mutationFn: (password: string) => api.auth.resetPassword({ token, password }),
    meta: { skipAuthRedirect: true },
    gcTime: 0,
    onSettled: (): void => mutation.reset(), // the password is not kept with a finished request
    onSuccess: (keys) => setDone({ keys }),
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['password'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })

  if (!token) {
    return (
      <div className="space-y-6">
        <AuthHeading title={dict.auth.resetTitle} />
        <FormError message={dict.auth.resetMissingToken} />
        <Link href="/forgot-password" className={buttonVariants({ variant: 'outline' })}>
          {dict.auth.requestNewLink}
        </Link>
      </div>
    )
  }

  if (done) {
    return (
      <div role="status" aria-live="polite" className="space-y-6">
        <CircleCheck className="size-8 text-success" aria-hidden />
        <AuthHeading title={dict.auth.resetDoneTitle} description={dict.auth.resetDoneBody} />
        {done.keys && done.keys.api_keys.length > 0 ? <KeysStillWorking remaining={done.keys} /> : null}
        <Link href="/login" className={buttonVariants({ size: 'lg' })}>
          {dict.auth.signIn}
        </Link>
      </div>
    )
  }

  return (
    <div>
      <AuthHeading title={dict.auth.resetTitle} description={dict.auth.resetSubtitle} />
      <form
        method="post"
        noValidate
        className="space-y-4"
        onSubmit={form.handleSubmit((values) => {
          setFormError(null)
          mutation.mutate(values.password)
        })}
      >
        <FormError message={formError} />
        {formError ? (
          <Link href="/forgot-password" className="text-sm font-medium text-primary underline-offset-4 hover:underline">
            {dict.auth.requestNewLink}
          </Link>
        ) : null}
        <Field label={dict.auth.newPassword} hint={dict.auth.passwordHint} error={form.formState.errors.password?.message} required>
          {(props) => <PasswordInput {...props} autoComplete="new-password" autoFocus {...form.register('password')} />}
        </Field>
        <Field label={dict.auth.confirmPassword} error={form.formState.errors.confirm?.message} required>
          {(props) => <PasswordInput {...props} autoComplete="new-password" {...form.register('confirm')} />}
        </Field>
        <SubmitButton pending={mutation.isPending} pendingLabel={dict.common.saving}>
          {dict.auth.resetSubmit}
        </SubmitButton>
      </form>
    </div>
  )
}
