import { z } from 'zod'

/** Phase 2 response schemas (content API: media, social accounts, posts, approvals, queue, notifications). */

function list<T extends z.ZodType>(item: T) {
  return z
    .array(item)
    .nullish()
    .transform((value): z.output<T>[] => value ?? [])
}

const timestamp = z.string().min(1)
const nullableTimestamp = z.string().nullish().transform((value) => value ?? null)
const nullableString = z.string().nullish().transform((value) => value ?? null)
const nullableNumber = z.number().nullish().transform((value) => value ?? null)
const text = z.string().nullish().transform((value) => value ?? '')
const jsonObject = z.record(z.string(), z.unknown()).nullish().transform((value) => value ?? {})

export const CONTENT_KINDS = ['feed', 'reel', 'story', 'poster', 'carousel', 'video', 'text'] as const
export type ContentKind = (typeof CONTENT_KINDS)[number]
export const contentKindSchema = z.enum(CONTENT_KINDS)

export const CONTENT_FORMATS = ['feed', 'reel', 'story', 'carousel', 'video', 'short', 'text', 'pin', 'broadcast'] as const
export type ContentFormat = (typeof CONTENT_FORMATS)[number]

export const POST_STATUSES = [
  'DRAFT',
  'PENDING_REVIEW',
  'APPROVED',
  'REJECTED',
  'SCHEDULED',
  'QUEUED',
  'PROCESSING',
  'PUBLISHED',
  'PARTIALLY_PUBLISHED',
  'FAILED',
  'UNKNOWN',
  'CANCELLED',
  'EXPIRED',
  'PAUSED',
] as const
export type PostStatus = (typeof POST_STATUSES)[number]

// ---------- capabilities ----------

export const CAPABILITY_STATUSES = ['supported', 'partial', 'not_supported', 'unverified'] as const
export type CapabilityStatus = (typeof CAPABILITY_STATUSES)[number]

export const capabilitySchema = z.object({
  status: z.enum(CAPABILITY_STATUSES).catch('unverified'),
  source: text,
})
export type Capability = z.infer<typeof capabilitySchema>

export const platformSchema = z.object({
  display_name: z.string(),
  api_version: text,
  capabilities: z.record(z.string(), capabilitySchema).nullish().transform((value) => value ?? {}),
})
export type Platform = z.infer<typeof platformSchema>

export const capabilityMatrixSchema = z.object({
  schema_version: z.number().int(),
  verified_at: text,
  capability_keys: list(z.string()),
  platforms: z.record(z.string(), platformSchema).nullish().transform((value) => value ?? {}),
})
export type CapabilityMatrix = z.infer<typeof capabilityMatrixSchema>

export const capabilitiesResponseSchema = z.object({
  matrix: capabilityMatrixSchema,
  registered_providers: list(z.string()),
})
export type CapabilitiesResponse = z.infer<typeof capabilitiesResponseSchema>

// ---------- social accounts ----------

export const ACCOUNT_STATUSES = ['active', 'needs_reconnect', 'rate_limited', 'disabled', 'error'] as const
export type AccountStatus = (typeof ACCOUNT_STATUSES)[number]
export const PUBLISH_MODES = ['validate_only', 'live'] as const
export type PublishMode = (typeof PUBLISH_MODES)[number]

export const credentialSummarySchema = z.object({
  auth_type: text,
  scopes: list(z.string()),
  expires_at: nullableTimestamp,
  refresh_expires_at: nullableTimestamp,
  last_refreshed_at: nullableTimestamp,
  refresh_failures: z.number().int().nullish().transform((value) => value ?? 0),
})
export type CredentialSummary = z.infer<typeof credentialSummarySchema>

