'use client'

import { useQueryClient } from '@tanstack/react-query'
import { useRouter, useSearchParams } from 'next/navigation'
import { useEffect, useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { OperatorPlansTab, useOperatorPlans } from '@/components/billing/operator-plans-tab'
import { PlanTab } from '@/components/billing/plan-tab'
import { usePlan } from '@/components/billing/use-plan'
import { PageHeader } from '@/components/common/page-header'
import { PasswordsOffScreen } from '@/components/common/password-input'
import { useI18n } from '@/components/providers/i18n-provider'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

import { NotificationsTab } from './notifications-tab'
import { ProfileTab } from './profile-tab'
import { SecurityTab } from './security-tab'
import { SetupTab } from './setup-tab'
import { WorkspaceTab } from './workspace-tab'

const TABS = ['profile', 'security', 'notifications', 'workspace', 'plan', 'setup', 'operator'] as const
type SettingsTab = (typeof TABS)[number]

export function SettingsView() {
  const { dict } = useI18n()
  const router = useRouter()
  const requested = useSearchParams().get('tab')
  const { user, workspaceQuery } = useApp()
  // Plans show only where the server has them switched on (it answers 404 otherwise).
  const plans = usePlan().data?.enabled === true
  const operator = useOperatorPlans(user.is_super_admin && workspaceQuery.data?.plans_enabled === true).data !== undefined
  // The setup of the server is for whoever runs it; the API refuses everyone else.
  const tabs = TABS.filter((item) => (item === 'plan' ? plans : item === 'setup' ? user.is_super_admin : item === 'operator' ? operator : true))
  const tab: SettingsTab = tabs.includes(requested as SettingsTab) ? (requested as SettingsTab) : 'profile'
  // A form stays mounted once opened, so another tab does not lose what was typed or codes shown only once.
  const [opened, setOpened] = useState<SettingsTab[]>([tab])
  if (!opened.includes(tab)) setOpened([...opened, tab])
  // Coming back to a mounted tab is like opening it: a session or a choice from another device must show.
  const queryClient = useQueryClient()
  useEffect(() => void queryClient.refetchQueries({ type: 'active', stale: true }, { cancelRefetch: false }), [queryClient, tab])
  const kept = (item: SettingsTab) => ({ value: item, forceMount: opened.includes(item) || undefined, className: 'mt-6 data-[state=inactive]:hidden' })
  const label = (item: SettingsTab) => (item === 'notifications' ? dict.notifications.title : item === 'setup' ? dict.setupPage.tab : item === 'plan' ? dict.planPage.tab : item === 'operator' ? dict.planPage.operator.tab : dict.settings.tabs[item])

  return (
    <div className="space-y-6">
      <PageHeader title={dict.settings.title} description={dict.settings.subtitle} />
      <Tabs value={tab} onValueChange={(next) => router.replace(`/settings?tab=${next}`, { scroll: false })}>
        <TabsList className="max-w-full overflow-x-auto">
          {tabs.map((item) => (
            <TabsTrigger key={item} value={item} className="px-3">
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
          <NotificationsTab />
        </TabsContent>
        <TabsContent {...kept('workspace')}>
          <WorkspaceTab />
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
