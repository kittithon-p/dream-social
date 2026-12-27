'use client'

import { useId } from 'react'

import { useI18n } from '@/components/providers/i18n-provider'
import { Label } from '@/components/ui/label'
import { cn } from '@/lib/utils'

export interface FieldControlProps {
  id: string
  'aria-invalid': boolean | undefined
  'aria-describedby': string | undefined
  'aria-required'?: boolean
}

/**
 * Label + control + hint + error with correct id wiring. The render prop receives the props the
 * control must spread so screen readers announce the hint and error.
 */
export function Field({
  label,
  hint,
  error,
  required = false,
  optional = false,
  className,
  children,
}: {
  label: React.ReactNode
  hint?: React.ReactNode
  error?: string
  required?: boolean
  optional?: boolean
  className?: string
  children: (props: FieldControlProps) => React.ReactNode
}) {
  const { dict } = useI18n()
  const id = useId()
  const hintId = hint ? `${id}-hint` : undefined
  const errorId = error ? `${id}-error` : undefined
  const describedBy = [errorId, hintId].filter(Boolean).join(' ') || undefined
  return (
    <div className={cn('grid content-start gap-1.5', className)}>
      <Label htmlFor={id} className="text-sm font-medium">
        {label}
        {required ? (
          <span className="text-destructive" aria-hidden>
            *
          </span>
        ) : null}
        {optional ? <span className="font-normal text-muted-foreground">({dict.common.optional})</span> : null}
      </Label>
      {children({ id, 'aria-invalid': error ? true : undefined, 'aria-describedby': describedBy, 'aria-required': required || undefined })}
      {error ? (
        <p id={errorId} className="text-sm text-destructive">
          {error}
        </p>
      ) : null}
      {hint ? (
        <p id={hintId} className="text-xs text-muted-foreground">
          {hint}
        </p>
      ) : null}
    </div>
  )
}

/** Form-level error (API errors not tied to a field). */
export function FormError({ message }: { message: string | null }) {
  if (!message) return null
  return (
    <p role="alert" tabIndex={-1} className="rounded-md border border-destructive/30 bg-destructive-subtle px-3 py-2 text-sm text-destructive-subtle-foreground">
      {message}
    </p>
  )
}