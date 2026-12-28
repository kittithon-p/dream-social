import type { EmailChoice, NotificationPreferences } from '@/lib/api/notifications'

/** Only what the person changed, so a newer copy from the server can be laid underneath. */
export interface PreferenceEdits {
  kinds: Record<string, { in_app?: boolean; email?: EmailChoice }>
  digest: { enabled?: boolean; hour?: number }
}

export const NO_EDITS: PreferenceEdits = { kinds: {}, digest: {} }

/** Leaves out what was put back to the saved value, so it cannot cover a newer choice made elsewhere. */
export function withoutPutBack(edits: PreferenceEdits, saved: NotificationPreferences): PreferenceEdits {
  const before: PreferenceEdits = { kinds: Object.fromEntries(saved.kinds.map(({ kind, in_app, email }) => [kind, { in_app, email }])), digest: { enabled: saved.digest.enabled, hour: saved.digest.hour } }
  return remainingEdits(edits, before)
}

/** What is still unsaved after `sent` was saved: choices made while the request was under way stay. */
export function remainingEdits(current: PreferenceEdits, sent: PreferenceEdits): PreferenceEdits {
  const left = <T extends object>(now: T, before: T | undefined): Partial<T> => Object.fromEntries(Object.entries(now).filter(([key, value]) => value !== (before as Record<string, unknown> | undefined)?.[key])) as Partial<T>
  const kinds = Object.entries(current.kinds).map(([kind, edit]) => [kind, left(edit, sent.kinds[kind])] as const)
  return { kinds: Object.fromEntries(kinds.filter(([, edit]) => Object.keys(edit).length > 0)), digest: left(current.digest, sent.digest) }
}

/** What a save sends: the kinds and the parts of the digest that were changed here, so that the rest keeps what another device chose. */
export function preferencesToSave(saved: NotificationPreferences, edits: PreferenceEdits) {
  // A locked kind cannot be changed, and sending it would be refused.
  const kinds = editedPreferences(saved, edits)
    .kinds.filter((entry) => !entry.locked && Object.keys(edits.kinds[entry.kind] ?? {}).length > 0)
    .map(({ kind, in_app, email }) => ({ kind, in_app, email }))
  return { ...(kinds.length > 0 ? { kinds } : {}), ...(Object.keys(edits.digest).length > 0 ? { digest: edits.digest } : {}) }
}

export function editedPreferences(saved: NotificationPreferences, edits: PreferenceEdits) {
  const kinds = saved.kinds.map((entry) => (entry.locked ? entry : { ...entry, ...edits.kinds[entry.kind] }))
  const digest = { enabled: saved.digest.enabled, hour: saved.digest.hour, ...edits.digest }
  const changed =
    digest.enabled !== saved.digest.enabled ||
    digest.hour !== saved.digest.hour ||
    kinds.some((entry, index) => entry.in_app !== saved.kinds[index]!.in_app || entry.email !== saved.kinds[index]!.email)
  return { kinds, digest, changed }
}
