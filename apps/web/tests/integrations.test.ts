import { describe, expect, it } from 'vitest'

import { integrationSchema } from '@/lib/api/integrations'
import { buildIntegration, integrationDetailField, isHttpsUrl, isWebLink, signatureHeader } from '@/lib/pages/integrations'

describe('buildIntegration', () => {
  it('requires the address and key for Ghost', () => {
    expect(buildIntegration('ghost', { name: 'Blog' }, false).missing).toEqual(['base_url', 'admin_api_key'])
  })

  it('keeps stored credentials when the field is left empty on edit', () => {
    const result = buildIntegration('ghost', { name: 'Blog', base_url: 'https://example.com' }, true)
    expect(result.missing).toEqual([])
    expect(result.body.credentials).toBeUndefined()
  })

  it('takes WordPress credentials only as a pair', () => {
    const values = { name: 'Site', base_url: 'https://example.com' }
    expect(buildIntegration('wordpress', values, false).missing).toEqual([])
    expect(buildIntegration('wordpress', { ...values, username: 'a' }, false).missing).toEqual(['app_password'])
  })

  it('sends the poll interval for feeds', () => {
    expect(buildIntegration('rss', { name: 'Feed', base_url: 'https://example.com/f.xml', poll_minutes: '30' }, false).body.config).toEqual({ poll_minutes: 30 })
  })

  it('drops a poll interval whose field was emptied', () => {
    const feed = { name: 'Feed', base_url: 'https://example.com/f.xml', poll_minutes: '' }
    expect(buildIntegration('rss', feed, true, { poll_minutes: 30 }).body.config).toEqual({})
    expect(buildIntegration('rss', feed, true).body.config).toBeUndefined()
    const sheet = { name: 'Sheet', spreadsheet_id: 's', range: '', poll_minutes: '' }
    expect(buildIntegration('google_sheets', sheet, true, { poll_minutes: 30, account_ids: ['a'] }).body.config).toEqual({ spreadsheet_id: 's', range: '', account_ids: ['a'] })
  })
})

describe('integration display', () => {
  it('takes the same webhook addresses as the server', () => {
    expect(['https://example.com/hook', ' https://10.0.0.1:8443/x?y=1 ', 'HTTPS://example.com'].filter((url) => !isHttpsUrl(url))).toEqual([])
    expect(['', 'https://', 'https:///x', 'https:example.com', 'https://a b', 'http://example.com', 'https://user:pw@example.com', 'example.com'].filter(isHttpsUrl)).toEqual([])
  })

  it('finds the field a refused setting belongs to', () => {
    expect(integrationDetailField('google_sheets', 'config.range')).toBe('range')
    expect(integrationDetailField('google_sheets', 'credentials')).toBe('service_account')
    expect(integrationDetailField('google_sheets', 'config.account_ids')).toBeNull()
    expect(integrationDetailField('rss', 'config.range')).toBeNull()
  })

  it('names the signature header and refuses non-web links', () => {
    expect(signatureHeader('ghost')).toBe('X-Ghost-Signature')
    expect(signatureHeader('custom_cms')).toContain('X-DS-Signature')
    expect(isWebLink('javascript:alert(1)')).toBe(false)
  })

  it('parses a list row without a secret', () => {
    const row = integrationSchema.parse({ id: 'i', brand_id: 'b', type: 'rss', name: 'Feed', status: 'active', config: {} })
    expect(row.webhook_secret).toBe('')
  })
})
