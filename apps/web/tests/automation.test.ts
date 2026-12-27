import { describe, expect, it } from 'vitest'

import { conditionValue, newCondition, ruleProblem, toDraft, toRule, weekdayName, withOperator } from '@/lib/pages/automation'

describe('automation rules', () => {
  it('keeps attach_picture when a saved rule is edited and saved again', () => {
    const saved = toRule({ ...draft(), actions: [{ type: 'create_draft', attach_picture: true }] })
    const again = toRule(toDraft({ ...saved, id: 'r1', status: 'active' } as unknown as Parameters<typeof toDraft>[0], 'b1'))
    expect(again.actions).toEqual([{ type: 'create_draft', attach_picture: true }])
  })

  const draft = () => ({ ...toDraft(null, 'b'), name: 'Rule' })

  it('sends only the settings of the chosen trigger and action', () => {
    const rule = toRule({ ...draft(), trigger: 'scheduled_time', weekdays: [3, 1], atLeast: '9', actions: [{ type: 'send_notification', message: 'hi', template: 'x', use_ai: true }] })
    expect(rule.trigger_config).toEqual({ time: '09:00', weekdays: [1, 3] })
    expect(rule.actions).toEqual([{ type: 'send_notification', message: 'hi' }])
    expect(toRule(draft()).trigger_config).toEqual({})
  })

  it('finds what is missing before asking the server', () => {
    expect(ruleProblem(draft())).toBeNull()
    expect(ruleProblem({ ...draft(), name: ' ' })?.problem).toBe('name')
    expect(ruleProblem({ ...draft(), trigger: 'engagement_threshold' })?.problem).toBe('atLeast')
    expect(ruleProblem({ ...draft(), conditions: [newCondition('tag')] })?.problem).toBe('condition')
    expect(ruleProblem({ ...draft(), conditions: [newCondition('media_available')] })).toBeNull()
    expect(ruleProblem({ ...draft(), actions: [{ type: 'call_webhook' }] })?.problem).toBe('webhook')
  })

  it('writes days and times of a condition in the chosen language', () => {
    const value = (field: string, op: string, raw: string, locale: 'en' | 'th' | 'id' | 'ja') => conditionValue({ field, op, value: raw }, locale)
    expect(value('date', 'before', '2026-12-27', 'th')).toBe('27 ธ.ค. 2569')
    expect(value('date', 'after', '2026-12-27', 'ja')).toBe('2026年12月27日')
    expect([value('time', 'before', '9:30', 'en'), value('time', 'after', '18:05', 'id')]).toEqual(['09:30', '18.05'])
    expect([value('date', 'weekday_is', '1', 'en'), value('tag', 'has', '2026-12-27', 'th')]).toEqual(['Mon', '2026-12-27'])
  })

  it('never takes a date for a day of the week', () => {
    const date = { field: 'date', op: 'before', value: '2026-12-27' }
    expect(withOperator(date, 'after')).toEqual({ ...date, op: 'after' })
    const day = withOperator(date, 'weekday_is')
    expect(day.value).toBe('1')
    expect(withOperator(day, 'before').value).toBe('')
    expect([weekdayName(0, 'en'), weekdayName(6, 'en')]).toEqual(['Sun', 'Sat'])
  })
})
