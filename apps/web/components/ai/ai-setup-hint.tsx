'use client'

import { useApp } from '@/components/app/app-context'
import { useI18n } from '@/components/providers/i18n-provider'

/** Why AI writing does not work yet, and who can change that. */
export function AiSetupHint() {
  const { dict } = useI18n()
  const copy = dict.writingHelp
  const { can } = useApp()
  if (!can('settings.manage')) return <p className="text-xs text-muted-foreground">{copy.askAdmin}</p>
  return (
    <p className="text-xs text-muted-foreground">
      {copy.notConfigured}{' '}
      {/* A new tab, so that what is being written stays. */}
      <a href="/ai" target="_blank" rel="noopener" className="inline-block py-2 font-medium text-primary underline">
        {copy.setUp}
      </a>
    </p>
  )
}
