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

export interface NavItem {
  key: NavKey
  href: string
  icon: LucideIcon
  /** The item is hidden without this permission, or without any of them. */
  permission?: string | readonly string[]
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
      { key: 'dashboard', href: '/dashboard', icon: LayoutDashboard },
      { key: 'createPost', href: '/posts/new', icon: SquarePen, permission: 'posts.draft' },
      { key: 'calendar', href: '/calendar', icon: CalendarDays, permission: 'posts.read' },
      { key: 'queue', href: '/queue', icon: ListOrdered, permission: 'posts.read' },
      { key: 'drafts', href: '/drafts', icon: FileText, permission: 'posts.read' },
      { key: 'approvals', href: '/approvals', icon: BadgeCheck, permission: 'posts.approve' },
      { key: 'published', href: '/published', icon: Send, permission: 'posts.read' },
      { key: 'failed', href: '/failed', icon: TriangleAlert, permission: 'posts.read' },
      { key: 'media', href: '/media', icon: Images, permission: 'media.read' },
      { key: 'campaigns', href: '/campaigns', icon: Megaphone, permission: 'posts.read' },
    ],
  },
  {
    key: 'insights',
    items: [
      { key: 'analytics', href: '/analytics', icon: ChartColumn, permission: 'analytics.read' },
      { key: 'ai', href: '/ai', icon: Bot, permission: ['settings.manage', 'analytics.read'] },
      { key: 'automation', href: '/automation', icon: Workflow, permission: 'automation.read' },
    ],
  },
  {
    key: 'workspace',
    items: [
      { key: 'socialAccounts', href: '/social-accounts', icon: Share2, permission: 'social_accounts.read' },
      { key: 'brands', href: '/brands', icon: Tag, permission: 'brands.read' },
      { key: 'team', href: '/team', icon: Users, permission: 'members.read' },
      { key: 'integrations', href: '/integrations', icon: Plug, permission: ['integrations.manage', 'posts.read'] },
      { key: 'apiMcp', href: '/api-mcp', icon: KeyRound, permission: 'api_keys.manage' },
      { key: 'activity', href: '/activity', icon: Activity, permission: 'audit.read' },
      { key: 'settings', href: '/settings', icon: Settings },
    ],
  },
]

export const NAV_ITEMS: NavItem[] = NAV_GROUPS.flatMap((group) => group.items)

export function isNavItemActive(item: NavItem, pathname: string): boolean {
  return pathname === item.href || pathname.startsWith(`${item.href}/`)
}

export function canSee(item: NavItem, can: (permission: string) => boolean): boolean {
  if (!item.permission) return true
  return typeof item.permission === 'string' ? can(item.permission) : item.permission.some(can)
}
