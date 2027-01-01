import { describe, expect, it } from 'vitest'
import { formatPlainDate, formatPlainRange } from '@/lib/datetime'

describe('dates drawn on the server and in the browser', () => {
  it('write their spaces one way, whatever the language data says', () => {
    for (const text of [formatPlainDate('2026-12-28', 'ru'), formatPlainRange('2026-12-28', '2027-01-02', 'ru'), formatPlainRange('2026-12-28', '2027-01-02', 'en')]) {
      expect(text).not.toMatch(/[\u2009\u202f]/)
    }
  })
})
