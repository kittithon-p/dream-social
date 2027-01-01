import { queryOptions, useQuery } from '@tanstack/react-query'
import { z } from 'zod'

import { apiData } from './client'

const occurrenceSchema = z.object({ local: z.string(), at: z.string(), state: z.string(), reason_code: z.string(), post_id: z.string().nullable() })
const seriesSchema = z.object({
  id: z.string(),
  source_post_id: z.string(),
  timezone: z.string(),
  state: z.string(),
  pause_reason: z.string(),
  counts: z.record(z.string(), z.number()),
  content_changed: z.boolean(),
  skips_approval: z.boolean(),
  made_by_ai: z.boolean(),
  occurrences: z.array(occurrenceSchema).optional(),
})
const previewSchema = z.object({ warnings: z.array(z.string()).optional(), timezone: z.string(), count: z.number(), first: z.array(z.object({ local: z.string(), at: z.string(), refused: z.array(z.string()) })) })

export type Series = z.infer<typeof seriesSchema>
export type SeriesPreview = z.infer<typeof previewSchema>

export interface SeriesRule {
  kind: 'dates' | 'daily' | 'weekly' | 'monthly'
  dates?: string[]
  start?: string
  time?: string
  interval?: number
  weekdays?: number[]
  until?: string
  count?: number
}

const enc = encodeURIComponent
const ws = (w: string) => `/workspaces/${enc(w)}`

export const seriesApi = {
  preview: (w: string, postId: string, body: SeriesRule) => apiData(`${ws(w)}/posts/${enc(postId)}/series/preview`, previewSchema, { method: 'POST', body }),
  create: (w: string, postId: string, body: SeriesRule, versionId?: string | null) =>
    apiData(`${ws(w)}/posts/${enc(postId)}/series`, seriesSchema, { method: 'POST', body: versionId ? { ...body, version_id: versionId } : body }),
  forPost: (w: string, postId: string) => apiData(`${ws(w)}/series`, z.array(seriesSchema), { query: { post_id: postId } }),
  get: (w: string, id: string) => apiData(`${ws(w)}/series/${enc(id)}`, seriesSchema),
  action: (w: string, id: string, action: 'pause' | 'resume' | 'stop', cancelPosts = false) =>
    apiData(`${ws(w)}/series/${enc(id)}/${action}`, seriesSchema, { method: 'POST', body: action === 'resume' ? undefined : { cancel_posts: cancelPosts } }),
  /** `versionId` is the version of the source the person looked at; another current version is refused. */
  updateContent: (w: string, id: string, versionId: string) => apiData(`${ws(w)}/series/${enc(id)}/update-content`, seriesSchema, { method: 'POST', body: { version_id: versionId } }),
}

export const seriesKey = (w: string, id: string) => ['workspaces', w, 'series', id] as const

export function useSeries(w: string, id: string | null) {
  return useQuery({ queryKey: seriesKey(w, id ?? 'none'), queryFn: () => seriesApi.get(w, id as string), enabled: id !== null })
}

export const postSeriesQuery = (w: string, postId: string) => queryOptions({ queryKey: ['workspaces', w, 'series', 'post', postId], queryFn: () => seriesApi.forPost(w, postId) })

export function usePostSeries(w: string, postId: string) {
  return useQuery(postSeriesQuery(w, postId))
}
