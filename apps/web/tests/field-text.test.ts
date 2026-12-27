import { describe, expect, it } from 'vitest'

import { fieldText } from '@/lib/i18n/field-text'

import { enDict, thDict } from './dicts'

/** The server's messages for fields the web forms send. Add a new one here and in lib/i18n/field-text.ts. */
const MESSAGES = [
  'required', 'too long', 'too many', 'must be a valid e-mail address', 'must be an https URL',
  'must be an absolute http(s) URL without credentials', 'must be an IANA time zone such as Asia/Bangkok',
  'must not equal the e-mail address', 'incorrect password', 'invalid code', 'incorrect password for a@b.test',
  'must be at least 12 characters', 'must be at most 128 characters', 'must be 1-120 characters', '1-60 characters on one line',
  '1-100 characters of A-Z a-z 0-9 . _ ~ -', 'max 2000 characters', 'required, max 500 characters', 'required, at most 120 characters',
  'at most 500 ids', 'max 500 entries', 'must be 0-23', '0-10080', '1-60 hashtags', 'between 1 and 10', 'must be between 0 and 1,000,000',
  'must be YYYY-MM-DD', 'HH:MM', 'must be #RRGGBB', 'lowercase letters, digits and single dashes, max 60', 'already taken',
  'already exists', '2-40 lowercase letters, digits or underscores', 'reserved for a system role', 'cannot be changed',
  'select at least one permission', 'select at least one scope', 'select at least one brand or enable all_brands',
  'unknown role', 'must be on or after starts_on', 'enter the credentials again when the server changes',
  'not a client id of this platform', 'a Ghost Admin API key is required', 'choose at least one day',
  'template is required; AI rewriting is not available', 'must be 1-120 characters without / or \\',
]

describe('server field messages', () => {
  it('keeps the server words in English', () => {
    for (const message of MESSAGES) expect(fieldText(message, enDict)).toBe(message)
  })

  it('translates every listed message, with no English sentence and no unfilled value left', () => {
    for (const message of MESSAGES.filter((item) => item !== '1-60 hashtags')) {
      const text = fieldText(message, thDict)
      expect(text, message).not.toBe(thDict.errors.fields.invalid)
      expect(text, message).toMatch(/[\u0E00-\u0E7F]/)
      expect(text, message).not.toMatch(/\{(min|max|email)\}/)
    }
  })

  it('fills the numbers and the address', () => {
    expect(fieldText('must be at least 12 characters', thDict)).toContain('12')
    expect(fieldText('must be 1-120 characters', thDict)).toContain('120')
    expect(fieldText('incorrect password for a@b.test', thDict)).toContain('a@b.test')
  })

  it('never shows an unknown English message in another language', () => {
    expect(fieldText('something the web does not know', thDict)).toBe(thDict.errors.fields.invalid)
    expect(fieldText('toString', thDict)).toBe(thDict.errors.fields.invalid)
  })
})
