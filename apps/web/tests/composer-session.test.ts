import { describe, expect, it } from 'vitest'

import { adoptPost, composerTarget, followUrl, INITIAL_COMPOSER_SESSION } from '@/lib/pages/composer-session'

describe('composer session', () => {
  it('keeps the form instance when autosave replaces ?n= with ?post=', () => {
    const before = composerTarget(INITIAL_COMPOSER_SESSION, null, 'abc')
    const adopted = adoptPost(INITIAL_COMPOSER_SESSION, 'p1', 'abc')
    // The URL has not caught up yet, then it has.
    expect(composerTarget(followUrl(adopted, null), null, 'abc').formKey).toBe(before.formKey)
    const committed = followUrl(adopted, 'p1')
    expect(composerTarget(committed, 'p1', '')).toEqual({ editingId: null, formKey: before.formKey })
  })

  it('opens a blank form after leaving the created post', () => {
    const committed = followUrl(adoptPost(INITIAL_COMPOSER_SESSION, 'p1', ''), 'p1')
    const left = followUrl(committed, null)
    expect(composerTarget(left, null, '').formKey).not.toBe(composerTarget(committed, 'p1', '').formKey)
  })

  it('loads another post from the API', () => {
    const committed = followUrl(adoptPost(INITIAL_COMPOSER_SESSION, 'p1', ''), 'p1')
    expect(composerTarget(followUrl(committed, 'p2'), 'p2', '').editingId).toBe('p2')
  })

  it('returns the same object when nothing changes', () => {
    expect(followUrl(INITIAL_COMPOSER_SESSION, 'p1')).toBe(INITIAL_COMPOSER_SESSION)
  })
})
