'use client'

import { useMutation } from '@tanstack/react-query'
import { MailX } from 'lucide-react'
import Link from 'next/link'
import { useSearchParams } from 'next/navigation'

import { AuthHeading } from '@/components/auth/auth-frame'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button, buttonVariants } from '@/components/ui/button'
import { isApiError } from '@/lib/api/client'
import { noticesApi } from '@/lib/api/notifications'
import { errorMessage } from '@/lib/errors'

/** The link at the foot of the daily digest. Opening the page changes nothing: mail scanners open links too. */
export function UnsubscribeView() {
  const { dict, t } = useI18n()
  const token = useSearchParams().get('t') ?? ''
  const copy = dict.unsubscribe
  const stop = useMutation({ mutationFn: () => noticesApi.unsubscribe(token) })
  const invalid = !token || (stop.isError && isApiError(stop.error) && stop.error.status === 404)
  if (stop.isSuccess) {
    return (
      <div role="status">
        <AuthHeading title={copy.doneTitle} description={t(copy.doneBody, { workspace: stop.data.workspace_name })} />
        <Link href="/settings?tab=notifications" className={buttonVariants({ variant: 'outline' })}>
          {copy.settings}
        </Link>
      </div>
    )
  }
  if (invalid) {
    return (
      <div role="alert">
        <AuthHeading title={copy.invalidTitle} description={copy.invalidBody} />
        <Link href="/settings?tab=notifications" className={buttonVariants({ variant: 'outline' })}>
          {copy.settings}
        </Link>
      </div>
    )
  }
  return (
    <div>
      <AuthHeading title={copy.title} description={copy.body} />
      {stop.isError ? (
        <p role="alert" className="mb-3 text-sm text-destructive">
          {errorMessage(stop.error, dict)}
        </p>
      ) : null}
      <Button type="button" className="w-full" disabled={stop.isPending} onClick={() => stop.mutate()}>
        <MailX aria-hidden />
        {copy.confirm}
      </Button>
    </div>
  )
}
