/** Holds who is signed in, and nothing after a sign-out. Writing it reaches every other open tab as a storage event. */
const KEY = 'dream-social:session'

/** Told whenever the server has said who is signed in (fetchMe), so it covers each way of signing in and every page. */
export function announceSession(userId: string | null): void {
  try {
    localStorage.setItem(KEY, userId ?? '')
  } catch {
    // Storage is blocked: the other tabs learn it from their next request.
  }
}

function sessionChanged(userId: string): boolean {
  try {
    const now = localStorage.getItem(KEY)
    return now !== null && now !== userId
  } catch {
    return false
  }
}

/** Calls back when another tab signs out or signs in as somebody else, also for a page that comes back from the browser's history. */
export function watchSession(userId: string, onChange: () => void): () => void {
  const onStorage = (event: StorageEvent) => {
    if (event.key === KEY && sessionChanged(userId)) onChange()
  }
  const onReturn = (event: PageTransitionEvent) => {
    if (event.persisted && sessionChanged(userId)) onChange()
  }
  window.addEventListener('storage', onStorage)
  window.addEventListener('pageshow', onReturn)
  return () => {
    window.removeEventListener('storage', onStorage)
    window.removeEventListener('pageshow', onReturn)
  }
}
