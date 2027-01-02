import type { Metadata } from 'next'

import { AfterApp } from '@/components/auth/after-app'
import { AuthFrame } from '@/components/auth/auth-frame'

// Some of these addresses carry a one-time token: no request of these pages tells where it came from.
export const metadata: Metadata = { referrer: 'no-referrer' }

export default function AuthLayout({ children }: { children: React.ReactNode }) {
  return (
    <AuthFrame>
      <AfterApp />
      {children}
    </AuthFrame>
  )
}
