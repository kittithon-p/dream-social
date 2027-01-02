'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import Link from 'next/link'
import { useState } from 'react'
import { useForm } from 'react-hook-form'

import { Field, FormError } from '@/components/common/field'
import { ErrorState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useAuthConfig } from '@/lib/api/hooks'
import { api } from '@/lib/api/endpoints'
import { unreadable } from '@/lib/api/query-state'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createRegisterSchema } from '@/lib/forms/schemas'

import { AuthFallback } from './auth-fallback'
import { AuthHeading } from './auth-frame'
import { SubmitButton } from './submit-button'

export function RegisterForm() {
  const { dict } = useI18n()
  const config = useAuthConfig()

  if (config.isPending) return <AuthFallback />
  if (unreadable(config)) return <ErrorState error={config.error} onRetry={() => void config.refetch()} />
  if (!config.data.signup_enabled) {
    return (
      <div className="space-y-6">
        <AuthHeading title={dict.auth.registerDisabledTitle} description={dict.auth.registerDisabledBody} />
        <Link href="/login" className={buttonVariants({ variant: 'outline' })}>
          {dict.auth.backToLogin}
        </Link>
      </div>
    )
  }
  return <RegisterFormInner />
}

function RegisterFormInner() {
  const { dict, t } = useI18n()
  const [formError, setFormError] = useState<string | null>(null)
  const [sentTo, setSentTo] = useState<string | null>(null)
  const form = useForm({ resolver: zodResolver(createRegisterSchema(dict)), defaultValues: { email: '' } })
  const mutation = useMutation({
    mutationFn: (values: { email: string }) => api.auth.register(values),
    meta: { skipAuthRedirect: true },
    onSuccess: (_result, values) => setSentTo(values.email),
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['email'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })
  const signIn = (
    <p className="mt-6 text-center text-sm text-muted-foreground">
      {dict.auth.haveAccount}{' '}
      <Link href="/login" className="font-medium text-primary underline-offset-4 hover:underline">
        {dict.auth.signIn}
      </Link>
    </p>
  )

  if (sentTo) {
    return (
      <div role="status">
        <AuthHeading title={dict.signUp.checkTitle} description={t(dict.signUp.checkBody, { email: sentTo })} />
        {signIn}
      </div>
    )
  }
  return (
    <div>
      <AuthHeading title={dict.auth.registerTitle} description={dict.signUp.emailSubtitle} />
      <form
        method="post"
        noValidate
        className="space-y-4"
        onSubmit={form.handleSubmit((values) => {
          setFormError(null)
          mutation.mutate(values)
        })}
      >
        <FormError message={formError} />
        <Field label={dict.auth.email} error={form.formState.errors.email?.message} required>
          {(props) => <Input {...props} type="email" autoComplete="email" inputMode="email" autoFocus {...form.register('email')} />}
        </Field>
        <SubmitButton pending={mutation.isPending} pendingLabel={dict.signUp.sending}>
          {dict.signUp.send}
        </SubmitButton>
      </form>
      {signIn}
    </div>
  )
}
