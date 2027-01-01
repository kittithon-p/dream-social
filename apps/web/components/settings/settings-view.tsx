'use client'

import { useQueryClient } from '@tanstack/react-query'
import { useSearchParams } from 'next/navigation'

import { useApp } from '@/components/app/app-context'
import { OperatorPlansTab, useOperatorPlans } from '@/components/billing/operator-plans-tab'
import { PlanTab } from '@/components/billing/plan-tab'
import { usePlan } from '@/components/billing/use-plan'
import { PageHeader } from '@/components/common/page-header'
import { PasswordsOffScreen } from '@/components/common/password-input'
import { useI18n } from '@/components/providers/i18n-provider'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { showAddress } from '@/lib/address'
import { billingQuery, grantsQuery, operatorWorkspacesQuery, preferencesQuery, sessionsQuery, setupStatusQuery } from '@/lib/api/queries'
import { useKeptTabs } from '@/lib/hooks/use-kept-tabs'
import { onReach } from '@/lib/reach'

import { NotificationsTab } from './notifications-tab'
import { ProfileTab } from './profile-tab'
import { SecurityTab } from './security-tab'
import { SetupTab } from './setup-tab'
import { WorkspaceTab } from './workspace-tab'

const TABS = ['profile', 'security', 'notifications', 'workspace', 'plan', 'setup', 'operator'] as const
type SettingsTab = (typeof TABS)[number]

export function SettingsView() {
  const { dict } = useI18n()
  const requested = useSearchParams().get('tab')
  const { user, workspaceId, workspaceQuery, can } = useApp()
  const queryClient = useQueryClient()
  // Plans show only where the server has them switched on (it answers 404 otherwise).
  const plans = usePlan().data?.enabled === true
  const operator = useOperatorPlans(user.is_super_admin && workspaceQuery.data?.plans_enabled === true).data !== undefined
  // The setup of the server is for whoever runs it; the API refuses everyone else.
  const tabs = TABS.filter((item) => (item === 'plan' ? plans : item === 'setup' ? user.is_super_admin : item === 'operator' ? operator : true))
  const tab: SettingsTab = tabs.includes(requested as SettingsTab) ? (requested as SettingsTab) : 'profile'
  const keptTab = useKeptTabs(tab)
  const kept = (item: SettingsTab) => ({ ...keptTab(item), className: 'mt-6 data-[state=inactive]:hidden' })
  const label = (item: SettingsTab) => (item === 'notifications' ? dict.notifications.title : item === 'setup' ? dict.setupPage.tab : item === 'plan' ? dict.planPage.tab : item === 'operator' ? dict.planPage.operator.tab : dict.settings.tabs[item])

  // What each tab asks for when it opens; the profile and the workspace are there with the page.
  const ahead: Partial<Record<SettingsTab, () => unknown>> = {
    security: () => [queryClient.prefetchQuery(sessionsQuery()), queryClient.prefetchQuery(grantsQuery())],
    notifications: () => queryClient.prefetchQuery(preferencesQuery(workspaceId)),
    plan: () => (can('billing.manage') ? queryClient.prefetchQuery(billingQuery(workspaceId)) : undefined),
    setup: () => queryClient.prefetchQuery(setupStatusQuery()),
    operator: () => queryClient.prefetchQuery(operatorWorkspacesQuery('')),
  }

  return (
    <div className="space-y-6">
      <PageHeader title={dict.settings.title} description={dict.settings.subtitle} />
      <Tabs value={tab} onValueChange={(next) => showAddress(`/settings?tab=${next}`)}>
        <TabsList className="max-w-full overflow-x-auto">
          {tabs.map((item) => (
            <TabsTrigger key={item} value={item} className="px-3" {...onReach(() => ahead[item]?.())}>
              {label(item)}
            </TabsTrigger>
          ))}
        </TabsList>
        <TabsContent {...kept('profile')}>
          <ProfileTab />
        </TabsContent>
        <TabsContent {...kept('security')}>
          <PasswordsOffScreen value={tab !== 'security'}>
            <SecurityTab />
          </PasswordsOffScreen>
        </TabsContent>
        <TabsContent {...kept('notifications')}>
          {/* What is typed about a workspace goes with it; what is about the person stays. */}
          <NotificationsTab key={workspaceId} />
        </TabsContent>
        <TabsContent {...kept('workspace')}>
          <WorkspaceTab key={workspaceId} />
        </TabsContent>
        {user.is_super_admin ? (
          <TabsContent value="setup" className="mt-6">
            <SetupTab />
          </TabsContent>
        ) : null}
        <TabsContent value="plan" className="mt-6">
          <PlanTab />
        </TabsContent>
        <TabsContent value="operator" className="mt-6">
          <OperatorPlansTab />
        </TabsContent>
      </Tabs>
    </div>
  )
}
