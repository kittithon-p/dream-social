'use client'

import { useBranding } from '@/components/providers/branding-provider'

/** Whether this installation shows pictures. White label switches them off; as shipped they are on. */
export function useIllustrations(): boolean {
  return useBranding().illustrations
}
