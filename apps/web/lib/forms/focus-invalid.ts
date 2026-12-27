/**
 * After a refused submit: brings the first wrong field into view and focuses it. A group (checkboxes) is marked with
 * data-invalid and its first usable control takes the focus.
 */
export function focusFirstInvalid(form: EventTarget | null | undefined) {
  if (!(form instanceof HTMLElement)) return
  // The errors are on screen only after React has rendered them.
  requestAnimationFrame(() => {
    const marked = form.querySelector<HTMLElement>('[aria-invalid="true"], [data-invalid="true"]')
    if (!marked) return
    const control = marked.matches('input, select, textarea, button') ? marked : marked.querySelector<HTMLElement>('input:not(:disabled), select:not(:disabled), textarea:not(:disabled), button:not(:disabled)')
    ;(control ?? marked).scrollIntoView({ block: 'center' })
    control?.focus({ preventScroll: true })
  })
}
