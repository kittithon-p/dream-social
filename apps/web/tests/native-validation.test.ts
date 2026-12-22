import { describe, expect, it } from 'vitest'

import { invalidMessage, type InvalidField } from '@/lib/forms/native'

import { thDict as th } from './dicts'

const field = (type: string, problem: keyof InvalidField['validity'], extra: Partial<InvalidField> = {}): InvalidField => ({
  type,
  validity: { valueMissing: false, typeMismatch: false, badInput: false, rangeUnderflow: false, rangeOverflow: false, stepMismatch: false, [problem]: true },
  ...extra,
})

describe('invalidMessage', () => {
  it('says what is wrong in the language of the app, not of the browser', () => {
    expect(invalidMessage(field('date', 'valueMissing'), th)).toBe(th.validation.required)
    expect(invalidMessage(field('email', 'typeMismatch'), th)).toBe(th.validation.email)
    expect(invalidMessage(field('url', 'typeMismatch'), th)).toBe(th.validation.url)
    expect(invalidMessage(field('number', 'rangeOverflow', { max: '12' }), th)).toContain('12')
    expect(invalidMessage(field('number', 'rangeUnderflow', { min: '1' }), th)).toContain('1')
    expect(invalidMessage(field('text', 'badInput'), th)).toBe(th.validation.invalid)
  })
})
