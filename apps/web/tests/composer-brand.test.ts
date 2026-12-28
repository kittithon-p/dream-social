import { describe, expect, it } from 'vitest'

import { composerSignature, contentChanged, dropUnusableBrand, emptyComposerState, hasContent, withBrand } from '@/lib/composer/payload'

describe('withBrand', () => {
  it('keeps a preselected brand after the first save, so the saved post is not seen as edited', () => {
    const typed = { ...emptyComposerState(''), caption: 'hello' }
    const sent = withBrand(typed, undefined, 'b1')
    expect(sent.brandId).toBe('b1')
    expect(composerSignature(withBrand(typed, 'b1', ''))).toBe(composerSignature(sent))
  })

  it('leaves a chosen brand alone', () => {
    expect(withBrand(emptyComposerState('b2'), undefined, 'b1').brandId).toBe('b2')
  })
})

describe('dropUnusableBrand', () => {
  it('forgets the brand of an article that is archived or gone, so another one can be chosen', () => {
    const fromArticle = emptyComposerState('old')
    expect(withBrand(dropUnusableBrand(fromArticle, ['b1']), undefined, 'b1').brandId).toBe('b1')
    expect(dropUnusableBrand(fromArticle, ['b1', 'b2']).brandId).toBe('')
  })

  it('forgets the accounts, media and campaign of that brand too, but keeps the text', () => {
    const fromCampaign = { ...emptyComposerState('old'), caption: 'text', campaignId: 'c1', accountIds: ['a1'] }
    expect(dropUnusableBrand(fromCampaign, ['b1'])).toMatchObject({ brandId: '', campaignId: '', accountIds: [], media: [], caption: 'text' })
    expect(dropUnusableBrand(fromCampaign, ['old']).campaignId).toBe('c1')
  })

  it('keeps a brand that can be written for, and waits while the brands are unknown', () => {
    expect(dropUnusableBrand(emptyComposerState('b1'), ['b1']).brandId).toBe('b1')
    expect(dropUnusableBrand(emptyComposerState('old'), null).brandId).toBe('old')
  })

  it('shows the saved brand once the post exists, so it is not seen as edited for ever', () => {
    const fromArticle = emptyComposerState('old')
    const sent = withBrand(dropUnusableBrand(fromArticle, ['b1']), undefined, 'b1')
    expect(composerSignature(withBrand(fromArticle, 'b1', 'b1'))).toBe(composerSignature(sent))
  })
})

describe('what counts as a change', () => {
  const post = { ...emptyComposerState('b1'), title: 'Name', caption: 'hello', accountIds: ['a'] }

  it('keeps the approval when only the title differs, as the server does', () => {
    const saved = composerSignature(post)
    expect(contentChanged(saved, composerSignature({ ...post, title: 'Other' }))).toBe(false)
    expect(contentChanged(saved, composerSignature({ ...post, caption: 'hello!' }))).toBe(true)
    expect(contentChanged(saved, composerSignature({ ...post, accountIds: [] }))).toBe(true)
  })

  it('saves a post that has text for one platform only', () => {
    const empty = emptyComposerState('b1')
    expect(hasContent({ ...empty, accountIds: ['a'], campaignId: 'c' })).toBe(false)
    expect(hasContent({ ...empty, overrides: { facebook: { caption: ' ' } } })).toBe(false)
    expect(hasContent({ ...empty, overrides: { facebook: { caption: 'x' } } })).toBe(true)
    expect(hasContent({ ...empty, overrides: { facebook: { first_comment: 'x' } } })).toBe(true)
    expect(hasContent({ ...empty, firstComment: 'x' })).toBe(true)
  })

  it('counts what was entered for a chosen account and the end of the post', () => {
    const empty = { ...emptyComposerState('b1'), accountIds: ['a'] }
    expect(hasContent({ ...empty, targetOptions: { a: {}, other: { title: 'x' } } })).toBe(false)
    expect(hasContent({ ...empty, targetOptions: { a: { title: 'My video' } } })).toBe(true)
    expect(hasContent({ ...empty, expiresAt: '2027-01-02T10:00' })).toBe(true)
    expect(hasContent({ ...empty, utm: { ...empty.utm, utm_source: 'x' } })).toBe(true)
  })
})
