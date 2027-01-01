import { describe, expect, it } from 'vitest'

import type { CalendarItem } from '@/lib/api/content-schemas'
import { liveItems } from '@/lib/pages/dashboard'

describe('what the dashboard counts from the calendar', () => {
  it('leaves out destinations that were cancelled', () => {
    const item = (target_id: string, status: string) => ({ target_id, status }) as CalendarItem
    const items = [item('a', 'SCHEDULED'), item('b', 'CANCELLED'), item('c', 'PUBLISHED'), item('d', 'FAILED')]
    expect(liveItems(items).map((entry) => entry.target_id)).toEqual(['a', 'c', 'd'])
  })
})
