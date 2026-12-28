'use client'

import Image from 'next/image'
import { useState } from 'react'

import { BrandMark } from '@/components/app/brand-mark'
import { LanguageSwitch } from '@/components/common/language-switch'
import { useBranding } from '@/components/providers/branding-provider'
import { useIllustrations } from '@/components/providers/branding-illustrations'
import { useI18n } from '@/components/providers/i18n-provider'

/** Split auth layout: form column + navy brand panel (lg and up). */
export function AuthFrame({ children }: { children: React.ReactNode }) {
  const { dict } = useI18n()
  const branding = useBranding()
  return (
    <div className="grid min-h-dvh lg:grid-cols-[minmax(0,1fr)_minmax(0,0.9fr)]">
      <div className="flex flex-col px-6 py-8 sm:px-10">
        <header className="flex items-center justify-between gap-4">
          <div className="flex items-center gap-2.5">
            <BrandMark />
            <span className="font-semibold tracking-tight">{branding.name}</span>
          </div>
          <LanguageSwitch />
        </header>
        <main id="main-content" className="flex flex-1 items-center justify-center py-10">
          <div className="w-full max-w-sm">{children}</div>
        </main>
        <footer>
        <p className="text-xs text-muted-foreground">{dict.auth.trustLine}</p>
        <nav className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
          {branding.terms_url ? <FooterLink href={branding.terms_url}>{dict.auth.terms}</FooterLink> : null}
          {branding.privacy_url ? <FooterLink href={branding.privacy_url}>{dict.auth.privacy}</FooterLink> : null}
          {/* The licence and the source stay reachable whatever the brand. */}
          <FooterLink href={branding.license_url}>{branding.license_name}</FooterLink>
          <FooterLink href={branding.source_url}>{dict.auth.sourceCode}</FooterLink>
        </nav>
        </footer>
      </div>
      <aside className="relative hidden overflow-hidden bg-sidebar text-sidebar-foreground lg:flex lg:flex-col lg:justify-end lg:p-12">
        <AuthPicture />
        <div className="relative max-w-md space-y-3">
          <p className="text-2xl leading-snug font-semibold text-sidebar-accent-foreground">{dict.auth.asideTitle}</p>
          <p className="text-sm text-sidebar-foreground">{dict.auth.asideBody}</p>
        </div>
      </aside>
    </div>
  )
}

function FooterLink({ href, children }: { href: string; children: React.ReactNode }) {
  return (
    <a href={href} target="_blank" rel="noreferrer noopener" className="underline underline-offset-2 hover:text-foreground">
      {children}
    </a>
  )
}

/** The night picture behind the panel text; the week grid stands in when pictures are off or the file fails. */
function AuthPicture() {
  const pictures = useIllustrations()
  const [failed, setFailed] = useState(false)
  if (!pictures || failed) return <AuthPanelGraphic />
  return (
    // As wide as the panel, so that nothing is cut off at the sides; its own night sky continues below it.
    <div className="absolute inset-0 overflow-hidden bg-[rgb(18,23,56)]" aria-hidden>
      <Image src="/art/auth.png" alt="" width={1024} height={1536} unoptimized loading="eager" className="h-auto w-full" onError={() => setFailed(true)} />
    </div>
  )
}

/** A schematic week grid: the product's calendar rendered as an abstract graphic, not stock imagery. */
function AuthPanelGraphic() {
  const slots = [
    [1, 0, 2, 0, 1, 0, 0],
    [0, 2, 0, 1, 0, 2, 0],
    [2, 0, 1, 0, 2, 0, 1],
    [0, 1, 0, 2, 0, 0, 2],
  ]
  return (
    <div className="absolute inset-x-12 top-12 grid grid-cols-7 gap-2 opacity-90" aria-hidden>
      {slots.flatMap((row, rowIndex) =>
        row.map((value, colIndex) => (
          <div key={`${rowIndex}-${colIndex}`} className="flex aspect-square flex-col justify-end gap-1 rounded-md border border-sidebar-border p-1.5">
            {value === 1 ? <span className="h-1.5 rounded-full bg-sidebar-primary" /> : null}
            {value === 2 ? (
              <>
                <span className="h-1.5 rounded-full bg-[#7FD1AE]" />
                <span className="h-1.5 w-2/3 rounded-full bg-sidebar-primary/60" />
              </>
            ) : null}
          </div>
        )),
      )}
    </div>
  )
}

export function AuthHeading({ title, description }: { title: string; description?: React.ReactNode }) {
  return (
    <div className="mb-8 space-y-2">
      <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
      {description ? <p className="text-sm text-muted-foreground">{description}</p> : null}
    </div>
  )
}
