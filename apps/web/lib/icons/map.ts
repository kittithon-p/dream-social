import {
  Archive, Ban, Bell, Bot, Briefcase, Building2, CalendarClock, ChartColumn, Check, CheckCheck, CircleCheck, CircleDot, CircleHelp, CircleSlash, CircleX, Clapperboard, Crown, Eye, File, FileText, FileVideo, FlaskConical,
  Gauge, Glasses, Globe, GraduationCap, Hourglass, Image as ImageIcon, Images, KeyRound, LayoutTemplate, Link2, ListChecks, ListOrdered, LoaderCircle, LogIn, Mail, Megaphone, Newspaper, Pause, PencilLine, Plug, Radio, Rss, Send,
  Shield, ShieldAlert, ShieldCheck, SkipForward, Smartphone, Sparkles, Star, Tag, TimerOff, TriangleAlert, Type, Unplug, Upload, User, UserCog, Users, Video, Webhook, Workflow, X, CircleAlert, CalendarPlus, FilePen, FileX,
  Hash, Clock, Timer, Zap, SquarePen, ThumbsUp, BellRing, RefreshCw, CalendarCheck, GalleryHorizontalEnd, type LucideIcon,
} from 'lucide-react'

/**
 * The one place that says which icon means what (platform logos are in platform-logos.ts). The same word gets the
 * same icon on every screen.
 */
export type { LucideIcon }

/** Every status of posts, accounts, runs, media, sources and approvals, by its lower-case code. */
const STATUS_ICONS: Record<string, LucideIcon> = {
  draft: PencilLine, pending_review: Hourglass, needs_review: Hourglass, approved: ThumbsUp, rejected: CircleX, scheduled: CalendarClock, queued: ListOrdered,
  processing: LoaderCircle, running: LoaderCircle, pending: Hourglass, published: CheckCheck, partially_published: ListChecks, updated: RefreshCw, unpublished: CircleSlash, deleted: Archive,
  failed: TriangleAlert, error: TriangleAlert, unknown: CircleHelp, paused: Pause, cancelled: Ban, expired: TimerOff, active: CircleCheck, succeeded: CircleCheck, ready: CircleCheck, done: CircleCheck,
  needs_reconnect: Unplug, disconnected: Unplug, rate_limited: Gauge, disabled: CircleSlash, off: CircleSlash, on: CircleCheck, uploading: Upload, quarantined: ShieldAlert,
  skipped: SkipForward, skipped_loop: SkipForward, skipped_rate: SkipForward, waiting: Hourglass, planned: Clock,
  live: Radio, validate_only: ShieldCheck, test_account: FlaskConical, default: Star, met: Check, not_met: X,
  risk_low: ShieldCheck, risk_normal: Shield, risk_high: ShieldAlert,
}
export const statusIcon = (status: string): LucideIcon => STATUS_ICONS[status.toLowerCase()] ?? CircleDot

const KIND_ICONS: Record<string, LucideIcon> = { feed: ImageIcon, poster: ImageIcon, image: ImageIcon, reel: Clapperboard, short: Clapperboard, story: Smartphone, carousel: GalleryHorizontalEnd, video: Video, text: Type }
export const kindIcon = (kind: string): LucideIcon => KIND_ICONS[kind] ?? FileText

const FILE_ICONS: Record<string, LucideIcon> = { image: ImageIcon, video: FileVideo, gif: Images }
export const fileIcon = (kind: string): LucideIcon => FILE_ICONS[kind] ?? File

const ROLE_ICONS: Record<string, LucideIcon> = { owner: Crown, admin: ShieldCheck, manager: Briefcase, editor: PencilLine, content_creator: Sparkles, reviewer: Eye, analyst: ChartColumn, viewer: Glasses, ai_agent: Bot }
export const roleIcon = (key: string): LucideIcon => ROLE_ICONS[key] ?? UserCog

/** Activity entries and notifications are grouped by the first part of their code. */
const SUBJECT_ICONS: Record<string, LucideIcon> = {
  auth: LogIn, user: User, post: FileText, brand: Tag, campaign: Megaphone, media: Images, media_folder: Images, social_account: Link2, queue: ListOrdered, role: Shield, member: Users, invitation: Mail,
  api_key: KeyRound, apikey: KeyRound, oauth: Plug, mcp: Bot, automation: Workflow, integration: Rss, article: Newspaper, tcas: GraduationCap, website: Globe, webhook: Webhook, template: LayoutTemplate,
  workspace: Building2, ai_provider: Sparkles, ai: Sparkles, approval: ThumbsUp, token: KeyRound, account: Link2, budget: Gauge, publishing: Send,
}
export function subjectIcon(code: string, fallback: LucideIcon = Bell): LucideIcon {
  const head = code.split('.')[0] ?? ''
  return SUBJECT_ICONS[head] ?? SUBJECT_ICONS[head.split('_')[0] ?? ''] ?? fallback
}

const TRIGGER_ICONS: Record<string, LucideIcon> = {
  article_published: Newspaper, article_updated: FilePen, article_unpublished: FileX, scheduled_time: Clock, deadline_approaching: Timer, post_published: CheckCheck, post_failed: TriangleAlert,
  token_expiring: KeyRound, webhook_received: Webhook, engagement_threshold: ChartColumn,
}
export const triggerIcon = (trigger: string): LucideIcon => TRIGGER_ICONS[trigger] ?? Zap

const ACTION_ICONS: Record<string, LucideIcon> = {
  create_draft: SquarePen, request_approval: ThumbsUp, schedule_post: CalendarPlus, send_notification: BellRing, cancel_post: Ban, call_webhook: Webhook, update_post: FilePen, create_reminder: CalendarCheck,
}
export const actionIcon = (action: string): LucideIcon => ACTION_ICONS[action] ?? Zap

/** Neutral marks for platforms whose logo is not bundled, and for test accounts. */
export const NEUTRAL_PLATFORM_ICONS: Record<string, LucideIcon> = { mock: FlaskConical, linkedin: Briefcase, google_business: Building2 }
export const UNKNOWN_PLATFORM_ICON: LucideIcon = Hash
export const ATTENTION_ICON: LucideIcon = CircleAlert
