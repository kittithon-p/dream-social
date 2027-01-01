import { AfterApp } from '@/components/auth/after-app'
import { AuthFrame } from '@/components/auth/auth-frame'

export default function AuthLayout({ children }: { children: React.ReactNode }) {
  return (
    <AuthFrame>
      <AfterApp />
      {children}
    </AuthFrame>
  )
}
