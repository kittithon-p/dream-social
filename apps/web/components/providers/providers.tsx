'use client'

import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { ThemeProvider } from 'next-themes'
import { useState } from 'react'

import { Toaster } from '@/components/ui/sonner'
import { TooltipProvider } from '@/components/ui/tooltip'
import { isApiError } from '@/lib/api/client'
import { redirectToLogin, SESSION_LOST_CODES } from '@/lib/auth-redirect'
import { type Branding, DEFAULT_BRANDING } from '@/lib/branding'
import type { AppLocale, Dictionary } from '@/lib/i18n'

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

export function Providers({ children, initialLocale, initialDict, nonce, branding }: { children: React.ReactNode; initialLocale: AppLocale; initialDict: Dictionary; nonce?: string; branding?: Branding }) {
  const [queryClient] = useState(makeQueryClient)
  return (
    <ThemeProvider nonce={nonce} attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
      <QueryClientProvider client={queryClient}>
        <BrandingProvider value={branding ?? DEFAULT_BRANDING}>
          <I18nProvider initialLocale={initialLocale} initialDict={initialDict}>
            <TooltipProvider delayDuration={300}>
              {children}
              <Toaster />
            </TooltipProvider>
          </I18nProvider>
        </BrandingProvider>
      </QueryClientProvider>
    </ThemeProvider>
  )
}