export const socialAccountSchema = z.object({
  id: z.string(),
  brand_id: z.string(),
  provider: z.string(),
  external_account_id: text,
  /** The id at the network itself, where external_account_id belongs to another service such as Buffer. */
  network_account_id: nullableString,
  instance_url: nullableString,
  display_name: z.string(),
  username: nullableString,
  avatar_url: nullableString,
  account_type: nullableString,
  status: z.enum(ACCOUNT_STATUSES).catch('error'),
  publish_mode: z.enum(PUBLISH_MODES).catch('validate_only'),
  capability_flags: z.record(z.string(), z.boolean()).nullish().transform((value) => value ?? {}),
  timezone: nullableString,
  rate_limited_until: nullableTimestamp,
  last_validated_at: nullableTimestamp,
  last_error_code: nullableString,
  provider_available: z.boolean().default(true),
  /** Which platform app the account was connected with; retired once that app has been replaced. */
  app: z.object({ source: text, retired: z.boolean().default(false) }).nullish().transform((value) => value ?? null),
  daily_check: z.boolean().default(true),
  credential: credentialSummarySchema.nullish().transform((value) => value ?? null),
  created_at: timestamp,
  updated_at: timestamp,
})
export type SocialAccount = z.infer<typeof socialAccountSchema>
export const socialAccountListSchema = list(socialAccountSchema)

export const accountValidationSchema = z.object({
  valid: z.boolean(),
  account: socialAccountSchema,
  error: z
    .object({ kind: text, code: text, message: text })
    .nullish()
    .transform((value) => value ?? null),
})
export type AccountValidation = z.infer<typeof accountValidationSchema>

export const pinterestBoardListSchema = list(z.object({ id: z.string(), name: z.string(), privacy: text }))

/** What TikTok allows an account right now; the page may offer nothing else. */
export const tiktokCreatorSchema = z.object({
  nickname: text,
  username: text,
  reviewed: z.boolean(),
  privacy_levels: list(z.string()),
  comment_disabled: z.boolean(),
  duet_disabled: z.boolean(),
  stitch_disabled: z.boolean(),
  max_video_seconds: z.number().int(),
})

export const connectStartSchema = z.object({ authorize_url: z.string().min(1), redirect_uri: text, expires_at: nullableTimestamp,
  /** "log_out_first": the platform signs in whoever the browser already is. */
  login_choice: text,
})
export type ConnectStart = z.infer<typeof connectStartSchema>

export const connectCandidateSchema = z.object({
  external_account_id: z.string(),
  display_name: text,
  username: text,
  avatar_url: text,
  account_type: text,
  instance_url: text,
  already_connected: z.boolean().default(false),
  /** The error code saying why this one cannot be chosen; empty when it can. */
  unavailable_reason: text,
  connected_brand_id: nullableString,
  /** An account connected earlier that may be this same one; the person has to say. */
  possibly_same_as: z.object({ account_id: z.string(), display_name: text, brand_id: nullableString }).nullish().transform((value) => value ?? null),
})
export type ConnectCandidate = z.infer<typeof connectCandidateSchema>

export const connectCallbackSchema = z.object({
  provider: z.string(),
  workspace_id: z.string(),
  brand_id: z.string(),
  candidates: list(connectCandidateSchema),
  connection_token: z.string().min(1),
  expires_at: nullableTimestamp,
})
export type ConnectCallback = z.infer<typeof connectCallbackSchema>

// ---------- media ----------

export const MEDIA_KINDS = ['image', 'video', 'gif'] as const
export type MediaKind = (typeof MEDIA_KINDS)[number]
export const MEDIA_STATUSES = ['uploading', 'processing', 'ready', 'failed', 'quarantined'] as const
export type MediaStatus = (typeof MEDIA_STATUSES)[number]
export const UPLOAD_CONTENT_TYPES = ['image/jpeg', 'image/png', 'image/webp', 'image/gif', 'video/mp4', 'video/quicktime'] as const

export const mediaVariantSchema = z.object({
  key: text,
  width: z.number().int().nullish().transform((value) => value ?? 0),
  height: z.number().int().nullish().transform((value) => value ?? 0),
  mime_type: text,
  size_bytes: z.number().nullish().transform((value) => value ?? 0),
  url: nullableString,
})
export type MediaVariant = z.infer<typeof mediaVariantSchema>

