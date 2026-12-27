import { z } from 'zod'

import { apiData, newIdempotencyKey } from './client'

/** Actions on several posts at once: every post is handled on its own and reports how it went. */
const text = z.string().nullish().transform((value) => value ?? '')

export const bulkResultSchema = z.object({
  post_id: z.string(),
  ok: z.boolean().default(false),
  post_status: text,
  code: text,
  params: z.record(z.string(), z.unknown()).nullish().transform((value) => value ?? {}),
})
export type BulkResult = z.infer<typeof bulkResultSchema>
const results = z.object({ results: z.array(bulkResultSchema).nullish().transform((value) => value ?? []) })

export const articlePostSchema = z.object({ post_id: z.string(), title: text, caption_excerpt: text, status: z.string(), scheduled_targets: z.number().default(0) })
export type ArticlePost = z.infer<typeof articlePostSchema>

/** The server takes at most this many posts at once. */
export const BULK_LIMIT = 100
/** Drafts that skip the approval are read first: no more of them than somebody reads in one go. */
export const RELEASE_LIMIT = 20

const ws = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}`

export const bulkApi = {
  /** versions: post id → the version somebody read; without it only an approved post is scheduled. */
  schedule: (workspaceId: string, postIds: string[], mode: 'queue' | 'next_slot', versions: Record<string, string>) => apiData(`${ws(workspaceId)}/posts/bulk/schedule`, results, { method: 'POST', body: { post_ids: postIds, mode, versions }, idempotencyKey: newIdempotencyKey() }),
  cancel: (workspaceId: string, postIds: string[], reason?: string) => apiData(`${ws(workspaceId)}/posts/bulk/cancel`, results, { method: 'POST', body: { post_ids: postIds, ...(reason ? { reason } : {}) }, idempotencyKey: newIdempotencyKey() }),
  articlePosts: (workspaceId: string, articleId: string) =>
    apiData(`${ws(workspaceId)}/articles/${encodeURIComponent(articleId)}/scheduled-posts`, z.object({ posts: z.array(articlePostSchema).nullish().transform((value) => value ?? []) })),
  cancelArticlePosts: (workspaceId: string, articleId: string, reason?: string) =>
    apiData(`${ws(workspaceId)}/articles/${encodeURIComponent(articleId)}/cancel-posts`, results, { method: 'POST', body: reason ? { reason } : {}, idempotencyKey: newIdempotencyKey() }),
  deletePublished: (workspaceId: string, postId: string, targetId: string) =>
    apiData(`${ws(workspaceId)}/posts/${encodeURIComponent(postId)}/targets/${encodeURIComponent(targetId)}/delete-published`, z.object({ removed: z.boolean().default(true), first_comment: z.enum(['', 'deleted', 'stays', 'unknown']).optional() }), { method: 'POST' }),
  /** Records that a person deleted a published post on the platform themselves; nothing is sent there. */
  markRemoved: (workspaceId: string, postId: string, targetId: string) =>
    apiData(`/workspaces/${encodeURIComponent(workspaceId)}/posts/${encodeURIComponent(postId)}/targets/${encodeURIComponent(targetId)}/mark-removed`, z.object({ removed: z.boolean().default(true) }), { method: 'POST' }),
}
