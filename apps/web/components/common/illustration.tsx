'use client'

import Image from 'next/image'

import { useIllustrations } from '@/components/providers/branding-illustrations'
import { cn } from '@/lib/utils'

/** The pictures in public/art: one 3D clay night scene each, the same in light and dark theme. */
export const ART_NAMES = ['analytics', 'approvals', 'automation', 'calendar', 'drafts', 'error', 'first-post', 'media', 'no-access', 'not-found', 'nothing-failed', 'onboarding'] as const
export type ArtName = (typeof ART_NAMES)[number]

/**
 * A decorative picture, shown like a small window. It says nothing that the text beside it does not, so it has an
 * empty alt text. The size is reserved before it loads; it is never mirrored for right-to-left languages.
 * Renders nothing when the installation has switched pictures off.
 */
export function Illustration({ name, className, eager = false }: { name: ArtName; className?: string; eager?: boolean }) {
  if (!useIllustrations()) return null
  return (
    <Image
      src={`/art/${name}.png`}
      alt=""
      width={1200}
      height={675}
      unoptimized
      loading={eager ? 'eager' : 'lazy'}
      className={cn('h-auto w-full max-w-[22.5rem] rounded-xl dark:border dark:border-border', className)}
    />
  )
}
