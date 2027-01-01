import { describe, expect, it } from 'vitest'

import { buildLink, compactOverrides, insertAt, normalizeHashtags, overrideFromSaved, parseHashtagInput, renderForProvider, type RenderInput } from '@/lib/composer/render'

const base: RenderInput = {
  caption: 'โปรโมชันเปิดร้านใหม่',
  firstComment: '',
  linkUrl: '',
  utm: {},
  hashtags: [],
  overrides: {},
}

describe('hashtags', () => {
  it('normalizes and de-duplicates case-insensitively', () => {
    expect(normalizeHashtags(['#Sale24', 'sale24', ' # new menu ', '', '##กาแฟ'])).toEqual(['Sale24', 'newmenu', 'กาแฟ'])
    expect(parseHashtagInput('#sale24, #newmenu  coffee')).toEqual(['sale24', 'newmenu', 'coffee'])
  })
})

describe('hashtags already written', () => {
  // The same cases are in internal/posts/compose/compose_test.go: the preview and the text that is sent agree.
  it.each([
    ['Big news #COVID-19 update', 'COVID-19', 'Big news #COVID-19 update'],
    ['Version #V1.0 is out', 'v1.0', 'Version #V1.0 is out'],
    ['Version #v1.0.', 'v1.0', 'Version #v1.0.'],
    ['Big news #COVID-1984', 'COVID-19', 'Big news #COVID-1984\n\n#COVID-19'],
    ['Version #v1.0.1', 'v1.0', 'Version #v1.0.1\n\n#v1.0'],
    ['On #sale-now', 'sale', 'On #sale-now'],
  ])('%s + %s', (caption, tag, want) => {
    expect(renderForProvider({ ...base, caption, hashtags: [tag] }, 'facebook', 'feed').caption).toBe(want)
  })
})

describe('UTM builder', () => {
  it('returns the link untouched without UTM or campaign value', () => {
    expect(buildLink('https://example.com/a?x=1', {}, 'facebook')).toBe('https://example.com/a?x=1')
  })

  it('fills defaults, replaces {provider} and keeps other params', () => {
    const link = buildLink('https://example.com/a?x=1', { utm_content: 'post-{provider}' }, 'facebook', 'sale24')
    const url = new URL(link)
    expect(url.searchParams.get('utm_source')).toBe('facebook')
    expect(url.searchParams.get('utm_medium')).toBe('social')
    expect(url.searchParams.get('utm_campaign')).toBe('sale24')
    expect(url.searchParams.get('utm_content')).toBe('post-facebook')
    expect(url.searchParams.get('x')).toBe('1')
  })

  it('keeps every parameter of a link, also oddly written ones', () => {
    // The same case is in internal/posts/compose/compose_test.go: the preview and the link that is sent agree.
    expect(buildLink('https://x.test/item?variants=red;blue&off=100%&q=%E0%B8%81+x&flag&&a=1&a=2#top', {}, 'x', 'sale')).toBe(
      'https://x.test/item?a=1&a=2&flag=&off=100%25&q=%E0%B8%81+x&utm_campaign=sale&utm_medium=social&utm_source=x&variants=red%3Bblue#top',
    )
  })

  it('lets explicit values win over defaults and rejects invalid links', () => {
    const url = new URL(buildLink('https://a.co', { utm_source: 'newsletter', utm_campaign: 'own' }, 'x', 'campaign'))
    expect(url.searchParams.get('utm_source')).toBe('newsletter')
    expect(url.searchParams.get('utm_campaign')).toBe('own')
    expect(buildLink('ftp://a.co', { utm_source: 'x' }, 'x')).toBe('')
    expect(buildLink('not a url', {}, 'x')).toBe('')
  })
})

