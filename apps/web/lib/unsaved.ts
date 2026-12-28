/**
 * Forms on a page whose typed values have not been saved. Whatever takes the page away asks here first.
 * It lives outside React, because the browser's own events (closing a tab, the back button) need the answer at once.
 */
interface Form {
  /** The form stays on the page as long as only the query changes, as with the tabs of the settings. */
  keptOn?: string
}

const STAYED_AFTER_ALL = 10_000

const forms = new Set<Form>()
let released = false
let timer: ReturnType<typeof setTimeout> | undefined
let asker: ((go: () => void) => void) | null = null

export function registerUnsaved(form: Form): () => void {
  forms.add(form)
  return () => {
    forms.delete(form)
    if (forms.size === 0) hold()
  }
}

function hold(): void {
  clearTimeout(timer)
  released = false
}

/** Whether going to an address of this app, or away from it (null), would lose something typed. */
export function losesInput(to: URL | null, from: { pathname: string; search: string }): boolean {
  if (released) return false
  return [...forms].some((form) => {
    if (!to || to.pathname !== from.pathname) return true
    return to.search !== from.search && form.keptOn !== to.pathname
  })
}

/** For a session that has ended: the page goes at once and without a question. */
export function releaseUnsaved(): void {
  released = true
}

/**
 * Takes a step that was agreed to. Nothing asks a second time until the forms are gone: when the next page cannot be
 * fetched, the router loads it in full, and the browser would ask again. If the page stays after all, questions return.
 */
export function leave(step: () => void): void {
  hold()
  released = true
  timer = setTimeout(hold, STAYED_AFTER_ALL)
  step()
}

export function setAsker(next: typeof asker): () => void {
  asker = next
  return () => {
    if (asker === next) asker = null
  }
}

/**
 * Runs a step that may lose something typed, after asking. A step `inPlace`, such as another workspace, loads no other
 * page: a form can still be there after it, so questions do not pause for it.
 */
export function beforeLeaving(go: () => void, { inPlace = false } = {}): void {
  const step = inPlace ? go : () => leave(go)
  if (asker && losesInput(null, { pathname: '', search: '' })) asker(step)
  else go()
}
