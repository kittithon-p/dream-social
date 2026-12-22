import { describe, expect, it } from 'vitest'

import { composerSignature, emptyComposerState, withBrand } from '@/lib/composer/payload'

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
