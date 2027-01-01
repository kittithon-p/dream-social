'use client'

import Link from 'next/link'

import { Button, buttonVariants } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useSlow } from '@/lib/hooks/use-slow'
import type { LucideIcon } from '@/lib/icons/map'
import { cn } from '@/lib/utils'

type Props = Omit<React.ComponentProps<typeof Button>, 'children' | 'size' | 'aria-label'> & {
  /** What the button does: read by screen readers and shown in the tooltip, also on keyboard focus. */
  label: string
  icon: LucideIcon
  /** Disables the button; a wait that lasts also spins the icon. */
  pending?: boolean
  /** Shown instead of the icon and the name while a wait lasts. */
  pendingIcon?: LucideIcon
  pendingLabel?: string
  destructive?: boolean
}

export function IconButton({ label, icon: Icon, pending = false, pendingIcon: PendingIcon, pendingLabel, destructive = false, disabled, className, variant = 'ghost', ...props }: Props) {
  const slow = useSlow(pending)
  const name = (slow && pendingLabel) || label
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button type="button" variant={variant} size="icon-sm" aria-label={name} aria-busy={pending || undefined} disabled={disabled || pending} className={cn(destructive && 'text-destructive hover:text-destructive', className)} {...props}>
          {slow && PendingIcon ? <PendingIcon className="animate-spin" aria-hidden /> : <Icon className={cn(slow && 'animate-spin')} aria-hidden />}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{name}</TooltipContent>
    </Tooltip>
  )
}

export function IconLink({ label, icon: Icon, href, external = false, className }: { label: string; icon: LucideIcon; href: string; external?: boolean; className?: string }) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Link href={href} aria-label={label} className={cn(buttonVariants({ variant: 'ghost', size: 'icon-sm' }), className)} {...(external ? { target: '_blank', rel: 'noopener noreferrer' } : {})}>
          <Icon aria-hidden />
        </Link>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  )
}
