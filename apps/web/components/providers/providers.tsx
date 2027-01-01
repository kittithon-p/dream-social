'use client'

import { hydrate, MutationCache, QueryCache, QueryClient, QueryClientProvider, type DehydratedState } from '@tanstack/react-query'
import { ThemeProvider } from 'next-themes'
import { Suspense, useEffect, useState } from 'react'

import { NavigationProgress } from '@/components/app/navigation-progress'
import { Toaster } from '@/components/ui/sonner'
import { TooltipProvider } from '@/components/ui/tooltip'
import { isApiError } from '@/lib/api/client'
import { queryKeys } from '@/lib/api/query-keys'
import type { Me } from '@/lib/api/schemas'
import { redirectToLogin, SESSION_LOST_CODES } from '@/lib/auth-redirect'
import { type Branding, DEFAULT_BRANDING } from '@/lib/branding'
import type { AppLocale, Dictionary } from '@/lib/i18n'
import { announceSession } from '@/lib/session-signal'

import { BrandingProvider } from './branding-provider'
import { I18nProvider } from './i18n-provider'

declare module '@tanstack/react-query' {
  interface Register {
    queryMeta: { skipAuthRedirect?: boolean }
    mutationMeta: { skipAuthRedirect?: boolean }
  }
}

function shouldRetry(failureCount: number, error: unknown): boolean {
  if (isApiError(error) && error.status > 0 && error.status < 500) return false
  return failureCount < 2
}

function handleSessionLoss(error: unknown, skip: boolean | undefined): void {
  if (skip) return
  if (isApiError(error) && error.status === 401 && SESSION_LOST_CODES.includes(error.code)) {
    redirectToLogin('expired')
  }
}

function makeQueryClient(): QueryClient {
  return new QueryClient({
    queryCache: new QueryCache({
      onError: (error, query) => handleSessionLoss(error, query.meta?.skipAuthRedirect),
    }),
    mutationCache: new MutationCache({
      onError: (error, _variables, _context, mutation) => handleSessionLoss(error, mutation.meta?.skipAuthRedirect),
    }),
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        retry: shouldRetry,
        refetchOnWindowFocus: true,
      },
      mutations: { retry: false },
    },
  })
}

export function Providers({ children, initialLocale, initialDict, nonce, branding, session }: { children: React.ReactNode; initialLocale: AppLocale; initialDict: Dictionary; nonce?: string; branding?: Branding; session?: DehydratedState }) {
  // `session` holds who is signed in, read by the server for this page.
  const [queryClient] = useState(() => {
    const client = makeQueryClient()
    if (session) hydrate(client, session)
    return client
  })
  const [signedInAs] = useState(() => queryClient.getQueryData<Me>(queryKeys.me)?.user.id)
  // The browser does not ask for it again, so the other tabs are told here (lib/session-signal.ts).
  useEffect(() => {
    if (signedInAs) announceSession(signedInAs)
  }, [signedInAs])
  return (
    <ThemeProvider nonce={nonce} attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
      <QueryClientProvider client={queryClient}>
        <BrandingProvider value={branding ?? DEFAULT_BRANDING}>
          <I18nProvider initialLocale={initialLocale} initialDict={initialDict}>
            <TooltipProvider delayDuration={300}>
              {children}
              <Toaster />
              <Suspense fallback={null}>
                <NavigationProgress />
              </Suspense>
            </TooltipProvider>
          </I18nProvider>
        </BrandingProvider>
      </QueryClientProvider>
    </ThemeProvider>
  )
}
