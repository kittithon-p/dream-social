import { describe, expect, it } from 'vitest'

import type { NotificationPreferences } from '@/lib/api/notifications'
import { editedPreferences, NO_EDITS } from '@/lib/pages/notification-preferences'

const saved = {
  email_enabled: true,
  kinds: [
    { kind: 'a', in_app: true, email: 'now', locked: false },
    { kind: 'b', in_app: true, email: 'off', locked: false },
  ],
  digest: { enabled: false, hour: 8, timezone: 'Asia/Bangkok' },
} as unknown as NotificationPreferences

describe('unsaved notification choices', () => {
  it('has nothing to save without edits', () => {
    expect(editedPreferences(saved, NO_EDITS).changed).toBe(false)
  })

  it('stay on top of a newer copy from the server', () => {
    const edits = { kinds: { a: { in_app: false } }, digest: { hour: 18 } }
    const newer = { ...saved, kinds: [saved.kinds[0]!, { ...saved.kinds[1]!, email: 'digest' as const }] }
    const result = editedPreferences(newer, edits)
    expect(result.kinds.map((entry) => [entry.in_app, entry.email])).toEqual([[false, 'now'], [true, 'digest']])
    expect(result.digest).toEqual({ enabled: false, hour: 18 })
    expect(result.changed).toBe(true)
  })

  it('is unchanged again when a choice is put back', () => {
    expect(editedPreferences(saved, { kinds: { a: { in_app: true } }, digest: { enabled: false } }).changed).toBe(false)
  })
})
