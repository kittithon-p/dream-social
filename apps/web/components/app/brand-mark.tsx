'use client'

import { useBranding } from '@/components/providers/branding-provider'
import { cn } from '@/lib/utils'

/** The product mark: a crescent over a stacked post card, drawn on a 24px grid with 1.75px strokes. */
export function BrandMark({ className }: { className?: string }) {
  const { logo_url: logo } = useBranding()
  // The operator's logo is served by our own API, which accepts PNG and WebP only.
  // eslint-disable-next-line @next/next/no-img-element
  if (logo) return <img src={logo} alt="" aria-hidden className={cn('size-8 object-contain', className)} />
  return (
    <svg viewBox="0 0 32 32" aria-hidden className={cn('size-8', className)}>
      <rect width="32" height="32" rx="8" fill="#354FCC" />
      <path d="M19.5 7.5a6.5 6.5 0 1 0 5 10.6 5.2 5.2 0 0 1-5-10.6Z" fill="#F8FAFC" />
      <rect x="7" y="18.5" width="12" height="2.2" rx="1.1" fill="#F8FAFC" opacity="0.9" />
      <rect x="7" y="22.5" width="8" height="2.2" rx="1.1" fill="#F8FAFC" opacity="0.6" />
    </svg>
  )
}
