import { describe, expect, it } from 'vitest'

import { composerSignature, dropUnusableBrand, emptyComposerState, withBrand } from '@/lib/composer/payload'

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
