'use client'

import Link from 'next/link'

import { Button, buttonVariants } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import type { LucideIcon } from '@/lib/icons/map'
import { cn } from '@/lib/utils'

type Props = Omit<React.ComponentProps<typeof Button>, 'children' | 'size' | 'aria-label'> & {
  /** What the button does: read by screen readers and shown in the tooltip, also on keyboard focus. */
  label: string
  icon: LucideIcon
  /** Spins the icon and disables the button. */
  pending?: boolean
  destructive?: boolean
}

export function IconButton({ label, icon: Icon, pending = false, destructive = false, disabled, className, variant = 'ghost', ...props }: Props) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button type="button" variant={variant} size="icon-sm" aria-label={label} aria-busy={pending || undefined} disabled={disabled || pending} className={cn(destructive && 'text-destructive hover:text-destructive', className)} {...props}>
          <Icon className={cn(pending && 'animate-spin')} aria-hidden />
        </Button>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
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
