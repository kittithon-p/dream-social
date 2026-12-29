'use client'

import { useEffect, useRef } from 'react'

import { cn } from '@/lib/utils'

/** Room between the bar and a message; more than the page has below the bar when it is scrolled to its end. */
const GAP = 40

/**
 * The buttons of a long form, always in reach at the lower edge. Messages appear above it (see ui/sonner):
 * one that covers the button just pressed would stay there as long as the pointer rests on it.
 */
export function BottomBar({ className, ...props }: React.ComponentProps<'div'>) {
  const bar = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const element = bar.current
    if (!element) return
    const root = document.documentElement.style
    const observer = new ResizeObserver(() => root.setProperty('--toast-bottom', `${element.offsetHeight + GAP}px`))
    observer.observe(element)
    return () => {
      observer.disconnect()
      root.removeProperty('--toast-bottom')
    }
  }, [])
  return (
    <div
      ref={bar}
      className={cn('sticky bottom-0 z-10 -mx-4 flex items-center justify-end border-t border-border bg-background/95 px-4 py-3 backdrop-blur sm:-mx-6 sm:px-6 lg:-mx-8 lg:px-8', className)}
      {...props}
    />
  )
}
