'use client'

import { RotateCw } from 'lucide-react'

import { Illustration } from '@/components/common/illustration'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'

export default function AppError({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  const { dict, t } = useI18n()
  return (
    <div role="alert" className="mx-auto max-w-lg space-y-4 py-16">
      <Illustration name="error" eager />
      <h1 className="text-xl font-semibold">{dict.states.unexpectedTitle}</h1>
      <p className="text-sm text-muted-foreground">{dict.states.unexpectedBody}</p>
      {error.digest ? <p className="font-mono text-xs text-muted-foreground">{t(dict.states.requestId, { id: error.digest })}</p> : null}
      <Button type="button" variant="outline" onClick={reset}>
        <RotateCw aria-hidden />
        {dict.common.retry}
      </Button>
    </div>
  )
}
