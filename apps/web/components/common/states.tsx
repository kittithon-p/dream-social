'use client'

import { AlertCircle, Inbox, Lock, RotateCw } from 'lucide-react'

import { Illustration, type ArtName } from '@/components/common/illustration'
import { useIllustrations } from '@/components/providers/branding-illustrations'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { isApiError } from '@/lib/api/client'
import { errorMessage, requestIdOf } from '@/lib/errors'
import { cn } from '@/lib/utils'

export function LoadingState({ label, rows = 4, className }: { label?: string; rows?: number; className?: string }) {
  const { dict } = useI18n()
  return (
    <div role="status" aria-live="polite" aria-busy="true" data-slot="loading-state" className={cn('space-y-3', className)}>
      <span className="sr-only">{label ?? dict.common.loading}</span>
      {Array.from({ length: rows }, (_, index) => (
        <Skeleton key={index} className="h-10 w-full" />
      ))}
    </div>
  )
}

export function EmptyState({
  title,
  description,
  action,
  icon: Icon = Inbox,
  art,
  className,
}: {
  title: string
  description?: string
  action?: React.ReactNode
  icon?: React.ComponentType<{ className?: string }>
  /** A picture for a whole page or a large area; small empty spots keep the icon. */
  art?: ArtName
  className?: string
}) {
  const pictures = useIllustrations()
  return (
    <div className={cn('flex flex-col items-start gap-3 rounded-lg border border-dashed border-border px-6 sm:items-center sm:text-center', art && pictures ? 'py-6' : 'py-10', className)}>
      {art && pictures ? <Illustration name={art} eager /> : <Icon className="size-6 text-muted-foreground" aria-hidden />}
      <div className="space-y-1">
        <p className="font-medium text-foreground">{title}</p>
        {description ? <p className="max-w-md text-sm text-muted-foreground">{description}</p> : null}
      </div>
      {action}
    </div>
  )
}

export function ErrorState({
  error,
  onRetry,
  className,
  compact = false,
}: {
  error: unknown
  onRetry?: () => void
  className?: string
  compact?: boolean
}) {
  const { dict, t } = useI18n()
  const forbidden = isApiError(error) && error.status === 403
  const requestId = requestIdOf(error)
  const Icon = forbidden ? Lock : AlertCircle
  return (
    <div
      role="alert"
      className={cn(
        'flex flex-col items-start gap-3 rounded-lg border border-destructive/30 bg-destructive-subtle px-5 py-5 text-destructive-subtle-foreground',
        compact && 'px-4 py-3',
        className,
      )}
    >
      <div className="flex items-start gap-3">
        <Icon className="mt-1 size-4 shrink-0" aria-hidden />
        <div className="space-y-1">
          <p className="font-medium">{forbidden ? dict.states.forbiddenTitle : dict.states.errorTitle}</p>
          <p className="text-sm">{errorMessage(error, dict)}</p>
          {requestId ? <p className="font-mono text-xs opacity-80">{t(dict.states.requestId, { id: requestId })}</p> : null}
        </div>
      </div>
      {onRetry && !forbidden ? (
        <Button type="button" variant="outline" size="sm" onClick={onRetry} className="ms-7 bg-card">
          <RotateCw aria-hidden />
          {dict.common.retry}
        </Button>
      ) : null}
    </div>
  )
}

export function ForbiddenState({ permission }: { permission: string }) {
  const { dict, t } = useI18n()
  return (
    <EmptyState
      art="no-access"
      icon={Lock}
      title={dict.states.forbiddenTitle}
      // Said in words; the key itself means nothing to the person reading.
      description={t(dict.states.forbiddenBody, { permission: (dict.permissions as Record<string, string>)[permission] ?? permission })}
    />
  )
}

/** Visually hidden live region for async status text (e.g. “saving…”). */
export function LiveStatus({ children }: { children: React.ReactNode }) {
  return (
    <span role="status" aria-live="polite" className="sr-only">
      {children}
    </span>
  )
}
