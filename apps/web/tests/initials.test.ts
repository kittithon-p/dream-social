import { describe, expect, it } from 'vitest'

import { avatarInitial } from '@/lib/initials'

describe('avatarInitial', () => {
  it.each([
    ['เจ้าของระบบ', 'จ'],
    ['แสงดาว', 'ส'],
    ['ไพลิน', 'พ'],
    ['  สมชาย', 'ส'],
    ['กิ่งแก้ว', 'ก'],
    ['BlueHarbor', 'B'],
    ['shop4you', 'S'],
    ['@@@', '?'],
    ['', '?'],
  ])('%s → %s', (name, expected) => {
    expect(avatarInitial(name)).toBe(expected)
  })
})
