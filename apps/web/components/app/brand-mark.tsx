'use client'

import Image from 'next/image'

import { useBranding } from '@/components/providers/branding-provider'
import { DEFAULT_BRANDING } from '@/lib/branding'
import { cn } from '@/lib/utils'

/** The product mark: a crescent over two lines of a post on a blue tile, the same picture as app/icon.png. */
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
  return <Image src="/art/logo.png" alt="" aria-hidden width={256} height={256} unoptimized loading="eager" className={cn('size-8', className)} />
}
