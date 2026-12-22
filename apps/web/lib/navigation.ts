import type { LucideIcon } from 'lucide-react'
import {
  Activity,
  BadgeCheck,
  Bot,
  CalendarDays,
  ChartColumn,
  FileText,
  Images,
  KeyRound,
  LayoutDashboard,
  ListOrdered,
  Megaphone,
  Plug,
  Send,
  Settings,
  Share2,
  SquarePen,
  Tag,
  TriangleAlert,
  Users,
  Workflow,
} from 'lucide-react'

import type { Dictionary } from '@/lib/i18n'

export type NavKey = keyof Dictionary['nav']['items']
export type NavGroupKey = keyof Dictionary['nav']['groups']

/** Latest delivered roadmap phase. */
export const CURRENT_PHASE = 2

export interface NavItem {
  key: NavKey
  href: string
  icon: LucideIcon
  /** Phase in which the page becomes functional; pages up to CURRENT_PHASE are live. */
  phase: number
  /** Permission required to see the item (hidden when missing). */
  permission?: string
}

export interface NavGroup {
  key: NavGroupKey
  items: NavItem[]
}

/** Main navigation in the exact order of MASTER_PROMPT §12, grouped for scanning. */
export const NAV_GROUPS: NavGroup[] = [
  {
    key: 'content',
    items: [
      { key: 'dashboard', href: '/dashboard', icon: LayoutDashboard, phase: 1 },
      { key: 'createPost', href: '/posts/new', icon: SquarePen, phase: 2 },
      { key: 'calendar', href: '/calendar', icon: CalendarDays, phase: 2 },
      { key: 'queue', href: '/queue', icon: ListOrdered, phase: 2 },
      { key: 'drafts', href: '/drafts', icon: FileText, phase: 2 },
      { key: 'approvals', href: '/approvals', icon: BadgeCheck, phase: 2 },
      { key: 'published', href: '/published', icon: Send, phase: 2 },
      { key: 'failed', href: '/failed', icon: TriangleAlert, phase: 2 },
      { key: 'media', href: '/media', icon: Images, phase: 2 },
      { key: 'campaigns', href: '/campaigns', icon: Megaphone, phase: 2 },
    ],
  },
  {
    key: 'insights',
    items: [
      { key: 'analytics', href: '/analytics', icon: ChartColumn, phase: 2 },
      { key: 'ai', href: '/ai', icon: Bot, phase: 2 },
      { key: 'automation', href: '/automation', icon: Workflow, phase: 2 },
    ],
  },
  {
    key: 'workspace',
    items: [
      { key: 'socialAccounts', href: '/social-accounts', icon: Share2, phase: 2 },
      { key: 'brands', href: '/brands', icon: Tag, phase: 1, permission: 'brands.read' },
      { key: 'team', href: '/team', icon: Users, phase: 1, permission: 'members.read' },
      { key: 'integrations', href: '/integrations', icon: Plug, phase: 2 },
      { key: 'apiMcp', href: '/api-mcp', icon: KeyRound, phase: 1, permission: 'api_keys.manage' },
      { key: 'activity', href: '/activity', icon: Activity, phase: 1, permission: 'audit.read' },
      { key: 'settings', href: '/settings', icon: Settings, phase: 1 },
    ],
  },
]

export const NAV_ITEMS: NavItem[] = NAV_GROUPS.flatMap((group) => group.items)

export function isNavItemActive(item: NavItem, pathname: string): boolean {
  return pathname === item.href || pathname.startsWith(`${item.href}/`)
}