export const mediaAssetSchema = z.object({
  id: z.string(),
  brand_id: z.string(),
  folder_id: nullableString,
  kind: z.enum(MEDIA_KINDS).catch('image'),
  purpose: text,
  status: z.enum(MEDIA_STATUSES).catch('failed'),
  original_name: text,
  mime_type: text,
  size_bytes: z.number().nullish().transform((value) => value ?? 0),
  width: nullableNumber,
  height: nullableNumber,
  duration_ms: nullableNumber,
  sha256: text,
  duplicate_of: nullableString,
  alt_text: text,
  tags: list(z.string()),
  metadata: jsonObject,
  variants: z.record(z.string(), mediaVariantSchema).nullish().transform((value) => value ?? {}),
  /** Code of something that needs the operator's attention (mediaPage.warnings). */
  warning: nullableString,
  /** How long a deleted file is kept before it is removed for good. */
  purge_after_hours: z.number().default(168),
  processing_error: nullableString,
  url: nullableString,
  thumbnail_url: nullableString,
  url_expires_at: nullableTimestamp,
  created_at: timestamp,
  updated_at: timestamp,
})
export type MediaAsset = z.infer<typeof mediaAssetSchema>
export const mediaAssetListSchema = list(mediaAssetSchema)

export const mediaUploadResponseSchema = z.object({
  asset: mediaAssetSchema,
  upload: z.object({
    method: z.literal('PUT').catch('PUT'),
    url: z.string().min(1),
    headers: z.record(z.string(), z.string()).nullish().transform((value) => value ?? {}),
    expires_at: nullableTimestamp,
  }),
})
export type MediaUploadResponse = z.infer<typeof mediaUploadResponseSchema>

export const mediaCompleteSchema = z.object({
  asset: mediaAssetSchema,
  duplicate: z
    .object({ id: z.string(), original_name: text })
    .nullish()
    .transform((value) => value ?? null),
})
export type MediaComplete = z.infer<typeof mediaCompleteSchema>

export const mediaUsageSchema = z.object({ post_id: z.string(), title: text, status: z.string(), version_no: z.number().int() })
export type MediaUsage = z.infer<typeof mediaUsageSchema>
export const mediaUsageListSchema = list(mediaUsageSchema)

export const mediaFolderSchema = z.object({
  id: z.string(),
  brand_id: z.string(),
  parent_id: nullableString,
  name: z.string(),
  created_at: timestamp,
  updated_at: timestamp,
})
export type MediaFolder = z.infer<typeof mediaFolderSchema>
export const mediaFolderListSchema = list(mediaFolderSchema)

// ---------- posts ----------

export const platformOverrideSchema = z.object({ caption: z.string().optional(), first_comment: z.string().optional() })
export type PlatformOverride = z.infer<typeof platformOverrideSchema>

export const postSchema = z.object({
  id: z.string(),
  brand_id: z.string(),
  campaign_id: nullableString,
  title: text,
  content_kind: z.string(),
  status: z.enum(POST_STATUSES).catch('UNKNOWN'),
  status_reason: nullableString,
  status_reason_code: nullableString,
  status_reason_params: jsonObject,
  status_changed_at: nullableTimestamp,
  current_version_id: nullableString,
  approved_version_id: nullableString,
  expires_at: nullableTimestamp,
  source: text,
  duplicated_from: nullableString,
  created_by_type: text,
  created_by_user_id: nullableString,
  first_published_at: nullableTimestamp,
  lock_version: z.number().int(),
  created_at: timestamp,
  updated_at: timestamp,
})
export type Post = z.infer<typeof postSchema>
/** A post as GET /posts lists it: with the start of its caption and the platforms it goes to. */
export const postListItemSchema = postSchema.extend({ caption_excerpt: text, providers: list(z.string()), series_id: nullableString })
export type PostListItem = z.infer<typeof postListItemSchema>
export const postListSchema = list(postListItemSchema)

export const attemptSchema = z.object({
  attempt_no: z.number().int(),
  outcome: text,
  http_status: nullableNumber,
  error_code: nullableString,
  error_message: nullableString,
  started_at: timestamp,
  finished_at: nullableTimestamp,
})

