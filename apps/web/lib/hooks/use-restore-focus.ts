import { useRef } from 'react'

/**
 * Returns focus to whatever had it before a controlled dialog opened. Radix only does this for its own
 * Trigger elements, so dialogs opened from state would otherwise drop keyboard users on <body>.
 */
export function useRestoreFocus(handlers: { onOpenAutoFocus?: (event: Event) => void; onCloseAutoFocus?: (event: Event) => void }) {
  const previous = useRef<HTMLElement | null>(null)
  return {
    onOpenAutoFocus: (event: Event) => {
      previous.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
      handlers.onOpenAutoFocus?.(event)
    },
    onCloseAutoFocus: (event: Event) => {
      handlers.onCloseAutoFocus?.(event)
      const target = previous.current
      if (!event.defaultPrevented && target?.isConnected && target !== document.body) {
        event.preventDefault()
        target.focus()
      }
    },
  }
}
