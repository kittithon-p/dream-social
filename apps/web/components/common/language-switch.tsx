'use client'

import { useI18n } from '@/components/providers/i18n-provider'

import { LanguagePicker } from './language-picker'

/** Language choice for signed-out pages. */
export function LanguageSwitch() {
  const { locale, setGuestLocale } = useI18n()
  return <LanguagePicker value={locale} onSelect={setGuestLocale} />
}