export const postTargetSchema = z.object({
  id: z.string(),
  post_version_id: z.string(),
  social_account_id: z.string(),
  account_name: text,
  account_username: nullableString,
  publish_mode: text,
  provider: z.string(),
  content_format: z.string(),
  caption: nullableString,
  first_comment: nullableString,
  options: jsonObject,
  status: z.string(),
  status_reason: nullableString,
  status_reason_code: nullableString,
  status_reason_params: jsonObject,
  scheduled_at: nullableTimestamp,
  external_post_id: nullableString,
  external_url: nullableString,
  published_at: nullableTimestamp,
  attempt_count: z.number().int().nullish().transform((value) => value ?? 0),
  /** Set once a published destination was deleted on its platform; can_delete says whether that is possible. */
  removed_at: nullableTimestamp,
  /** A person said it was deleted on the platform; we did not delete it. */
  removed_by_hand: z.boolean().default(false),
  can_delete: z.boolean().default(false),
  /** What deleting would do with our first comment; absent when there is none. */
  delete_first_comment: z.enum(['with_post', 'stays', 'unknown']).optional(),
  last_error_code: nullableString,
  last_error_message: nullableString,
  last_attempt: attemptSchema.nullish().transform((value) => value ?? null),
})
export type PostTarget = z.infer<typeof postTargetSchema>

export const versionMediaSchema = z.object({
  media_asset_id: z.string(),
  target_social_account_id: nullableString,
  position: z.number().int(),
  alt_text: text,
  crop: jsonObject,
  kind: text,
  mime_type: text,
  status: text,
  width: nullableNumber,
  height: nullableNumber,
  duration_ms: nullableNumber,
  url: nullableString,
})
export type VersionMedia = z.infer<typeof versionMediaSchema>

export const postVersionSchema = z.object({
  id: z.string(),
  version_no: z.number().int(),
  caption: text,
  first_comment: text,
  link_url: nullableString,
  utm: z.record(z.string(), z.string()).nullish().transform((value) => value ?? {}),
  /** What the campaign added to the link when this version was written. */
  campaign_utm: text,
  hashtags: list(z.string()),
  platform_overrides: z.record(z.string(), platformOverrideSchema).nullish().transform((value) => value ?? {}),
  content_hash: text,
  change_note: text,
  created_by_type: text,
  created_by_user_id: nullableString,
  created_at: timestamp,
  targets: list(postTargetSchema),
  media: list(versionMediaSchema),
})
export type PostVersion = z.infer<typeof postVersionSchema>

export const composerIssueSchema = z.object({
  social_account_id: nullableString,
  provider: text,
  severity: z.enum(['error', 'warning']).catch('error'),
  code: z.string(),
  capability: text,
  params: jsonObject,
  /** English, for developers; the UI translates the code. */
  message: text,
})
export type ComposerIssue = z.infer<typeof composerIssueSchema>

export const RISK_LEVELS = ['low', 'normal', 'high'] as const

export const approvalRequestSchema = z.object({
  id: z.string(),
  post_id: z.string(),
  brand_id: z.string(),
  post_version_id: z.string(),
  content_hash: text,
  status: z.string(),
  risk_level: z.enum(RISK_LEVELS).catch('normal'),
  levels_required: z.number().int(),
  levels_approved: z.number().int(),
  policy_snapshot: jsonObject,
  submitted_by_type: text,
  submitted_at: timestamp,
  decided_at: nullableTimestamp,
  title: text,
  content_kind: text,
  caption: text,
  version_no: z.number().int().nullish().transform((value) => value ?? 0),
})
export type ApprovalRequest = z.infer<typeof approvalRequestSchema>
export const approvalRequestListSchema = list(approvalRequestSchema)

export const approvalHistorySchema = z.object({
  id: z.string(),
  approval_request_id: z.string(),
  level: z.number().int(),
  action: z.string(),
  comment: text,
  actor_type: text,
  actor_user_id: nullableString,
  actor_api_key_id: nullableString,
  actor_name: nullableString,
  via: text,
  content_hash: text,
  created_at: timestamp,
})
export type ApprovalHistoryEntry = z.infer<typeof approvalHistorySchema>

export const postApprovalsSchema = z.object({
  requests: list(approvalRequestSchema),
  history: list(approvalHistorySchema),
})
export type PostApprovals = z.infer<typeof postApprovalsSchema>

