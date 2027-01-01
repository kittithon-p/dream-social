import { apiData, apiEnvelope, apiPage, apiVoid, newIdempotencyKey, type CursorPage } from './client'
import {
  accountValidationSchema,
  approvalRequestListSchema,
  approvalHistorySchema,
  calendarItemListSchema,
  campaignListSchema,
  campaignSchema,
  cancelResponseSchema,
  capabilitiesResponseSchema,
  connectCallbackSchema,
  connectStartSchema,
  decisionResponseSchema,
  linkPreviewSchema,
  markedSchema,
  mediaAssetListSchema,
  mediaAssetSchema,
  mediaCompleteSchema,
  mediaFolderListSchema,
  mediaFolderSchema,
  mediaUploadResponseSchema,
  mediaUsageListSchema,
  notificationsEnvelopeSchema,
  pinterestBoardListSchema,
  tiktokCreatorSchema,
  pauseResponseSchema,
  resumePreviewSchema,
  postApprovalsSchema,
  postDetailSchema,
  postListSchema,
  postPreviewSchema,
  postUpdateSchema,
  postVersionSchema,
  postWriteSchema,
  queueResponseSchema,
  retryFailedSchema,
  scheduleResponseSchema,
  socialAccountListSchema,
  socialAccountSchema,
  submitResponseSchema,
  targetStatusSchema,
  templateListSchema,
  templateSchema,
  type CampaignStatus,
  type ContentKind,
  type MediaAsset,
  type MediaKind,
  type PlatformOverride,
  type PostListItem,
  type PublishMode,
} from './content-schemas'
import type { SchedulePayload } from '@/lib/composer/schedule'

const enc = encodeURIComponent
const ws = (workspaceId: string) => `/workspaces/${enc(workspaceId)}`
const post = (workspaceId: string, postId: string) => `${ws(workspaceId)}/posts/${enc(postId)}`

export interface PostTargetInput {
  social_account_id: string
  content_format?: string
  caption?: string
  first_comment?: string
  options?: Record<string, unknown>
}

export interface PostMediaInput {
  media_asset_id: string
  alt_text?: string
  target_social_account_id?: string | null
  position?: number
  crop?: Record<string, unknown>
}

/** PostContentInput (internal/posts README). Omitted fields are unchanged on PATCH; brand_id is create-only. */
export interface PostContentInput {
  brand_id?: string
  title?: string
  content_kind?: ContentKind
  caption?: string
  first_comment?: string
  link_url?: string | null
  utm?: Record<string, string>
  hashtags?: string[]
  platform_overrides?: Record<string, PlatformOverride>
  targets?: PostTargetInput[]
  media?: PostMediaInput[]
  expires_at?: string | null
  campaign_id?: string | null
  change_note?: string
  lock_version?: number
}

export interface PostListParams {
  brand_id?: string
  campaign_id?: string
  status?: string
  q?: string
  cursor?: string | null
  limit?: number
}

export interface MediaListParams {
  brand_id?: string
  folder_id?: string
  kind?: MediaKind | ''
  tag?: string
  q?: string
  cursor?: string | null
  limit?: number
}

export interface MediaUploadInput {
  brand_id: string
  filename: string
  content_type: string
  size_bytes: number
  purpose?: 'poster' | 'reel' | 'image' | 'video'
  folder_id?: string | null
  alt_text?: string
  tags?: string[]
}

export interface CampaignInput {
  brand_id?: string
  name?: string
  description?: string
  color?: string
  status?: CampaignStatus
  starts_on?: string | null
  ends_on?: string | null
  utm_campaign?: string | null
}

export interface TemplateInput {
  brand_id?: string | null
  name?: string
  body?: string
  platform_overrides?: Record<string, PlatformOverride>
  hashtags?: string[]
}

export interface PauseInput {
  brand_id?: string | null
  social_account_id?: string | null
  content_kind?: ContentKind
  emergency?: boolean
  reason: string
  resume_at?: string
}

export interface SocialAccountPatch {
  display_name?: string
  timezone?: string
  capability_flags?: Record<string, boolean>
  publish_mode?: PublishMode
  confirm_live?: boolean
}

