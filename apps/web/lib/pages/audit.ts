import type { Dictionary } from '@/lib/i18n'

/** Human label of an action code, or null when this build does not know it (show the code). */
export function actionLabel(action: string, labels: Dictionary['audit']): string | null {
  return Object.hasOwn(labels, action) ? ((labels as Record<string, string>)[action] ?? null) : null
}

const NAME_KEYS = ['name', 'title', 'filename', 'client_name', 'email'] as const

/** The object's name as recorded with the event, when the API gives one. */
export function targetName(metadata: Record<string, unknown>): string | null {
  for (const key of NAME_KEYS) {
    const value = metadata[key]
    if (typeof value === 'string' && value.trim()) return value
  }
  return null
}
