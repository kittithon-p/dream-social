'use client'

import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import Link from 'next/link'
import { useRouter, useSearchParams } from 'next/navigation'
import { useState } from 'react'
import { useForm } from 'react-hook-form'

import { Field, FormError } from '@/components/common/field'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api/endpoints'
import { isApiError } from '@/lib/api/client'
import { queryKeys } from '@/lib/api/query-keys'
import { safeNextPath } from '@/lib/auth-redirect'
import { errorMessage } from '@/lib/errors'
import { createMfaCodeSchema, createRecoveryCodeSchema } from '@/lib/forms/schemas'

import { AuthHeading } from './auth-frame'
import { SubmitButton } from './submit-button'

export function MfaForm() {
  const { dict } = useI18n()
  const searchParams = useSearchParams()
  const next = safeNextPath(searchParams.get('next'))
  const [mode, setMode] = useState<'code' | 'recovery'>('code')

  return (
    <div>
      <AuthHeading title={dict.auth.mfaTitle} description={mode === 'code' ? dict.auth.mfaSubtitle : dict.auth.mfaRecoverySubtitle} />
      {mode === 'code' ? <CodeForm next={next} /> : <RecoveryForm next={next} />}
      <div className="mt-6 flex flex-col items-center gap-3 text-sm">
        <Button type="button" variant="link" className="h-auto p-0" onClick={() => setMode(mode === 'code' ? 'recovery' : 'code')}>
          {mode === 'code' ? dict.auth.useRecoveryCode : dict.auth.useAuthenticator}
        </Button>
        <Link href="/login" className="text-muted-foreground underline-offset-4 hover:text-foreground hover:underline">
          {dict.auth.backToLogin}
        </Link>
      </div>
    </div>
  )
}

function useVerify(next: string, onFailure: (message: string) => void) {
  const { dict } = useI18n()
  const router = useRouter()
  const queryClient = useQueryClient()
  const mutation = useMutation({
    mutationFn: api.auth.verifyMfa,
    gcTime: 0,
    onSettled: (): void => mutation.reset(), // the code is not kept with a finished request
    meta: { skipAuthRedirect: true },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.me })
      router.replace(next)
    },
    onError: (error) => {
      if (isApiError(error) && (error.code === 'mfa_session_missing' || error.code === 'unauthenticated')) {
        router.replace(`/login?reason=expired&next=${encodeURIComponent(next)}`)
        return
      }
      onFailure(errorMessage(error, dict))
    },
  })
  return mutation
}

function CodeForm({ next }: { next: string }) {
  const { dict } = useI18n()
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({ resolver: zodResolver(createMfaCodeSchema(dict)), defaultValues: { code: '' } })
  const mutation = useVerify(next, (message) => {
    setFormError(message)
    form.setValue('code', '')
    form.setFocus('code')
  })
  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={form.handleSubmit((values) => {
        setFormError(null)
        mutation.mutate({ code: values.code })
      })}
    >
      <FormError message={formError} />
      <Field label={dict.auth.mfaCode} error={form.formState.errors.code?.message} required>
        {(props) => (
          <Input
            {...props}
            inputMode="numeric"
            autoComplete="one-time-code"
            pattern="[0-9 ]*"
            maxLength={7}
            autoFocus
            className="tabular h-12 text-center font-mono text-xl tracking-[0.4em]"
            {...form.register('code')}
          />
        )}
      </Field>
      <SubmitButton pending={mutation.isPending} pendingLabel={dict.auth.verifying}>
        {dict.auth.verify}
      </SubmitButton>
    </form>
  )
}

function RecoveryForm({ next }: { next: string }) {
  const { dict } = useI18n()
  const [formError, setFormError] = useState<string | null>(null)
  const form = useForm({ resolver: zodResolver(createRecoveryCodeSchema(dict)), defaultValues: { recovery_code: '' } })
  const mutation = useVerify(next, (message) => {
    setFormError(message)
    form.setFocus('recovery_code')
  })
  return (
    <form
      noValidate
      className="space-y-4"
      onSubmit={form.handleSubmit((values) => {
        setFormError(null)
        mutation.mutate({ recovery_code: values.recovery_code })
      })}
    >
      <FormError message={formError} />
      <Field label={dict.auth.recoveryCode} error={form.formState.errors.recovery_code?.message} required>
        {(props) => (
          <Input {...props} autoComplete="off" spellCheck={false} autoCapitalize="none" autoFocus className="font-mono" {...form.register('recovery_code')} />
        )}
      </Field>
      <SubmitButton pending={mutation.isPending} pendingLabel={dict.auth.verifying}>
        {dict.auth.verify}
      </SubmitButton>
    </form>
  )
}
