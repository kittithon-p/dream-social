import { describe, expect, it } from 'vitest'

import { recoveryCodesSchema } from '@/lib/api/schemas'
import { audienceGone, isOn, plannedTime, withSetting } from '@/lib/composer/target-options'
import { fieldText } from '@/lib/i18n/field-text'

import { thDict } from './dicts'

describe('settings of one account', () => {
  it('reads a time from the API as the server does', () => {
    const at = '2027-01-02T03:00:00.000Z'
    for (const value of ['2027-01-02T10:00:00+07:00', '2027-01-02T03:00:00Z', 1798858800, '1798858800']) expect(plannedTime({ scheduled_publish_time: value })?.toISOString(), String(value)).toBe(at)
    // The server ignores these, so the video follows the visibility.
    for (const value of [undefined, null, '', 0, '0', '2027-01-02', 'tomorrow', true, {}]) expect(plannedTime({ scheduled_publish_time: value }), String(value)).toBeNull()
  })

  it('reads a switch as the server does', () => {
    for (const value of [true, 'true', 'True', 'TRUE', 't', 'T', '1']) expect(isOn(value), String(value)).toBe(true)
    for (const value of [false, 'false', '0', '', 'yes', 'on', 1, null, undefined]) expect(isOn(value), String(value)).toBe(false)
  })

  it('knows when a platform no longer offers the chosen audience', () => {
    const offered = ['FOLLOWER_OF_CREATOR', 'SELF_ONLY']
    expect(audienceGone({ privacy_level: 'PUBLIC_TO_EVERYONE' }, offered)).toBe(true)
    expect(audienceGone({ privacy_level: 'SELF_ONLY' }, offered)).toBe(false)
    // Nothing chosen yet is another matter.
    expect(audienceGone({}, offered)).toBe(false)
  })

  it('leaves out what is empty and keeps the rest', () => {
    const options = { privacy_level: 'private', scheduled_publish_time: '2027-01-02T03:00:00Z', tags: ['a'] }
    expect(withSetting(options, 'scheduled_publish_time', '')).toEqual({ privacy_level: 'private', tags: ['a'] })
  })
})

describe('answers of the server', () => {
  it('shows new recovery codes even without the time they were made', () => {
    expect(recoveryCodesSchema.parse({ recovery_codes: ['a-b'] })).toEqual({ recovery_codes: ['a-b'], recovery_codes_at: null })
  })

  it('names both ends of a number of dates', () => {
    expect(fieldText('give 1 to 50 dates', thDict)).toBe('ใส่ 1 ถึง 50 รายการ')
  })
})
