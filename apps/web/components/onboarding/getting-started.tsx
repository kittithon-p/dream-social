'use client'

import { Check } from 'lucide-react'
import Link from 'next/link'

import { useApp } from '@/components/app/app-context'
import { Illustration } from '@/components/common/illustration'
import { useI18n } from '@/components/providers/i18n-provider'
import { buttonVariants } from '@/components/ui/button'
import { useCapabilities, usePosts, useSocialAccounts } from '@/lib/api/content-hooks'
import { setupProgress, type SetupStep } from '@/lib/pages/onboarding'
import { cn } from '@/lib/utils'

const STEP_LINKS: Record<SetupStep, { href: string; permission: string }> = {
  brand: { href: '/brands/new', permission: 'brands.manage' },
  account: { href: '/social-accounts', permission: 'social_accounts.manage' },
  post: { href: '/posts/new', permission: 'posts.draft' },
  publish: { href: '/drafts', permission: 'posts.publish' },
}

/**
 * First-run guide: create a brand, connect an account, write a post, publish it. Renders nothing once all four have
 * happened.
 */
export function GettingStarted({ current, picture = false }: { current?: SetupStep; picture?: boolean }) {
  const { dict } = useI18n()
  const { workspaceId, brands, brandsQuery, can } = useApp()
  const readable = can('brands.read') && can('social_accounts.read') && can('posts.read')
  const hasBrand = brands.some((brand) => brand.status === 'active')
  const accounts = useSocialAccounts(workspaceId, undefined, readable && hasBrand)
  const posts = usePosts(workspaceId, { limit: 1 }, readable && hasBrand)
  const published = usePosts(workspaceId, { status: 'PUBLISHED,PARTIALLY_PUBLISHED', limit: 1 }, readable && hasBrand)
  const capabilities = useCapabilities(workspaceId, readable)
  // The post to publish next, so that the last step opens it instead of a list it may not be in.
  const waiting = usePosts(workspaceId, { status: 'APPROVED,PENDING_REVIEW,DRAFT', limit: 10 }, readable && hasBrand)
  // Stay hidden until the answer is known, so a set-up workspace never flashes the guide.
  if (!readable || !brandsQuery.isSuccess || (hasBrand && (!accounts.isSuccess || !posts.isSuccess || !published.isSuccess))) return null

  const progress = setupProgress({
    brands: hasBrand ? 1 : 0,
    accounts: accounts.data?.length ?? 0,
    posts: posts.data?.pages[0]?.data.length ?? 0,
    published: published.data?.pages[0]?.data.length ?? 0,
  })
  if (!progress.next) return null
  const copy = dict.gettingStarted
  const candidates = waiting.data?.pages[0]?.data ?? []
  const next = candidates.find((post) => post.status === 'APPROVED') ?? candidates.find((post) => post.status === 'PENDING_REVIEW') ?? candidates[0]
  const publishStep = next ? (next.status === 'PENDING_REVIEW' ? { href: '/approvals', action: copy.steps.publish.approve } : { href: `/posts/${next.id}`, action: copy.steps.publish.open }) : null
  const mockAvailable = capabilities.data?.registered_providers.includes('mock') ?? false

  return (
    <section aria-labelledby="getting-started" className="space-y-4 rounded-lg border border-primary/30 bg-card p-5">
      {picture ? <Illustration name="onboarding" eager /> : null}
      <div className="space-y-1">
        <h2 id="getting-started" className="font-semibold">
          {copy.title}
        </h2>
        <p className="text-sm text-muted-foreground">{copy.intro}</p>
      </div>
      <ol className="space-y-3">
        {progress.steps.map((step, index) => {
          const link = STEP_LINKS[step.key]
          const active = progress.next === step.key
          return (
            <li key={step.key} aria-current={active ? 'step' : undefined} className="flex flex-wrap items-start gap-3">
              <span
                className={cn(
                  'tabular flex size-7 shrink-0 items-center justify-center rounded-full border text-xs font-semibold',
                  step.done ? 'border-success bg-success-subtle text-success-subtle-foreground' : active ? 'border-primary bg-primary text-primary-foreground' : 'border-border',
                )}
                aria-hidden
              >
                {step.done ? <Check className="size-4" /> : index + 1}
              </span>
              <div className="min-w-0 flex-1 basis-52 space-y-0.5 text-sm">
                <p className="font-medium">
                  {copy.steps[step.key].title}
                  {step.done ? <span className="sr-only"> ({copy.done})</span> : null}
                </p>
                <p className="text-muted-foreground">{copy.steps[step.key].body}</p>
                {step.key === 'account' && mockAvailable && !step.done ? <p className="text-muted-foreground">{copy.mockHint}</p> : null}
                {active && !can(link.permission) ? <p className="text-muted-foreground">{copy.askAdmin}</p> : null}
              </div>
              {active && current !== step.key && can(link.permission) ? (
                <Link href={step.key === 'publish' && publishStep ? publishStep.href : link.href} className={buttonVariants({ size: 'sm' })}>
                  {step.key === 'publish' && publishStep ? publishStep.action : copy.steps[step.key].action}
                </Link>
              ) : null}
            </li>
          )
        })}
      </ol>
    </section>
  )
}
