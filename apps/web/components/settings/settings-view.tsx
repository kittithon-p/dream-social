'use client'

import { useRouter, useSearchParams } from 'next/navigation'

import { PageHeader } from '@/components/common/page-header'
import { useI18n } from '@/components/providers/i18n-provider'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

import { ProfileTab } from './profile-tab'
import { SecurityTab } from './security-tab'
import { WorkspaceTab } from './workspace-tab'

const TABS = ['profile', 'security', 'workspace'] as const
type SettingsTab = (typeof TABS)[number]

export function SettingsView() {
  const { dict } = useI18n()
  const router = useRouter()
  const requested = useSearchParams().get('tab')
  const tab: SettingsTab = TABS.includes(requested as SettingsTab) ? (requested as SettingsTab) : 'profile'

  return (
    <div className="space-y-6">
      <PageHeader title={dict.settings.title} description={dict.settings.subtitle} />
      <Tabs value={tab} onValueChange={(next) => router.replace(`/settings?tab=${next}`, { scroll: false })}>
        <TabsList>
          {TABS.map((item) => (
            <TabsTrigger key={item} value={item} className="px-3">
              {dict.settings.tabs[item]}
            </TabsTrigger>
          ))}
        </TabsList>
        <TabsContent value="profile" className="mt-6">
          <ProfileTab />
        </TabsContent>
        <TabsContent value="security" className="mt-6">
          <SecurityTab />
        </TabsContent>
        <TabsContent value="workspace" className="mt-6">
          <WorkspaceTab />
        </TabsContent>
      </Tabs>
    </div>
  )
}
