'use client'

import { LogOut } from 'lucide-react'

import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import type { Me } from '@/lib/api/schemas'
import { useWorkspaceStore } from '@/lib/stores/workspace-store'

import { BrandMark } from './brand-mark'
import { CreateWorkspaceForm } from './create-workspace-dialog'
import { useSignOut } from './use-sign-out'

export function NoWorkspace({ me }: { me: Me }) {
  const { dict } = useI18n()
  const signOut = useSignOut()
  const setWorkspace = useWorkspaceStore((state) => state.setWorkspace)
  return (
    <main id="main-content" className="mx-auto flex min-h-dvh w-full max-w-lg flex-col justify-center gap-8 px-6 py-12">
      <div className="flex items-center justify-between gap-4">
        <BrandMark />
        <Button type="button" variant="ghost" size="sm" onClick={() => signOut.mutate()} disabled={signOut.isPending}>
          <LogOut aria-hidden />
          {dict.shell.signOut}
        </Button>
      </div>
      <div className="space-y-2">
        <h1 className="text-2xl font-semibold tracking-tight">{dict.shell.noWorkspaceTitle}</h1>
        <p className="text-sm text-muted-foreground">{dict.shell.noWorkspaceBody}</p>
        <p dir="auto" className="text-xs text-muted-foreground">{me.user.email}</p>
      </div>
      <div className="rounded-lg border border-border bg-card p-6">
        <CreateWorkspaceForm inDialog={false} onCreated={setWorkspace} />
      </div>
    </main>
  )
}
