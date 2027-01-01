/**
 * Forms on a page whose typed values have not been saved. Whatever takes the page away asks here first.
 * It lives outside React, because the browser's own events (closing a tab, the back button) need the answer at once.
 */
export interface UnsavedForm {
  /** The form stays on the page as long as only the query changes, as with the tabs of the settings. */
  keptOn?: string
  /** It is about the person, so it stays when another workspace is chosen. */
  ofUser?: boolean
  /** Not typed, but recovery codes that are shown only once. */
  codes?: boolean
}

/** What a step would take away, for the words of the question. */
export type Loss = 'input' | 'codes' | null

const STAYED_AFTER_ALL = 10_000

const forms = new Set<UnsavedForm>()
let released = false
let timer: ReturnType<typeof setTimeout> | undefined
let asker: ((go: () => void, loss: Loss) => void) | null = null
/** How often the page was set out to be left, and the number of the departure that may still happen (0: none). */
let departures = 0
let underway = 0
let arriving: ReturnType<typeof setTimeout> | undefined

export function registerUnsaved(form: UnsavedForm): () => void {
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

function lossOf(lost: (form: UnsavedForm) => boolean): Loss {
  const gone = released ? [] : [...forms].filter(lost)
  if (gone.length === 0) return null
  return gone.some((form) => form.codes) ? 'codes' : 'input'
}

/** What going to an address of this app, or away from it (null), would lose. */
export function lossOnLeaving(to: URL | null, from: { pathname: string; search: string }): Loss {
  return lossOf((form) => !to || to.pathname !== from.pathname || (to.search !== from.search && form.keptOn !== to.pathname))
}

/** The page is being left, and the next one is not there yet. If the page is still here after a while, it stays. */
export function depart(): void {
  clearTimeout(arriving)
  underway = ++departures
  arriving = setTimeout(() => (underway = 0), STAYED_AFTER_ALL)
}

/**
 * Says whether a component was left: it is gone, or its page set out to another one after it stood there. What mounts
 * while that happens belongs to the next page.
 */
export function watchLeaving(): { readonly current: boolean; stand(): () => void } {
  let gone = false
  let since = departures
  return {
    get current() {
      return gone || underway > since
    },
    stand() {
      gone = false
      since = departures
      return () => {
        gone = true
      }
    },
  }
}

/**
 * True from the moment a step that loses the typed values was agreed to (or the session ended) until the forms are
 * gone. A page must not touch the address then: the router would drop the step that is still on its way.
 */
export function leavingNow(): boolean {
  return released
}

/** For a session that has ended: the page goes at once and without a question. */
export function releaseUnsaved(): void {
  depart()
  released = true
}

/**
 * Takes a step that was agreed to. Nothing asks a second time until the forms are gone: when the next page cannot be
 * fetched, the router loads it in full, and the browser would ask again. If the page stays after all, questions return.
 */
export function leave(step: () => void): void {
  depart()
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
 * Runs a step that may lose something, after asking. A step `inPlace`, such as another workspace, loads no other page:
 * a form can still be there after it, so questions do not pause for it. With `keepsUser` the forms of the person stay.
 * `ofUserOnly` asks about those alone, when the rest was agreed to before.
 */
export function beforeLeaving(go: () => void, { inPlace = false, keepsUser = false, ofUserOnly = false } = {}): void {
  const loss = lossOf((form) => (ofUserOnly ? form.ofUser === true : !(keepsUser && form.ofUser)))
  if (asker && loss) asker(inPlace ? go : () => leave(go), loss)
  else {
    if (!inPlace) depart()
    go()
  }
}
