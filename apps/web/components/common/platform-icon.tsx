import { Glyph } from '@/components/common/glyph'
import { networkOf } from '@/lib/composer/capabilities'
import { NEUTRAL_PLATFORM_ICONS, UNKNOWN_PLATFORM_ICON } from '@/lib/icons/map'
import { PLATFORM_LOGOS } from '@/lib/icons/platform-logos'
import { cn } from '@/lib/utils'

/** The platform's logo, or a neutral mark. Decorative: the caller names the platform in text. */
export function PlatformIcon({ provider, className }: { provider: string; className?: string }) {
  const key = provider.startsWith('youtube') ? 'youtube' : networkOf(provider)
  const logo = PLATFORM_LOGOS[key]
  if (!logo) {
    return <Glyph icon={NEUTRAL_PLATFORM_ICONS[key] ?? UNKNOWN_PLATFORM_ICON} className={cn('size-4 shrink-0', className)} />
  }
  return (
    <svg viewBox="0 0 24 24" className={cn('size-4 shrink-0', className)} fill={logo.color ?? 'currentColor'} aria-hidden focusable="false">
      <path d={logo.path} />
    </svg>
  )
}
