import type { EmailChoice, NotificationPreferences } from '@/lib/api/notifications'

/** Only what the person changed, so a newer copy from the server can be laid underneath. */
export interface PreferenceEdits {
  kinds: Record<string, { in_app?: boolean; email?: EmailChoice }>
  digest: { enabled?: boolean; hour?: number }
}

export const NO_EDITS: PreferenceEdits = { kinds: {}, digest: {} }

export function editedPreferences(saved: NotificationPreferences, edits: PreferenceEdits) {
  const kinds = saved.kinds.map((entry) => (entry.locked ? entry : { ...entry, ...edits.kinds[entry.kind] }))
  const digest = { enabled: saved.digest.enabled, hour: saved.digest.hour, ...edits.digest }
  const changed =
    digest.enabled !== saved.digest.enabled ||
    digest.hour !== saved.digest.hour ||
    kinds.some((entry, index) => entry.in_app !== saved.kinds[index]!.in_app || entry.email !== saved.kinds[index]!.email)
  return { kinds, digest, changed }
}
