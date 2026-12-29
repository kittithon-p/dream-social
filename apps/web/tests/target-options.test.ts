import { describe, expect, it } from 'vitest'

import { recoveryCodesSchema } from '@/lib/api/schemas'
import { audienceGone, isOn, plannedTime, withSetting, tiktokAudiences } from '@/lib/composer/target-options'
import { fieldText } from '@/lib/i18n/field-text'

import { thDict } from './dicts'
import { goSource } from './go-sources'

describe('settings of one account', () => {
  it('reads a time from the API as the server does', () => {
    const cases = JSON.parse(goSource('internal/social/adapterkit/testdata/times.json')) as { value: unknown; at: string | null }[]
    expect(cases.length).toBeGreaterThan(40)
    for (const { value, at } of cases) expect(plannedTime({ scheduled_publish_time: value })?.toISOString() ?? null, JSON.stringify(value)).toBe(at)
    expect(plannedTime({})).toBeNull()
  })

  it('reads a switch as the server does', () => {
    for (const value of [true, 'true', 'True', 'TRUE', 't', 'T', '1']) expect(isOn(value), String(value)).toBe(true)
    for (const value of [false, 'false', '0', '', 'yes', 'on', 1, null, undefined]) expect(isOn(value), String(value)).toBe(false)
  })

  it('knows when a platform no longer offers the chosen audience', () => {
    const offered = ['FOLLOWER_OF_CREATOR', 'SELF_ONLY']
    expect(audienceGone({ privacy_level: 'PUBLIC_TO_EVERYONE' }, offered)).toBe(true)
    expect(audienceGone({ privacy_level: 'SELF_ONLY' }, offered)).toBe(false)
    // Without a review everybody but the owner is left out, so a wider choice would only count later.
    expect(tiktokAudiences({ reviewed: true, privacy_levels: offered })).toEqual(offered)
    expect(tiktokAudiences({ reviewed: false, privacy_levels: ['PUBLIC_TO_EVERYONE', 'SELF_ONLY'] })).toEqual(['SELF_ONLY'])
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
    expect(recoveryCodesSchema.parse({ recovery_codes: ['a-b'] })).toEqual({ recovery_codes: ['a-b'] })
    // Null would mean that the last code was used, which takes the codes off the page.
    expect(recoveryCodesSchema.parse({ recovery_codes: ['a-b'] }).recovery_codes_at).toBeUndefined()
  })

  it('names both ends of a number of dates', () => {
    expect(fieldText('give 1 to 50 dates', thDict)).toBe('ใส่ 1 ถึง 50 รายการ')
  })
})
