import { HydrationBoundary } from '@tanstack/react-query'
import { headers } from 'next/headers'
import { redirect } from 'next/navigation'

import { AppShell } from '@/components/app/app-shell'
import { ChoicesProvider } from '@/components/app/choices'
import { billingQuery, brandsQuery, notificationsQuery, planQuery, workspaceQuery } from '@/lib/api/queries'
import { loginUrl, SESSION_LOST_CODES } from '@/lib/auth-redirect'
import { handOver, loadFrame, requestChoices, requestScope, signedIn } from '@/lib/server/scope'

export default async function AppLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  const { error } = await signedIn()
  // Said before anything is drawn, with the same address and reason the browser would give (lib/auth-redirect.ts).
  if (error && error.status === 401 && SESSION_LOST_CODES.includes(error.code)) {
    redirect(loginUrl((await headers()).get('x-ds-path') ?? '/', error.code === 'session_expired' ? 'expired' : undefined))
  }
  const [choices, scope] = await Promise.all([requestChoices(), requestScope(), loadFrame()])
  // Everything the frame asks for; a key left out here is drawn as loading on the server.
  const frame = scope
    ? handOver(scope.client, [workspaceQuery, brandsQuery, notificationsQuery, planQuery, billingQuery].map((query) => query(scope.workspaceId).queryKey))
    : undefined
  return (
    <ChoicesProvider value={choices}>
      <HydrationBoundary state={frame}>
        <AppShell>{children}</AppShell>
      </HydrationBoundary>
    </ChoicesProvider>
  )
}
