'use client'

import { Loader2 } from 'lucide-react'

import { useSlow } from '@/lib/hooks/use-slow'
import { cn } from '@/lib/utils'

/**
 * The content of a button that may have to wait. It changes to the spinner and the waiting words only
 * when the wait lasts; the button itself is locked by the caller from the first moment.
 */
export function Waiting({ pending, icon, label, children }: { pending: boolean; icon?: React.ReactNode; label?: React.ReactNode; children?: React.ReactNode }) {
  const slow = useSlow(pending)
  return (
    <>
      {slow ? <Loader2 className="animate-spin" aria-hidden /> : icon}
      {slow ? (label ?? children) : children}
    </>
  )
}

/** A spinner on its own, beside a control that saves by itself: drawn only for a wait that lasts. */
export function SlowSpinner({ pending, label, className }: { pending: boolean; label: string; className?: string }) {
  const slow = useSlow(pending)
  return slow ? <Loader2 className={cn('animate-spin', className)} aria-label={label} /> : null
}

/** The words of a control that may have to wait, without a spinner: they change only when the wait lasts. */
export function WaitingText({ pending, label, children }: { pending: boolean; label: React.ReactNode; children: React.ReactNode }) {
  const slow = useSlow(pending)
  return <>{slow ? label : children}</>
}

/** What is on the page while another answer is asked for: it stays, and fades a little if that takes long. */
export function Kept({ busy, className, children }: { busy: boolean; className?: string; children: React.ReactNode }) {
  const slow = useSlow(busy)
  return (
    <div aria-busy={busy} className={cn('transition-opacity', slow && 'opacity-60', className)}>
      {children}
    </div>
  )
}
