'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { useForm } from 'react-hook-form'

import { Field, FormError } from '@/components/common/field'
import { PasswordInput } from '@/components/common/password-input'
import { ErrorState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { buttonVariants } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useAuthConfig } from '@/lib/api/hooks'
import { api } from '@/lib/api/endpoints'
import { queryKeys } from '@/lib/api/query-keys'
import { applyFieldErrors, errorMessage } from '@/lib/errors'
import { createRegisterSchema } from '@/lib/forms/schemas'

import { AuthFallback } from './auth-fallback'
import { AuthHeading } from './auth-frame'
import { SubmitButton } from './submit-button'

export function RegisterForm() {
  const { dict } = useI18n()
  const config = useAuthConfig()

  if (config.isPending) return <AuthFallback />
  if (config.isError) return <ErrorState error={config.error} onRetry={() => void config.refetch()} />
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
  const { dict, locale } = useI18n()
  const router = useRouter()
  const queryClient = useQueryClient()
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({
    resolver: zodResolver(createRegisterSchema(dict)),
    defaultValues: { display_name: '', email: '', workspace_name: '', password: '', confirm: '' },
  })
  const mutation = useMutation({
    mutationFn: (values: { display_name: string; email: string; workspace_name: string; password: string }) => api.auth.register(values),
    meta: { skipAuthRedirect: true },
    onSuccess: async () => {
      // The API creates accounts in Thai; keep the language the person signed up in.
      await api.me.update({ locale }).catch(() => undefined)
      await queryClient.invalidateQueries({ queryKey: queryKeys.me })
      router.replace('/dashboard')
    },
    onError: (error) => {
      const { applied } = applyFieldErrors(error, form.setError, ['display_name', 'email', 'workspace_name', 'password'])
      setFormError(applied ? null : errorMessage(error, dict))
    },
  })
  const { errors } = form.formState

  return (
    <div>
      <AuthHeading title={dict.auth.registerTitle} description={dict.auth.registerSubtitle} />
      <form
        noValidate
        className="space-y-4"
        onSubmit={form.handleSubmit(({ confirm: _confirm, ...values }) => {
          setFormError(null)
          mutation.mutate(values)
        })}
      >
        <FormError message={formError} />
        <Field label={dict.auth.displayName} error={errors.display_name?.message} required>
          {(props) => <Input {...props} autoComplete="name" autoFocus {...form.register('display_name')} />}
        </Field>
        <Field label={dict.auth.email} error={errors.email?.message} required>
          {(props) => <Input {...props} type="email" autoComplete="email" inputMode="email" {...form.register('email')} />}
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
      <p className="mt-6 text-center text-sm text-muted-foreground">
        {dict.auth.haveAccount}{' '}
        <Link href="/login" className="font-medium text-primary underline-offset-4 hover:underline">
          {dict.auth.signIn}
        </Link>
      </p>
    </div>
  )
}
