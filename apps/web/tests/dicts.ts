import { readFileSync } from 'node:fs'

import en from '@/i18n/messages/en.json'
import th from '@/i18n/messages/th.json'
import registry from '@/i18n/registry.json'
import type { Dictionary } from '@/lib/i18n'
import { mergeMessages } from '@/lib/i18n/load'

export const enDict: Dictionary = en
export const thDict = mergeMessages(en, th) as Dictionary

/** The texts of every language, as the page gets them. */
export const allDicts: Record<string, Dictionary> = Object.fromEntries(registry.map(({ code }) => [code, mergeMessages(en, JSON.parse(readFileSync(`i18n/messages/${code}.json`, 'utf8'))) as Dictionary]))
