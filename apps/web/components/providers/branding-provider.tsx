'use client'

import { createContext, useContext } from 'react'

import { type Branding, DEFAULT_BRANDING } from '@/lib/branding'

const BrandingContext = createContext<Branding>(DEFAULT_BRANDING)

export function BrandingProvider({ value, children }: { value: Branding; children: React.ReactNode }) {
  return <BrandingContext value={value}>{children}</BrandingContext>
}

export const useBranding = () => useContext(BrandingContext)
