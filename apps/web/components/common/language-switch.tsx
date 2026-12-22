'use client'

import { useI18n } from '@/components/providers/i18n-provider'
import { cn } from '@/lib/utils'

/** Thai / English switch for signed-out pages; each option is written in its own language. */
export function LanguageSwitch() {
  const { dict, locale, setGuestLocale } = useI18n()
  return (
    <div role="group" aria-label={dict.shell.language} className="flex rounded-md border border-border p-0.5 text-xs">
      {(['th', 'en'] as const).map((option) => (
        <button
          key={option}
          type="button"
          lang={option}
          aria-pressed={locale === option}
          onClick={() => setGuestLocale(option)}
          className={cn(
            'min-h-7 min-w-10 rounded px-2 font-medium transition-colors',
            locale === option ? 'bg-secondary text-secondary-foreground' : 'text-muted-foreground hover:text-foreground',
          )}
        >
          {option === 'th' ? 'ไทย' : 'English'}
        </button>
      ))}
    </div>
  )
}
