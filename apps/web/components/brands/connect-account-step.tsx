'use client'

import { Plug } from 'lucide-react'
import Link from 'next/link'

import { useApp } from '@/components/app/app-context'
import { useI18n } from '@/components/providers/i18n-provider'
import { buttonVariants } from '@/components/ui/button'
import { useSocialAccounts } from '@/lib/api/content-hooks'

/** The next step for a brand that has nowhere to post to yet. */
export function ConnectAccountStep({ brandId }: { brandId: string }) {
  const { can } = useApp()
  return can('social_accounts.manage') && can('social_accounts.read') ? <Step brandId={brandId} /> : null
}

function Step({ brandId }: { brandId: string }) {
  const { dict } = useI18n()
  const { workspaceId, setBrand } = useApp()
  const accounts = useSocialAccounts(workspaceId, brandId)
  if (accounts.data?.length !== 0) return null
  const copy = dict.gettingStarted.steps.account
  return (
    <section className="flex flex-wrap items-center gap-3 rounded-lg border border-primary/30 bg-card p-5">
      <div className="me-auto min-w-0">
        <h2 className="font-semibold">{copy.title}</h2>
        <p className="text-sm text-muted-foreground">{copy.body}</p>
      </div>
      <Link href="/social-accounts" onClick={() => setBrand(brandId)} className={buttonVariants({ size: 'sm' })}>
        <Plug aria-hidden />
        {copy.action}
      </Link>
    </section>
  )
}
