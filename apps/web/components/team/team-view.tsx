'use client'

import { useQueryClient } from '@tanstack/react-query'
import { useRouter, useSearchParams } from 'next/navigation'

import { useApp } from '@/components/app/app-context'
import { PageHeader } from '@/components/common/page-header'
import { ForbiddenState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { invitationsQuery, membersQuery, rolesQuery } from '@/lib/api/queries'
import { onReach } from '@/lib/reach'

import { InvitationsPanel } from './invitations-panel'
import { MembersPanel } from './members-panel'
import { RolesPanel } from './roles-panel'

const TABS = ['members', 'invitations', 'roles'] as const
type TeamTab = (typeof TABS)[number]

export function TeamView() {
  const { dict } = useI18n()
  const { workspaceId, can } = useApp()
  const queryClient = useQueryClient()
  const router = useRouter()
  const searchParams = useSearchParams()
  const requested = searchParams.get('tab')
  const canInvite = can('members.manage')
  const available = TABS.filter((tab) => tab !== 'invitations' || canInvite)
  const tab: TeamTab = available.includes(requested as TeamTab) ? (requested as TeamTab) : 'members'

  if (!can('members.read')) {
    return (
      <div className="space-y-6">
        <PageHeader title={dict.team.title} description={dict.team.subtitle} />
        <ForbiddenState permission="members.read" />
      </div>
    )
  }

  const ahead: Record<TeamTab, () => unknown> = {
    members: () => [queryClient.prefetchQuery(membersQuery(workspaceId)), queryClient.prefetchQuery(rolesQuery(workspaceId))],
    invitations: () => [queryClient.prefetchQuery(invitationsQuery(workspaceId)), queryClient.prefetchQuery(rolesQuery(workspaceId))],
    roles: () => queryClient.prefetchQuery(rolesQuery(workspaceId)),
  }

  return (
    <div className="space-y-6">
      <PageHeader title={dict.team.title} description={dict.team.subtitle} />
      <Tabs value={tab} onValueChange={(next) => router.replace(`/team?tab=${next}`, { scroll: false })}>
        <TabsList>
          {available.map((item) => (
            <TabsTrigger key={item} value={item} className="px-3" {...onReach(ahead[item])}>
              {dict.team.tabs[item]}
            </TabsTrigger>
          ))}
        </TabsList>
        <TabsContent value="members" className="mt-4">
          <MembersPanel />
        </TabsContent>
        {canInvite ? (
          <TabsContent value="invitations" className="mt-4">
            <InvitationsPanel />
          </TabsContent>
        ) : null}
        <TabsContent value="roles" className="mt-4">
          <RolesPanel />
        </TabsContent>
      </Tabs>
    </div>
  )
}
