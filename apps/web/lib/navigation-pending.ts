/**
 * Whether a move to another page is still under way. The server reads what a page shows before it sends the page, so a
 * slow read leaves the present screen standing; this is what lets that wait be shown.
 */
let pending = false
const listeners = new Set<() => void>()

function set(next: boolean): void {
  if (pending === next) return
  pending = next
  for (const listener of listeners) listener()
}

/** A destination that only sends the person back to where they are never changes the address. */
function staysAt(to: string, from: string): boolean {
  return to === from || (from === '/social-accounts' && /^\/social-accounts\/[^/?]+$/.test(to))
}

/** A new post is named in the address after its first save; nobody waits for that. */
function onlyNames(to: URL, from: Location, type: string): boolean {
  return type === 'replace' && from.pathname === '/posts/new' && to.pathname === from.pathname && to.searchParams.has('post')
}

export function navigationStarted(url: string, type: string, from: Location = window.location): void {
  const to = new URL(url, from.href)
  if (onlyNames(to, from, type)) return
  set(!staysAt(`${to.pathname}${to.search}`, `${from.pathname}${from.search}`))
}

export const navigationEnded = (): void => set(false)
export const isNavigating = (): boolean => pending
export function watchNavigation(listener: () => void): () => void {
  listeners.add(listener)
  return () => listeners.delete(listener)
}
