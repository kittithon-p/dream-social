import { useEffect, useRef } from 'react'

/**
 * After a refused save: the first wrong field is brought into view and gets the keyboard, else the reason beside the
 * save button. Every signal must be a new value on each refusal.
 */
export function useRevealProblem(clientProblem: object | null, serverError: unknown) {
  const ref = useRef<HTMLFormElement>(null)
  useEffect(() => {
    if (!clientProblem && !serverError) return
    const target = ref.current?.querySelector<HTMLElement>('[aria-invalid="true"], [role="alert"]')
    if (!target) return
    target.scrollIntoView({ block: 'center' })
    target.focus({ preventScroll: true })
  }, [clientProblem, serverError])
  return ref
}
