import { useRef } from 'react'

/** Fields whose content is work that would be lost. A search box only narrows a list. */
export function holdsWork(field: { tagName?: string; type?: string } | null): boolean {
  return ['INPUT', 'TEXTAREA', 'SELECT'].includes(field?.tagName ?? '') && field?.type !== 'search'
}

/**
 * A tap beside a dialog closes it, and on a phone that happens by accident. Once something has been typed or chosen in
 * it, only Escape, the X and the dialog's own buttons close it.
 */
export function useKeepTyped(handlers: { onOpenAutoFocus?: (event: Event) => void; onInput?: React.InputEventHandler<HTMLDivElement>; onInteractOutside?: (event: CustomEvent) => void }) {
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
    onInteractOutside: (event: CustomEvent) => {
      handlers.onInteractOutside?.(event)
      if (typed.current) event.preventDefault()
    },
  }
}