describe('renderForProvider', () => {
  it('applies platform overrides and falls back to the main caption', () => {
    const input = { ...base, overrides: { x: { caption: 'สั้น ๆ สำหรับ X' }, facebook: { caption: '' } } }
    expect(renderForProvider(input, 'x', 'feed').caption).toBe('สั้น ๆ สำหรับ X')
    expect(renderForProvider(input, 'facebook', 'feed').caption).toBe(base.caption)
  })

  it('takes a field with only spaces as empty, as the server does', () => {
    const input = { ...base, firstComment: 'Main comment', overrides: { x: { caption: '  ', first_comment: ' \n ' } } }
    expect(renderForProvider(input, 'x', 'feed').caption).toBe(base.caption)
    expect(renderForProvider(input, 'x', 'feed').firstComment).toBe('Main comment')
  })

  it('appends hashtags that are not already in the caption', () => {
    const input = { ...base, caption: 'อัปเดต #SALE24', hashtags: ['sale24', 'newmenu'] }
    const out = renderForProvider(input, 'facebook', 'feed')
    expect(out.caption).toBe('อัปเดต #SALE24\n\n#newmenu')
    expect(out.hashtagCount).toBe(2)
  })

  it('appends the UTM link inline only for providers without a link field', () => {
    const input = { ...base, linkUrl: 'https://example.com/sale', utm: { utm_campaign: 'r3' } }
    const x = renderForProvider(input, 'x', 'feed')
    expect(x.caption.split('\n').at(-1)).toBe(x.linkUrl)
    expect(x.linkUrl).toContain('utm_source=x')
    // URL counts as 23 on X
    expect(x.chars.count).toBe(renderForProvider({ ...input, linkUrl: '' }, 'x', 'feed').chars.count + 1 + 23)
    const fb = renderForProvider(input, 'facebook', 'feed')
    expect(fb.caption).toBe(base.caption)
    expect(fb.linkUrl).toContain('utm_source=facebook')
  })

  it('puts the link into the text once, for every platform that sends it there', () => {
    const input = { ...base, linkUrl: 'https://example.com/sale', utm: { utm_campaign: 'r3' } }
    for (const provider of ['x', 'threads', 'bluesky', 'mastodon', 'line_oa', 'linkedin', 'youtube']) {
      expect(renderForProvider(input, provider, 'feed').caption, provider).toContain('utm_campaign=r3')
      const written = renderForProvider({ ...input, caption: 'ดู https://example.com/sale' }, provider, 'feed')
      expect([written.caption, written.linkUrl], provider).toEqual(['ดู https://example.com/sale', 'https://example.com/sale'])
    }
  })

  it('normalizes CRLF and trims', () => {
    expect(renderForProvider({ ...base, caption: '  a\r\nb  ' }, 'facebook', 'feed').caption).toBe('a\nb')
  })
})

describe('editing helpers', () => {
  it('drops empty overrides', () => {
    expect(compactOverrides({ x: { caption: ' ' }, threads: { caption: 'hi', first_comment: '' } })).toEqual({ threads: { caption: 'hi' } })
  })

  it('keeps a text that is none on purpose', () => {
    const saved = { x: { caption: '', first_comment: ' ' }, threads: { caption: 'hi' } }
    const overrides = Object.fromEntries(Object.entries(saved).map(([provider, value]) => [provider, overrideFromSaved(value)]))
    expect(compactOverrides(overrides)).toEqual({ x: { caption: '', first_comment: '' }, threads: { caption: 'hi' } })
    const input: RenderInput = { caption: 'main', firstComment: 'comment', linkUrl: '', utm: {}, hashtags: ['cat'], overrides }
    expect(renderForProvider(input, 'x', 'feed')).toMatchObject({ caption: '#cat', firstComment: '' })
    expect(renderForProvider(input, 'threads', 'feed')).toMatchObject({ caption: 'hi\n\n#cat', firstComment: 'comment' })
    // Written and emptied on the page, it stands for the main text again.
    expect(renderForProvider({ ...input, overrides: { x: { caption: '' } } }, 'x', 'feed').caption).toBe('main\n\n#cat')
  })

  it('inserts text at the caret', () => {
    expect(insertAt('abcd', '😀', 2)).toEqual({ value: 'ab😀cd', caret: 4 })
    expect(insertAt('abcd', 'X', 1, 3)).toEqual({ value: 'aXd', caret: 2 })
  })
})
