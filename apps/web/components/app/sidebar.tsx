'use client'

import { PanelLeftClose, PanelLeftOpen } from 'lucide-react'
import Link from 'next/link'
import { usePathname } from 'next/navigation'

import { useI18n } from '@/components/providers/i18n-provider'
import { Sheet, SheetContent, SheetDescription, SheetTitle } from '@/components/ui/sheet'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useMediaQuery } from '@/lib/hooks/use-media-query'
import { isNavItemActive, NAV_GROUPS, type NavItem, CURRENT_PHASE } from '@/lib/navigation'
import { useUiStore } from '@/lib/stores/ui-store'
import { cn } from '@/lib/utils'

import { useApp } from './app-context'
import { BrandMark } from './brand-mark'
import { WorkspaceSwitcher } from './workspace-switcher'

/** Desktop: persistent navy rail (collapsible). Tablet/mobile: the same nav in a left drawer. */
export function Sidebar() {
  const { dict } = useI18n()
  const isDesktop = useMediaQuery('(min-width: 1024px)', true)
  const collapsedPreference = useUiStore((state) => state.sidebarCollapsed)
  const toggleSidebar = useUiStore((state) => state.toggleSidebar)
  const mobileOpen = useUiStore((state) => state.mobileNavOpen)
  const setMobileOpen = useUiStore((state) => state.setMobileNavOpen)
  const collapsed = isDesktop && collapsedPreference

  return (
    <>
      <aside
        className={cn(
          'sticky top-0 hidden h-dvh shrink-0 flex-col border-e border-sidebar-border bg-sidebar text-sidebar-foreground lg:flex',
          collapsed ? 'w-[4.25rem]' : 'w-64',
        )}
      >
        <div className={cn('flex h-16 items-center gap-2.5 px-4', collapsed && 'justify-center px-0')}>
          <BrandMark className="size-8 shrink-0" />
          {collapsed ? null : <span className="text-[0.95rem] font-semibold tracking-tight text-sidebar-accent-foreground">Dream Social</span>}
        </div>
        <div className={cn('px-3 pb-3', collapsed && 'px-2')}>
          <WorkspaceSwitcher collapsed={collapsed} />
        </div>
        <NavList collapsed={collapsed} />
        <div className={cn('border-t border-sidebar-border p-3', collapsed && 'px-2')}>
          <button
            type="button"
            onClick={toggleSidebar}
            aria-label={collapsed ? dict.nav.expand : dict.nav.collapse}
            aria-expanded={!collapsed}
            className={cn(
              'flex h-9 w-full items-center gap-2 rounded-md px-2.5 text-sm text-sidebar-muted transition-colors hover:bg-sidebar-accent hover:text-sidebar-accent-foreground focus-visible:outline-2 focus-visible:outline-sidebar-ring',
              collapsed && 'justify-center px-0',
            )}
          >
            {collapsed ? <PanelLeftOpen className="size-4" aria-hidden /> : <PanelLeftClose className="size-4" aria-hidden />}
            {collapsed ? null : dict.nav.collapse}
          </button>
        </div>
      </aside>

      <Sheet open={!isDesktop && mobileOpen} onOpenChange={setMobileOpen}>
        <SheetContent side="left" className="w-72 max-w-[85vw] gap-0 border-sidebar-border bg-sidebar p-0 text-sidebar-foreground [&>button]:text-sidebar-foreground">
          <SheetTitle className="sr-only">{dict.nav.mainLabel}</SheetTitle>
          <SheetDescription className="sr-only">Dream Social</SheetDescription>
          <div className="flex h-16 items-center gap-2.5 px-4">
            <BrandMark className="size-8" />
            <span className="text-[0.95rem] font-semibold tracking-tight text-sidebar-accent-foreground">Dream Social</span>
          </div>
          <div className="px-3 pb-3">
            <WorkspaceSwitcher collapsed={false} />
          </div>
          <NavList collapsed={false} onNavigate={() => setMobileOpen(false)} />
        </SheetContent>
      </Sheet>
    </>
  )
}

