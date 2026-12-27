import { useRef } from 'react'

/** Fields whose content is work that would be lost. A search box only narrows a list. */
export function holdsWork(field: { tagName?: string; type?: string } | null): boolean {
  return ['INPUT', 'TEXTAREA', 'SELECT'].includes(field?.tagName ?? '') && field?.type !== 'search'
}

/** What is chosen with a click instead of an input event: tick boxes, switches, days of a calendar, pictures. */
const CHOICES = '[role="checkbox"], [role="switch"], [role="radio"], [data-choice]'

export function isChoice(target: { closest?: (selector: string) => unknown } | null): boolean {
  return Boolean(target?.closest?.(CHOICES))
}

/**
 * A tap beside a dialog closes it, and on a phone that happens by accident. Once something has been typed or chosen in
 * it, only Escape, the X and the dialog's own buttons close it.
 */
export function useKeepTyped(handlers: { onOpenAutoFocus?: (event: Event) => void; onInput?: React.InputEventHandler<HTMLDivElement>; onClick?: React.MouseEventHandler<HTMLDivElement>; onInteractOutside?: (event: CustomEvent) => void }) {
  const typed = useRef(false)
  return {
    onOpenAutoFocus: (event: Event) => {
      typed.current = false
      handlers.onOpenAutoFocus?.(event)
    },
    onInput: (event: React.InputEvent<HTMLDivElement>) => {
      if (event.target instanceof HTMLElement && holdsWork(event.target as HTMLInputElement)) typed.current = true
      handlers.onInput?.(event)
    },
    // Also hears the calendar of a date field, which React counts as part of the dialog.
    onClick: (event: React.MouseEvent<HTMLDivElement>) => {
      if (isChoice(event.target as Element)) typed.current = true
      handlers.onClick?.(event)
    },
    onInteractOutside: (event: CustomEvent) => {
      handlers.onInteractOutside?.(event)
      if (typed.current) event.preventDefault()
    },
  }
}
