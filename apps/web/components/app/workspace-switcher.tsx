'use client'

import { Check, ChevronsUpDown, Loader2, Plus } from 'lucide-react'
import { useState } from 'react'

import { roleName } from '@/lib/pages/roles'
import { useI18n } from '@/components/providers/i18n-provider'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { avatarInitial } from '@/lib/initials'
import { cn } from '@/lib/utils'

import { useApp } from './app-context'
import { CreateWorkspaceDialog } from './create-workspace-dialog'

function initials(name: string): string {
  return avatarInitial(name)
}

export function WorkspaceSwitcher({ collapsed }: { collapsed: boolean }) {
  const { dict, t } = useI18n()
  const { workspaces, workspaceSummary, setWorkspace, switchingWorkspace } = useApp()
  const [createOpen, setCreateOpen] = useState(false)
  const roleLine = t(dict.shell.roleLabel, { role: roleName({ key: workspaceSummary.role_key, name: workspaceSummary.role_name }, dict.roleNames) })

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          aria-busy={switchingWorkspace || undefined}
          className={cn(
            'flex w-full items-center gap-2.5 rounded-md border border-sidebar-border bg-sidebar-accent/40 p-1.5 text-start transition-colors hover:bg-sidebar-accent focus-visible:outline-2 focus-visible:outline-sidebar-ring',
            collapsed && 'justify-center border-transparent bg-transparent',
          )}
        >
          <span className="sr-only">{collapsed ? `${dict.shell.switchWorkspace}: ${workspaceSummary.name}` : `${dict.shell.switchWorkspace}: `}</span>
          {/* Drawn by CSS: a decorative letter is not part of the button's words. */}
          <span className="flex size-7 shrink-0 items-center justify-center rounded bg-sidebar-primary text-xs font-semibold text-sidebar before:content-[attr(data-initials)]" data-initials={initials(workspaceSummary.name)} aria-hidden />
          {collapsed ? null : (
            <>
              <span className="min-w-0 flex-1 leading-tight">
                <span dir="auto" className="block truncate text-sm font-medium text-sidebar-accent-foreground">{workspaceSummary.name}</span>
                <span className="block truncate text-xs text-sidebar-muted">{roleLine}</span>
              </span>
              {switchingWorkspace ? (
                <Loader2 className="size-4 shrink-0 animate-spin text-sidebar-muted" aria-hidden />
              ) : (
                <ChevronsUpDown className="size-4 shrink-0 text-sidebar-muted" aria-hidden />
              )}
            </>
          )}
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" side={collapsed ? 'right' : 'bottom'} className="w-64">
          <DropdownMenuLabel className="text-xs text-muted-foreground">{dict.shell.workspaces}</DropdownMenuLabel>
          <DropdownMenuGroup>
            {workspaces.map((workspace) => (
              <DropdownMenuItem key={workspace.id} onSelect={() => setWorkspace(workspace.id)} className="gap-2.5">
                <span className="flex size-6 items-center justify-center rounded bg-secondary text-xs font-semibold" aria-hidden>
                  {initials(workspace.name)}
                </span>
                <span className="min-w-0 flex-1">
                  <span dir="auto" className="block truncate">{workspace.name}</span>
                  <span className="block truncate text-xs text-muted-foreground">{roleName({ key: workspace.role_key, name: workspace.role_name }, dict.roleNames)}</span>
                </span>
                {workspace.id === workspaceSummary.id ? <Check className="size-4 text-primary" aria-label="✓" /> : null}
              </DropdownMenuItem>
            ))}
          </DropdownMenuGroup>
          <DropdownMenuSeparator />
          <DropdownMenuItem onSelect={() => setCreateOpen(true)} className="gap-2.5">
            <Plus className="size-4" aria-hidden />
            {dict.shell.newWorkspace}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <CreateWorkspaceDialog open={createOpen} onOpenChange={setCreateOpen} />
    </>
  )
}
