import { queryOptions, useQuery } from '@tanstack/react-query'
import { z } from 'zod'

import { apiData } from './client'

const blackoutSchema = z.object({ weekday: z.array(z.number()), from: z.string(), to: z.string() })
const rulesSchema = z.object({
  min_interval_minutes: z.number(),
  daily_post_limit: z.number(),
  reels_min_lead_minutes: z.number(),
  duplicate_window_days: z.number(),
  block_expired_content: z.boolean(),
  blackouts: z.array(blackoutSchema),
  holidays: z.array(z.string()),
})
const affectedSchema = z.object({
  count: z.number(),
  posts: z.array(
    z.object({
      post_id: z.string(),
      social_account_id: z.string(),
      title: z.string(),
      scheduled_at: z.string(),
      // Only in newly_affected: a time that a repeating post has planned (post_id is then the source), and "paused" or
      // "awaiting_approval" for what does not simply go out at its time.
      series_id: z.string().optional(),
      state: z.string().optional(),
    }),
  ),
})
const scheduleSchema = z.object({
  affected: affectedSchema,
  // Only in the answer of saving blackouts and holidays: what that change has newly covered. count is per post and
  // account, post_count counts each post and each planned time once.
  newly_affected: affectedSchema.extend({ post_count: z.number() }).optional(),
  timezone: z.string(),
  brand: rulesSchema,
  accounts: z.array(rulesSchema.extend({ social_account_id: z.string() })),
  slots: z.array(z.object({ id: z.string(), social_account_id: z.string().nullable(), weekday: z.number(), time: z.string(), content_kind: z.string().nullable() })),
})
const nextSlotsSchema = z.object({ timezone: z.string(), times: z.array(z.string()) })

export type Blackout = z.infer<typeof blackoutSchema>
export type PostingRules = z.infer<typeof rulesSchema>
export type PostingSchedule = z.infer<typeof scheduleSchema>
export type NewlyCovered = NonNullable<PostingSchedule['newly_affected']>
export type PostingPeriods = Pick<PostingRules, 'blackouts' | 'holidays'>

export interface SlotInput {
  social_account_id?: string
  weekdays: number[]
  time: string
  content_kind?: string
}

const enc = encodeURIComponent
const brand = (workspaceId: string, brandId: string) => `/workspaces/${enc(workspaceId)}/brands/${enc(brandId)}`

export const postingScheduleApi = {
  get: (w: string, b: string) => apiData(`${brand(w, b)}/posting-schedule`, scheduleSchema),
  savePeriods: (w: string, b: string, body: PostingPeriods) => apiData(`${brand(w, b)}/posting-schedule`, scheduleSchema, { method: 'PUT', body }),
  saveAccount: (w: string, b: string, accountId: string, body: PostingRules) =>
    apiData(`${brand(w, b)}/posting-schedule/accounts/${enc(accountId)}`, scheduleSchema, { method: 'PUT', body }),
  followBrand: (w: string, b: string, accountId: string) =>
    apiData(`${brand(w, b)}/posting-schedule/accounts/${enc(accountId)}`, scheduleSchema, { method: 'DELETE' }),
  addSlots: (w: string, b: string, body: SlotInput) => apiData(`${brand(w, b)}/posting-slots`, scheduleSchema, { method: 'POST', body }),
  removeSlot: (w: string, b: string, slotId: string) => apiData(`${brand(w, b)}/posting-slots/${enc(slotId)}`, scheduleSchema, { method: 'DELETE' }),
  nextSlots: (w: string, accountId: string, contentKind: string) =>
    apiData(`/workspaces/${enc(w)}/social-accounts/${enc(accountId)}/next-slots`, nextSlotsSchema, { query: { content_kind: contentKind, count: 1 } }),
}

export const postingScheduleKey = (workspaceId: string, brandId: string) => ['posting-schedule', workspaceId, brandId] as const

export const postingScheduleQuery = (workspaceId: string, brandId: string) =>
  queryOptions({ queryKey: postingScheduleKey(workspaceId, brandId), queryFn: () => postingScheduleApi.get(workspaceId, brandId) })

export function usePostingSchedule(workspaceId: string, brandId: string) {
  return useQuery(postingScheduleQuery(workspaceId, brandId))
}