export const postWriteSchema = z.object({
  post: postSchema,
  version: postVersionSchema,
  issues: list(composerIssueSchema),
})
export type PostWrite = z.infer<typeof postWriteSchema>

export const postUpdateSchema = postWriteSchema.extend({
  new_version: z.boolean().default(false),
  previous_status: text,
  approval_reset: z.boolean().default(false),
  requires_reschedule: z.boolean().default(false),
})
export type PostUpdate = z.infer<typeof postUpdateSchema>

export const postDetailSchema = z.object({
  post: postSchema,
  version: postVersionSchema,
  versions: list(postVersionSchema),
  approvals: list(approvalRequestSchema),
  issues: list(composerIssueSchema),
})
export type PostDetail = z.infer<typeof postDetailSchema>

export const renderedTargetSchema = z.object({
  social_account_id: z.string(),
  account_name: text,
  provider: z.string(),
  content_format: text,
  caption: text,
  first_comment: text,
  link_url: text,
  char_count: z.number().int(),
  char_limit: z.number().int(),
  count_method: text,
  hashtag_count: z.number().int().nullish().transform((value) => value ?? 0),
  media_ids: list(z.string()),
  options: jsonObject,
  issues: list(composerIssueSchema),
})
export type RenderedTarget = z.infer<typeof renderedTargetSchema>

export const postPreviewSchema = z.object({
  content_hash: text,
  blocking: z.boolean(),
  issues: list(composerIssueSchema),
  targets: list(renderedTargetSchema),
})
export type PostPreview = z.infer<typeof postPreviewSchema>

export const scheduleResponseSchema = z.object({
  post_id: z.string(),
  post_status: z.string(),
  targets: list(z.object({ target_id: z.string(), scheduled_at: nullableTimestamp })),
})
export type ScheduleResponse = z.infer<typeof scheduleResponseSchema>

export const cancelResponseSchema = z.object({ post_id: z.string(), post_status: z.string(), cancelled_targets: z.number().int() })
export const retryFailedSchema = z.object({
  post_id: z.string(),
  retried_targets: z.number().int(),
  /** Outcome unknown: only re-checked with the platform, not sent again. */
  checking_targets: z.number().int().default(0),
})
export const targetStatusSchema = z.object({
  target_id: z.string(),
  status: z.string(),
  scheduled_at: nullableTimestamp,
  external_url: nullableString,
})
export type TargetStatus = z.infer<typeof targetStatusSchema>

export const submitResponseSchema = z.object({
  request: approvalRequestSchema.nullish().transform((value) => value ?? null),
  auto_approved: z.boolean().default(false),
  post_status: z.string(),
  risk_reasons: list(z.string()),
  issues: list(composerIssueSchema),
})
export type SubmitResponse = z.infer<typeof submitResponseSchema>

export const decisionResponseSchema = z.object({
  request: approvalRequestSchema.nullish().transform((value) => value ?? null),
  post_status: z.string(),
  level: z.number().int().nullish().transform((value) => value ?? 0),
})
export type DecisionResponse = z.infer<typeof decisionResponseSchema>

// ---------- calendar & queue ----------

export const calendarItemSchema = z.object({
  series_id: nullableString,
  target_id: z.string(),
  post_id: z.string(),
  brand_id: z.string(),
  campaign_id: nullableString,
  social_account_id: z.string(),
  account_name: text,
  provider: z.string(),
  content_format: text,
  content_kind: text,
  status: z.string(),
  title: text,
  caption_excerpt: text,
  at: timestamp,
  scheduled_at: nullableTimestamp,
  published_at: nullableTimestamp,
  external_url: nullableString,
})
export type CalendarItem = z.infer<typeof calendarItemSchema>
export const calendarItemListSchema = list(calendarItemSchema)

export const queueItemSchema = z.object({
  target_id: z.string(),
  post_id: z.string(),
  brand_id: z.string(),
  social_account_id: z.string(),
  account_name: text,
  provider: z.string(),
  content_format: text,
  content_kind: text,
  status: z.string(),
  status_reason: nullableString,
  status_reason_code: nullableString,
  status_reason_params: jsonObject,
  title: text,
  caption_excerpt: text,
  scheduled_at: nullableTimestamp,
})
export type QueueItem = z.infer<typeof queueItemSchema>

