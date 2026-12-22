import { describe, expect, it } from 'vitest'

import en from '@/i18n/messages/en.json'
import { loadDictionary } from '@/lib/i18n/load'

import { brandStyle, DEFAULT_BRANDING } from '@/lib/branding'

describe('branding', () => {
  it('writes only checked colours into the page', () => {
    expect(brandStyle(DEFAULT_BRANDING)).toBe('')
    expect(brandStyle({ ...DEFAULT_BRANDING, color: '#2F6FDB', color_foreground: '#FFFFFF' })).toContain('--primary: #2F6FDB')
    expect(brandStyle({ ...DEFAULT_BRANDING, color: '#2F6FDB', color_foreground: '#FFFFFF' })).toContain('.dark { --primary: color-mix(')
    expect(brandStyle({ ...DEFAULT_BRANDING, color: '#2F6FDB}body{display:none', color_foreground: '#FFFFFF' })).toBe('')
  })

  it('puts the name of the installation into the texts', async () => {
    expect(en.meta.appName).toBe('{app}')
    expect((await loadDictionary('en')).meta.appName).toBe('Dream Social')
    const branded = await loadDictionary('th', 'Acme $& Desk')
    expect(branded.meta.appName).toBe('Acme $& Desk')
    expect(JSON.stringify(branded)).not.toContain('{app}')
  })
})
