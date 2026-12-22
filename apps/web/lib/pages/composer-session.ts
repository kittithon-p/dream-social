/**
 * Keeps one composer form instance while autosave turns /posts/new[?n=…] into ?post=<id>, and hands out a
 * fresh instance when the user leaves that post again.
 */
export interface ComposerSession {
  generation: number
  /** Post created by the current form instance. */
  owned: string | null
  /** ?n= value the owning form was opened with; the URL drops it once the post exists. */
  nonce: string
  /** The URL has caught up with the created post. */
  committed: boolean
}

export const INITIAL_COMPOSER_SESSION: ComposerSession = { generation: 0, owned: null, nonce: '', committed: false }

export function adoptPost(session: ComposerSession, postId: string, nonce: string): ComposerSession {
  return { ...session, owned: postId, nonce, committed: false }
}

/** Returns the same object when the URL changes nothing (safe to compare during render). */
export function followUrl(session: ComposerSession, postParam: string | null): ComposerSession {
  if (!session.owned) return session
  if (postParam === session.owned) return session.committed ? session : { ...session, committed: true }
  if (!session.committed) return session
  return { generation: session.generation + 1, owned: null, nonce: '', committed: false }
}

/** editingId: a post to load from the API; formKey: React key of the blank-or-owned form. */
export function composerTarget(session: ComposerSession, postParam: string | null, nonce: string): { editingId: string | null; formKey: string } {
  if (postParam && postParam !== session.owned) return { editingId: postParam, formKey: postParam }
  return { editingId: null, formKey: `new-${session.owned ? session.nonce : nonce}-${session.generation}` }
}
