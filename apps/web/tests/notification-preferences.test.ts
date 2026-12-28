import { describe, expect, it } from 'vitest'

import type { NotificationPreferences } from '@/lib/api/notifications'
import { editedPreferences, NO_EDITS, preferencesToSave, remainingEdits, withoutPutBack } from '@/lib/pages/notification-preferences'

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

  it('sends only what was changed here, so that a choice from another device stays', () => {
    expect(preferencesToSave(saved, { kinds: { b: { email: 'digest' }, a: {} }, digest: {} })).toEqual({ kinds: [{ kind: 'b', in_app: true, email: 'digest' }] })
    expect(preferencesToSave(saved, { kinds: {}, digest: { hour: 9 } })).toEqual({ digest: { hour: 9 } })
    const locked = { ...saved, kinds: [{ ...saved.kinds[0]!, locked: true }] }
    expect(preferencesToSave(locked, { kinds: { a: { in_app: false } }, digest: {} })).toEqual({})
  })

  it('stay on top of a newer copy from the server', () => {
    const edits = { kinds: { a: { in_app: false } }, digest: { hour: 18 } }
    const newer = { ...saved, kinds: [saved.kinds[0]!, { ...saved.kinds[1]!, email: 'digest' as const }] }
    const result = editedPreferences(newer, edits)
    expect(result.kinds.map((entry) => [entry.in_app, entry.email])).toEqual([[false, 'now'], [true, 'digest']])
    expect(result.digest).toEqual({ enabled: false, hour: 18 })
    expect(result.changed).toBe(true)
  })

  it('keeps what was chosen while the save was under way, also a choice that was put back', () => {
    const sent = { kinds: { a: { in_app: false } }, digest: { hour: 9 } }
    expect(remainingEdits(sent, sent)).toEqual(NO_EDITS)
    expect(remainingEdits({ kinds: { a: { in_app: true }, b: { email: 'now' } }, digest: { hour: 9, enabled: true } }, sent)).toEqual({ kinds: { a: { in_app: true }, b: { email: 'now' } }, digest: { enabled: true } })
  })

  it('forgets a choice that was put back, so it cannot cover a newer one', () => {
    expect(withoutPutBack({ kinds: { a: { in_app: true, email: 'off' }, b: { email: 'off' } }, digest: { enabled: false, hour: 9 } }, saved)).toEqual({ kinds: { a: { email: 'off' } }, digest: { hour: 9 } })
  })

  it('is unchanged again when a choice is put back', () => {
    expect(editedPreferences(saved, { kinds: { a: { in_app: true } }, digest: { enabled: false } }).changed).toBe(false)
  })
})
