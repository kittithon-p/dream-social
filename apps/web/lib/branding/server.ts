import 'server-only'
import { cache } from 'react'

import { type Branding, DEFAULT_BRANDING } from '.'

/** Read once per request; the API caches nothing that a restart with a new brand would keep. */
export const loadBranding = cache(async (): Promise<Branding> => {
  const origin = process.env.API_ORIGIN ?? 'http://localhost:8080'
  try {
    const response = await fetch(`${origin}/api/v1/branding`, { next: { revalidate: 60 }, signal: AbortSignal.timeout(2000) })
    if (!response.ok) return DEFAULT_BRANDING
    const body = (await response.json()) as { data?: Branding }
    return body.data?.name ? body.data : DEFAULT_BRANDING
  } catch {
    return DEFAULT_BRANDING
  }
})
