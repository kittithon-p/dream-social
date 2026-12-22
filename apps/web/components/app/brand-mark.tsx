'use client'

import { useBranding } from '@/components/providers/branding-provider'
import { DEFAULT_BRANDING } from '@/lib/branding'
import { cn } from '@/lib/utils'

/** The product mark: a crescent over a stacked post card, drawn on a 24px grid with 1.75px strokes. */
export function BrandMark({ className }: { className?: string }) {
  const branding = useBranding()
  const logo = branding.logo_url ?? branding.icon_url
  // The operator's logo is served by our own API, which accepts PNG and WebP only.
  // eslint-disable-next-line @next/next/no-img-element
  if (logo) return <img src={logo} alt="" aria-hidden className={cn('size-8 object-contain', className)} />
  // Another name without a picture gets its initial, not the shipped product's crescent.
  if (branding.name !== DEFAULT_BRANDING.name)
    return (
      <span aria-hidden className={cn('flex size-8 items-center justify-center rounded-lg bg-primary text-sm font-semibold text-primary-foreground', className)}>
        {Array.from(branding.name)[0]}
      </span>
    )
  return (
    <svg viewBox="0 0 32 32" aria-hidden className={cn('size-8', className)}>
      <rect width="32" height="32" rx="8" fill="#354FCC" />
      <path d="M19.5 7.5a6.5 6.5 0 1 0 5 10.6 5.2 5.2 0 0 1-5-10.6Z" fill="#F8FAFC" />
      <rect x="7" y="18.5" width="12" height="2.2" rx="1.1" fill="#F8FAFC" opacity="0.9" />
      <rect x="7" y="22.5" width="8" height="2.2" rx="1.1" fill="#F8FAFC" opacity="0.6" />
    </svg>
  )
}