function NavList({ collapsed, onNavigate }: { collapsed: boolean; onNavigate?: () => void }) {
  const { dict } = useI18n()
  const pathname = usePathname()
  const { can } = useApp()

  return (
    <nav aria-label={dict.nav.mainLabel} className="flex-1 overflow-y-auto px-3 pb-4 [scrollbar-width:thin]">
      {NAV_GROUPS.map((group, index) => {
        const items = group.items.filter((item) => !item.permission || can(item.permission))
        if (items.length === 0) return null
        const headingId = `nav-group-${group.key}`
        return (
          <div key={group.key} className={cn(index > 0 && 'mt-5')}>
            {collapsed ? (
              <div className="mx-2 mb-2 h-px bg-sidebar-border" aria-hidden />
            ) : (
              <p id={headingId} className="mb-1.5 px-2.5 text-[0.7rem] font-semibold tracking-[0.08em] text-sidebar-muted uppercase">
                {dict.nav.groups[group.key]}
              </p>
            )}
            <ul aria-labelledby={collapsed ? undefined : headingId} aria-label={collapsed ? dict.nav.groups[group.key] : undefined} className="space-y-0.5">
              {items.map((item) => (
                <li key={item.key}>
                  <NavLink item={item} active={isNavItemActive(item, pathname)} collapsed={collapsed} onNavigate={onNavigate} />
                </li>
              ))}
            </ul>
          </div>
        )
      })}
    </nav>
  )
}

function NavLink({ item, active, collapsed, onNavigate }: { item: NavItem; active: boolean; collapsed: boolean; onNavigate?: () => void }) {
  const { dict, t } = useI18n()
  const label = dict.nav.items[item.key]
  const upcoming = item.phase > CURRENT_PHASE
  const Icon = item.icon
  const link = (
    <Link
      href={item.href}
      onClick={onNavigate}
      aria-current={active ? 'page' : undefined}
      aria-label={collapsed ? label : undefined}
      className={cn(
        'group relative flex h-9 items-center gap-3 rounded-md px-2.5 text-sm transition-colors focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-sidebar-ring',
        active
          ? 'bg-sidebar-accent font-medium text-sidebar-accent-foreground'
          : 'text-sidebar-foreground hover:bg-sidebar-accent/60 hover:text-sidebar-accent-foreground',
        collapsed && 'justify-center px-0',
      )}
    >
      {active ? <span className="absolute inset-y-2 start-0 w-0.5 rounded-full bg-sidebar-primary" aria-hidden /> : null}
      <Icon className={cn('size-4 shrink-0', active ? 'text-sidebar-primary' : upcoming ? 'text-sidebar-muted' : '')} aria-hidden />
      {collapsed ? null : (
        <>
          <span className={cn('min-w-0 flex-1 truncate', upcoming && !active && 'text-sidebar-muted')}>{label}</span>
          {upcoming ? (
            <span
              className="tabular rounded border border-sidebar-border px-1.5 text-[0.65rem] leading-4 font-medium text-sidebar-muted"
              title={t(dict.nav.phaseTooltip, { phase: item.phase })}
            >
              <span aria-hidden>{t(dict.nav.phaseBadge, { phase: item.phase })}</span>
              <span className="sr-only">{t(dict.nav.phaseTooltip, { phase: item.phase })}</span>
            </span>
          ) : null}
        </>
      )}
    </Link>
  )
  if (!collapsed) return link
  return (
    <Tooltip>
      <TooltipTrigger asChild>{link}</TooltipTrigger>
      <TooltipContent side="right">
        {label}
        {upcoming ? ` · ${t(dict.nav.phaseTooltip, { phase: item.phase })}` : ''}
      </TooltipContent>
    </Tooltip>
  )
}
