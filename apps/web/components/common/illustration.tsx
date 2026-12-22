'use client'

import Image from 'next/image'

import { useIllustrations } from '@/components/providers/branding-illustrations'
import { cn } from '@/lib/utils'

/** The pictures in public/art: one cut-paper night scene each, the same in light and dark theme. */
export type ArtName = 'analytics' | 'approvals' | 'automation' | 'calendar' | 'drafts' | 'error' | 'first-post' | 'media' | 'no-access' | 'not-found' | 'nothing-failed' | 'onboarding'

const WIDE: ReadonlySet<ArtName> = new Set(['onboarding'])

/**
 * A decorative picture, shown like a small window. It says nothing that the text beside it does not, so it has an
 * empty alt text. The size is reserved before it loads; it is never mirrored for right-to-left languages.
 * Renders nothing when the installation has switched pictures off.
 */
export function Illustration({ name, className, eager = false }: { name: ArtName; className?: string; eager?: boolean }) {
  if (!useIllustrations()) return null
  const [width, height] = WIDE.has(name) ? [1600, 900] : [1280, 720]
  return (
    <Image
      src={`/art/${name}.webp`}
      alt=""
      width={width}
      height={height}
      unoptimized
      loading={eager ? 'eager' : 'lazy'}
      className={cn('h-auto w-full max-w-[22.5rem] rounded-xl dark:border dark:border-border', className)}
    />
  )
}
