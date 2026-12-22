import { describe, expect, it } from 'vitest'

import { buildIntegration, guessColumns, sheetConfig } from '@/lib/pages/integrations'

describe('Google Sheets source', () => {
  it('needs a sheet and a key when created, and keeps the stored key on edit', () => {
    expect(buildIntegration('google_sheets', { name: 'S' }, false).missing).toEqual(['spreadsheet_id', 'service_account'])
    const edit = buildIntegration('google_sheets', { name: 'S', spreadsheet_id: 'abc' }, true, { columns: { key: 'ID' }, account_ids: ['a'] })
    expect(edit.missing).toEqual([])
    expect(edit.body.credentials).toBeUndefined()
    // The server replaces the config, so the mapping goes back with it.
    expect(edit.body.config).toEqual({ columns: { key: 'ID' }, account_ids: ['a'], spreadsheet_id: 'abc', range: '' })
  })

  it('suggests columns by their headers without overriding a stored choice', () => {
    expect(guessColumns(['ID', 'หัวข้อ', 'Link', 'Other'])).toEqual({ key: 'ID', title: 'หัวข้อ', url: 'Link' })
    expect(guessColumns(['ID', 'Code'], { key: 'Code', title: 'Gone' })).toEqual({ key: 'Code' })
  })

  it('takes only known parts of a stored config', () => {
    expect(sheetConfig({ spreadsheet_id: 's', client_email: 'x', headers: ['a'], account_ids: ['a', 1] })).toEqual({ spreadsheet_id: 's', account_ids: ['a'] })
  })
})
