import en from '@/i18n/messages/en.json'
import th from '@/i18n/messages/th.json'
import type { Dictionary } from '@/lib/i18n'
import { mergeMessages } from '@/lib/i18n/load'

export const enDict: Dictionary = en
export const thDict = mergeMessages(en, th) as Dictionary