export const queuePauseSchema = z.object({
  id: z.string(),
  brand_id: nullableString,
  social_account_id: nullableString,
  content_kind: nullableString,
  reason: text,
  is_emergency: z.boolean().default(false),
  paused_by_type: text,
  paused_by_user_id: nullableString,
  paused_at: timestamp,
  resume_at: nullableTimestamp,
  resumed_at: nullableTimestamp,
})
export type QueuePause = z.infer<typeof queuePauseSchema>

export const queueResponseSchema = z.object({ items: list(queueItemSchema), pauses: list(queuePauseSchema), has_more: z.boolean().default(false) })
export type QueueResponse = z.infer<typeof queueResponseSchema>

const count = z.number().int().default(0)

export const pauseResponseSchema = z.object({
  pause: queuePauseSchema,
  affected_targets: z.number().int(),
  returned_to_draft: count,
  /** What a resume left held, by reason. */
  not_moved: z.object({ in_progress: count, no_time: count, waits_for_decision: count }).nullish().transform((value) => value ?? { in_progress: 0, no_time: 0, waits_for_decision: 0 }),
  delayed_by_rules: count,
})

/** How many destinations each way of resuming would touch (internal/publishing ResumeCounts). */
export const resumePreviewSchema = z.object({ on_time: count, late: count, waiting: count, expired: count, draft_posts: count })
export type ResumePreview = z.infer<typeof resumePreviewSchema>
export type PauseResponse = z.infer<typeof pauseResponseSchema>

// ---------- campaigns, templates, link preview ----------

export const CAMPAIGN_STATUSES = ['planned', 'active', 'completed', 'archived'] as const
export type CampaignStatus = (typeof CAMPAIGN_STATUSES)[number]

export const campaignSchema = z.object({
  id: z.string(),
  brand_id: z.string(),
  name: z.string(),
  description: text,
  color: z.string().nullish().transform((value) => value || '#354FCC'),
  status: z.enum(CAMPAIGN_STATUSES).catch('active'),
  starts_on: nullableString,
  ends_on: nullableString,
  utm_campaign: nullableString,
  created_at: timestamp,
  updated_at: timestamp,
})
export type Campaign = z.infer<typeof campaignSchema>
export const campaignListSchema = list(campaignSchema)

export const templateSchema = z.object({
  id: z.string(),
  brand_id: nullableString,
  name: z.string(),
  body: text,
  platform_overrides: z.record(z.string(), platformOverrideSchema).nullish().transform((value) => value ?? {}),
  hashtags: list(z.string()),
  created_at: timestamp,
  updated_at: timestamp,
})
export type Template = z.infer<typeof templateSchema>
export const templateListSchema = list(templateSchema)

export const linkPreviewSchema = z.object({
  url: z.string(),
  final_url: text,
  title: text,
  description: text,
  image_url: text,
  site_name: text,
  status_code: z.number().int().nullish().transform((value) => value ?? 0),
})
export type LinkPreview = z.infer<typeof linkPreviewSchema>

// ---------- notifications ----------

export const notificationSchema = z.object({
  id: z.string(),
  brand_id: nullableString,
  type: z.string(),
  kind: text,
  severity: z.enum(['info', 'warning', 'critical']).catch('info'),
  title: z.string(),
  body: text,
  link_path: nullableString,
  data: jsonObject,
  read_at: nullableTimestamp,
  created_at: timestamp,
})
export type Notification = z.infer<typeof notificationSchema>

/** GET /notifications is the one endpoint whose envelope carries a sibling field (`unread_count`). */
export const notificationsEnvelopeSchema = z.object({
  data: list(notificationSchema),
  unread_count: z.number().int().nullish().transform((value) => value ?? 0),
})
export type NotificationsEnvelope = z.infer<typeof notificationsEnvelopeSchema>

export const markedSchema = z.object({ marked: z.number().int() })