/** Typed wrappers for the Phase 2 content API (internal/{media,socialaccounts,posts,approval,notify}). */
export const contentApi = {
  capabilities: (workspaceId: string) => apiData(`${ws(workspaceId)}/capabilities`, capabilitiesResponseSchema),
  socialAccounts: {
    list: (workspaceId: string, brandId?: string) =>
      apiData(`${ws(workspaceId)}/social-accounts`, socialAccountListSchema, { query: { brand_id: brandId } }),
    get: (workspaceId: string, accountId: string) => apiData(`${ws(workspaceId)}/social-accounts/${enc(accountId)}`, socialAccountSchema),
    createMock: (workspaceId: string, body: { brand_id: string; display_name: string; external_account_id?: string; publish_mode?: PublishMode }) =>
      apiData(`${ws(workspaceId)}/social-accounts/mock`, socialAccountSchema, { method: 'POST', body, idempotencyKey: newIdempotencyKey() }),
    update: (workspaceId: string, accountId: string, body: SocialAccountPatch) =>
      apiData(`${ws(workspaceId)}/social-accounts/${enc(accountId)}`, socialAccountSchema, { method: 'PATCH', body }),
    remove: (workspaceId: string, accountId: string) => apiVoid(`${ws(workspaceId)}/social-accounts/${enc(accountId)}`, { method: 'DELETE' }),
    validate: (workspaceId: string, accountId: string) =>
      apiData(`${ws(workspaceId)}/social-accounts/${enc(accountId)}/validate`, accountValidationSchema, { method: 'POST' }),
    connectStart: (workspaceId: string, provider: string, brandId: string) =>
      apiData(`${ws(workspaceId)}/social-accounts/connect/${enc(provider)}/start`, connectStartSchema, { query: { brand_id: brandId } }),
    connectFinish: (workspaceId: string, provider: string, body: { connection_token: string; accounts: { external_account_id: string; brand_id: string; replaces_account_id?: string; separate?: boolean }[] }) =>
      apiData(`${ws(workspaceId)}/social-accounts/connect/${enc(provider)}/finish`, socialAccountListSchema, { method: 'POST', body }),
    connectLine: (workspaceId: string, body: { brand_id: string; channel_id: string; channel_secret: string }) =>
      apiData(`${ws(workspaceId)}/social-accounts/connect/line_oa`, socialAccountSchema, { method: 'POST', body }),
    connectBluesky: (workspaceId: string, body: { brand_id: string; server?: string; handle: string; app_password: string }) =>
      apiData(`${ws(workspaceId)}/social-accounts/connect/bluesky`, socialAccountSchema, { method: 'POST', body }),
    /** The key names no channel: the answer lists those to choose from, and connectFinish connects them. */
    connectBuffer: (workspaceId: string, body: { brand_id: string; api_key: string }) =>
      apiData(`${ws(workspaceId)}/social-accounts/connect/buffer_ig`, connectCallbackSchema, { method: 'POST', body }),
    connectMastodon: (workspaceId: string, body: { brand_id: string; instance: string }) =>
      apiData(`${ws(workspaceId)}/social-accounts/connect/mastodon/start`, connectStartSchema, { method: 'POST', body }),
    pinterestBoards: (workspaceId: string, accountId: string) =>
      apiData(`${ws(workspaceId)}/social-accounts/${enc(accountId)}/pinterest-boards`, pinterestBoardListSchema),
    tiktokCreator: (workspaceId: string, accountId: string) =>
      apiData(`${ws(workspaceId)}/social-accounts/${enc(accountId)}/tiktok-creator`, tiktokCreatorSchema),
    /** Non-workspace OAuth callback: forwards ?code&state (or ?error) from the platform redirect. */
    callback: (provider: string, params: { code?: string; state?: string; error?: string }) =>
      apiData(`/social-accounts/callback/${enc(provider)}`, connectCallbackSchema, { query: params }),
  },
  media: {
    list: (workspaceId: string, params: MediaListParams): Promise<CursorPage<MediaAsset>> =>
      apiPage(`${ws(workspaceId)}/media`, mediaAssetListSchema, {
        query: { ...params, kind: params.kind || undefined, cursor: params.cursor ?? undefined, limit: params.limit ?? 60 },
      }),
    get: (workspaceId: string, mediaId: string) => apiData(`${ws(workspaceId)}/media/${enc(mediaId)}`, mediaAssetSchema),
    createUpload: (workspaceId: string, body: MediaUploadInput) =>
      apiData(`${ws(workspaceId)}/media/uploads`, mediaUploadResponseSchema, { method: 'POST', body }),
    complete: (workspaceId: string, mediaId: string) =>
      apiData(`${ws(workspaceId)}/media/${enc(mediaId)}/complete`, mediaCompleteSchema, { method: 'POST' }),
    update: (workspaceId: string, mediaId: string, body: { alt_text?: string; tags?: string[]; folder_id?: string | null }) =>
      apiData(`${ws(workspaceId)}/media/${enc(mediaId)}`, mediaAssetSchema, { method: 'PATCH', body }),
    remove: (workspaceId: string, mediaId: string) => apiVoid(`${ws(workspaceId)}/media/${enc(mediaId)}`, { method: 'DELETE' }),
    usage: (workspaceId: string, mediaId: string) => apiData(`${ws(workspaceId)}/media/${enc(mediaId)}/usage`, mediaUsageListSchema),
    folders: (workspaceId: string, brandId: string) =>
      apiData(`${ws(workspaceId)}/media-folders`, mediaFolderListSchema, { query: { brand_id: brandId } }),
    createFolder: (workspaceId: string, body: { brand_id: string; name: string; parent_id?: string | null }) =>
      apiData(`${ws(workspaceId)}/media-folders`, mediaFolderSchema, { method: 'POST', body }),
    updateFolder: (workspaceId: string, folderId: string, body: { name?: string; parent_id?: string | null }) =>
      apiData(`${ws(workspaceId)}/media-folders/${enc(folderId)}`, mediaFolderSchema, { method: 'PATCH', body }),
    removeFolder: (workspaceId: string, folderId: string) => apiVoid(`${ws(workspaceId)}/media-folders/${enc(folderId)}`, { method: 'DELETE' }),
  },
  posts: {
    list: (workspaceId: string, params: PostListParams): Promise<CursorPage<PostListItem>> =>
      apiPage(`${ws(workspaceId)}/posts`, postListSchema, { query: { ...params, cursor: params.cursor ?? undefined, limit: params.limit ?? 50 } }),
    get: (workspaceId: string, postId: string) => apiData(post(workspaceId, postId), postDetailSchema),
    /** The key says which first save this is: a retry after a lost answer passes the one of the first try. */
    create: (workspaceId: string, body: PostContentInput, idempotencyKey = newIdempotencyKey()) =>
      apiData(`${ws(workspaceId)}/posts`, postWriteSchema, { method: 'POST', body, idempotencyKey }),
    update: (workspaceId: string, postId: string, body: PostContentInput) => apiData(post(workspaceId, postId), postUpdateSchema, { method: 'PATCH', body }),
    remove: (workspaceId: string, postId: string) => apiVoid(post(workspaceId, postId), { method: 'DELETE' }),
    duplicate: (workspaceId: string, postId: string) =>
      apiData(`${post(workspaceId, postId)}/duplicate`, postWriteSchema, { method: 'POST', idempotencyKey: newIdempotencyKey() }),
    previewDraft: (workspaceId: string, body: PostContentInput, signal?: AbortSignal) =>
      apiData(`${ws(workspaceId)}/posts/preview`, postPreviewSchema, { method: 'POST', body, signal }),
    preview: (workspaceId: string, postId: string, versionId?: string) =>
      apiData(`${post(workspaceId, postId)}/preview`, postPreviewSchema, { query: { version_id: versionId } }),
    version: (workspaceId: string, postId: string, versionId: string) =>
      apiData(`${post(workspaceId, postId)}/versions/${enc(versionId)}`, postVersionSchema),
    /** versionId: what the person looked at. The server refuses another current version instead of publishing it unseen. */
    schedule: (workspaceId: string, postId: string, body: SchedulePayload, versionId?: string | null) =>
      apiData(`${post(workspaceId, postId)}/schedule`, scheduleResponseSchema, { method: 'POST', body: versionId ? { ...body, version_id: versionId } : body, idempotencyKey: newIdempotencyKey() }),
    publishNow: (workspaceId: string, postId: string, versionId?: string | null) =>
      apiData(`${post(workspaceId, postId)}/publish-now`, scheduleResponseSchema, { method: 'POST', body: versionId ? { version_id: versionId } : {}, idempotencyKey: newIdempotencyKey() }),
    cancel: (workspaceId: string, postId: string, reason?: string) =>
      apiData(`${post(workspaceId, postId)}/cancel`, cancelResponseSchema, { method: 'POST', body: reason ? { reason } : {} }),
    retryFailed: (workspaceId: string, postId: string) =>
      apiData(`${post(workspaceId, postId)}/retry-failed`, retryFailedSchema, { method: 'POST', idempotencyKey: newIdempotencyKey() }),
    retryTarget: (workspaceId: string, postId: string, targetId: string) =>
      apiData(`${post(workspaceId, postId)}/targets/${enc(targetId)}/retry`, targetStatusSchema, { method: 'POST', idempotencyKey: newIdempotencyKey() }),
    resolveTarget: (workspaceId: string, postId: string, targetId: string, body: { published: boolean; external_url?: string }) =>
      apiData(`${post(workspaceId, postId)}/targets/${enc(targetId)}/resolve`, targetStatusSchema, { method: 'POST', body }),
  },
  approvals: {
    pending: (workspaceId: string) => apiData(`${ws(workspaceId)}/approvals`, approvalRequestListSchema),
    forPost: (workspaceId: string, postId: string) => apiData(`${post(workspaceId, postId)}/approvals`, postApprovalsSchema),
    /** `version` is the one on the page: a newer one is refused instead of being sent unseen. */
    submit: (workspaceId: string, postId: string, version: { id: string; content_hash: string }, comment?: string) =>
      apiData(`${post(workspaceId, postId)}/submit`, submitResponseSchema, { method: 'POST', body: { version_id: version.id, content_hash: version.content_hash, ...(comment ? { comment } : {}) } }),
    /** The decisions name the version that was read: the same text may go out with another link. */
    approve: (workspaceId: string, postId: string, body: { comment?: string; content_hash?: string; version_id: string }) =>
      apiData(`${post(workspaceId, postId)}/approve`, decisionResponseSchema, { method: 'POST', body }),
    reject: (workspaceId: string, postId: string, body: { comment: string; content_hash?: string; version_id: string }) =>
      apiData(`${post(workspaceId, postId)}/reject`, decisionResponseSchema, { method: 'POST', body }),
    requestChanges: (workspaceId: string, postId: string, body: { comment: string; content_hash?: string; version_id: string }) =>
      apiData(`${post(workspaceId, postId)}/request-changes`, decisionResponseSchema, { method: 'POST', body }),
    revoke: (workspaceId: string, postId: string, body: { comment: string }) =>
      apiData(`${post(workspaceId, postId)}/revoke`, decisionResponseSchema, { method: 'POST', body }),
    comment: (workspaceId: string, postId: string, body: { comment: string }) =>
      apiData(`${post(workspaceId, postId)}/comments`, approvalHistorySchema, { method: 'POST', body }),
  },
  calendar: (workspaceId: string, params: { from: string; to: string; brand_id?: string; timezone?: string }) =>
    apiData(`${ws(workspaceId)}/calendar`, calendarItemListSchema, { query: params }),
  queue: {
    get: (workspaceId: string, params: { brand_id?: string; limit?: number } = {}) =>
      apiData(`${ws(workspaceId)}/queue`, queueResponseSchema, { query: { brand_id: params.brand_id, limit: params.limit ?? 200 } }),
    pause: (workspaceId: string, body: PauseInput) =>
      apiData(`${ws(workspaceId)}/queue/pause`, pauseResponseSchema, { method: 'POST', body, idempotencyKey: newIdempotencyKey() }),
    resumePreview: (workspaceId: string, pauseId: string) => apiData(`${ws(workspaceId)}/queue/resume-preview`, resumePreviewSchema, { query: { pause_id: pauseId } }),
    resume: (workspaceId: string, pauseId: string, overdue: 'spread' | 'publish_now' | 'draft' = 'spread') =>
      apiData(`${ws(workspaceId)}/queue/resume`, pauseResponseSchema, { method: 'POST', body: { pause_id: pauseId, overdue } }),
  },
  campaigns: {
    list: (workspaceId: string, brandId?: string) => apiData(`${ws(workspaceId)}/campaigns`, campaignListSchema, { query: { brand_id: brandId } }),
    get: (workspaceId: string, campaignId: string) => apiData(`${ws(workspaceId)}/campaigns/${enc(campaignId)}`, campaignSchema),
    create: (workspaceId: string, body: CampaignInput) =>
      apiData(`${ws(workspaceId)}/campaigns`, campaignSchema, { method: 'POST', body, idempotencyKey: newIdempotencyKey() }),
    update: (workspaceId: string, campaignId: string, body: CampaignInput) =>
      apiData(`${ws(workspaceId)}/campaigns/${enc(campaignId)}`, campaignSchema, { method: 'PATCH', body }),
    remove: (workspaceId: string, campaignId: string) => apiVoid(`${ws(workspaceId)}/campaigns/${enc(campaignId)}`, { method: 'DELETE' }),
  },
  templates: {
    list: (workspaceId: string, brandId?: string) => apiData(`${ws(workspaceId)}/templates`, templateListSchema, { query: { brand_id: brandId } }),
    create: (workspaceId: string, body: TemplateInput) => apiData(`${ws(workspaceId)}/templates`, templateSchema, { method: 'POST', body }),
    update: (workspaceId: string, templateId: string, body: TemplateInput) =>
      apiData(`${ws(workspaceId)}/templates/${enc(templateId)}`, templateSchema, { method: 'PATCH', body }),
    remove: (workspaceId: string, templateId: string) => apiVoid(`${ws(workspaceId)}/templates/${enc(templateId)}`, { method: 'DELETE' }),
  },
  linkPreview: (workspaceId: string, url: string, signal?: AbortSignal) =>
    apiData(`${ws(workspaceId)}/link-preview`, linkPreviewSchema, { query: { url }, signal }),
  notifications: {
    list: (workspaceId: string, unreadOnly = false) =>
      apiEnvelope(`${ws(workspaceId)}/notifications`, notificationsEnvelopeSchema, { query: { unread: unreadOnly ? true : undefined } }),
    markRead: (workspaceId: string, ids?: string[]) =>
      apiData(`${ws(workspaceId)}/notifications/read`, markedSchema, { method: 'POST', body: ids && ids.length > 0 ? { ids } : {} }),
  },
}
