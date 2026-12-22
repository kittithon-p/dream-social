import { mkdirSync, writeFileSync } from 'node:fs'
import { it } from 'vitest'
import { en } from '@/lib/i18n/en'
import { th } from '@/lib/i18n/th'
import { enAudit } from '@/lib/i18n/en-audit'
import { thAudit } from '@/lib/i18n/th-audit'
it('exports', () => {
  mkdirSync('i18n/messages', { recursive: true })
  writeFileSync('i18n/messages/en.json', JSON.stringify({ ...en, audit: enAudit }, null, 2) + '\n')
  writeFileSync('i18n/messages/th.json', JSON.stringify({ ...th, audit: thAudit }, null, 2) + '\n')
})
