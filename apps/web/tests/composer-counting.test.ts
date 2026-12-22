import { describe, expect, it } from 'vitest'

import { countCaption, countCodePoints, countGraphemes, countMastodon, countThreads, countUtf16, countXWeighted, limitFor } from '@/lib/composer/counting'

describe('character counting', () => {
  it('counts Thai graphemes without separate vowels and tone marks', () => {
    // น้ำ = น + ้ (Mn) + ำ (Lo, SARA AM is not a combining mark)
    expect(countCodePoints('น้ำ')).toBe(3)
    expect(countGraphemes('น้ำ')).toBe(2)
    // ที่ = ท + ี (Mn) + ่ (Mn)
    expect(countGraphemes('ที่')).toBe(1)
    expect(countGraphemes('สวัสดีครับ')).toBe(7)
  })

  it('counts ZWJ emoji sequences and skin tones as one grapheme', () => {
    expect(countGraphemes('👩‍👩‍👧')).toBe(1)
    expect(countGraphemes('👍🏽')).toBe(1)
    expect(countGraphemes('❤️')).toBe(1)
  })

  it('weights X text like twitter-text: URL = 23, Thai = 1, emoji/CJK = 2', () => {
    expect(countXWeighted('https://sunnybooks.com/tcas69/round-3?utm_source=x')).toBe(23)
    expect(countXWeighted('อ่านต่อ https://a.co')).toBe(8 + 23)
    expect(countXWeighted('😀')).toBe(2)
    expect(countXWeighted('日本')).toBe(4)
    expect(countXWeighted('a—b')).toBe(3)
  })

  it('weights Threads emoji by UTF-8 bytes', () => {
    expect(countThreads('hi😀')).toBe(2 + 4)
    expect(countThreads('☀')).toBe(3)
  })

  it('counts Mastodon URLs as 23 and UTF-16 units for LINE/TikTok', () => {
    expect(countMastodon('see https://example.com/very/long/path')).toBe(4 + 23)
    expect(countUtf16('😀')).toBe(2)
  })

  it('uses platform limits from the matrix', () => {
    expect(limitFor('x', 'feed')).toEqual({ max: 280, method: 'x_weighted' })
    expect(limitFor('bluesky', 'feed')).toEqual({ max: 300, method: 'graphemes' })
    expect(limitFor('tiktok', 'video').max).toBe(2200)
    expect(limitFor('tiktok', 'carousel').max).toBe(4000)
    expect(limitFor('unknown', 'feed').max).toBe(5000)
  })

  it('reports remaining and over-limit state', () => {
    const ok = countCaption('x', 'feed', 'a'.repeat(280))
    expect(ok).toMatchObject({ count: 280, remaining: 0, over: false })
    const over = countCaption('x', 'feed', `${'a'.repeat(258)} https://a.co`)
    expect(over.count).toBe(282)
    expect(over.over).toBe(true)
  })
})
