'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { MailCheck } from 'lucide-react'
import Link from 'next/link'
import { useState } from 'react'
import { useForm } from 'react-hook-form'

import { Field, FormError } from '@/components/common/field'
import { useI18n } from '@/components/providers/i18n-provider'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api/endpoints'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createForgotSchema } from '@/lib/forms/schemas'

import { AuthHeading } from './auth-frame'
import { SubmitButton } from './submit-button'

export function ForgotPasswordForm() {
  const { dict, t } = useI18n()
  const [sentTo, setSentTo] = useState<string | null>(null)
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({ resolver: zodResolver(createForgotSchema(dict)), defaultValues: { email: '' } })
  const mutation = useMutation({
    mutationFn: api.auth.forgotPassword,
    meta: { skipAuthRedirect: true },
    onSuccess: (_data, variables) => setSentTo(variables.email),
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['email'], dict)
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })

  if (sentTo) {
    return (
      <div role="status" aria-live="polite" className="space-y-6">
        <MailCheck className="size-8 text-primary" aria-hidden />
        <AuthHeading title={dict.auth.forgotSentTitle} description={t(dict.auth.forgotSentBody, { email: sentTo })} />
        <Link href="/login" className="text-sm font-medium text-primary underline-offset-4 hover:underline">
          {dict.auth.backToLogin}
        </Link>
      </div>
    )
  }

  return (
    <div>
      <AuthHeading title={dict.auth.forgotTitle} description={dict.auth.forgotSubtitle} />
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
        <SubmitButton pending={mutation.isPending} pendingLabel={dict.auth.sending}>
          {dict.auth.sendResetLink}
        </SubmitButton>
      </form>
      <p className="mt-6 text-center text-sm">
        <Link href="/login" className="text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
          {dict.auth.backToLogin}
        </Link>
      </p>
    </div>
  )
}
