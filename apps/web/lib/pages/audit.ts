import type { AppLocale } from '@/lib/i18n'
import { enAudit } from '@/lib/i18n/en-audit'
import { thAudit } from '@/lib/i18n/th-audit'

/** Human label of an action code, or null when this build does not know it (show the code). */
export function actionLabel(action: string, locale: AppLocale): string | null {
  const labels = locale === 'en' ? enAudit : thAudit
  return Object.hasOwn(labels, action) ? (labels[action] ?? null) : null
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
