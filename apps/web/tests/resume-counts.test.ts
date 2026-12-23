import { describe, expect, it } from 'vitest'

import { resumeTouches } from '@/lib/pages/queue'

const counts = { late: 3, waiting: 2, draft_posts: 4 }

describe('resumeTouches', () => {
  it('leaves what waits for a decision where it is when new times are given', () => {
    expect(resumeTouches('spread', counts)).toEqual({ moved: 3, stay: 2 })
  })

  it('takes it too when everything late is published or drafted', () => {
    expect(resumeTouches('publish_now', counts)).toEqual({ moved: 5, stay: 0 })
    expect(resumeTouches('draft', counts)).toEqual({ moved: 4, stay: 0 })
  })
})
