import { z } from 'zod'

import { apiData, buildUrl, type QueryParams } from './client'

/** Reports of internal/analytics. A metric a platform does not give is null (shown as N/A), never 0. */
export const METRICS = ['impressions', 'reach', 'views', 'likes', 'comments', 'shares', 'saves', 'link_clicks', 'video_views', 'watch_time_ms', 'engagements'] as const
export type Metric = (typeof METRICS)[number]

const text = z.string().nullish().transform((value) => value ?? '')
const optionalNumber = z.number().nullish().transform((value) => value ?? null)
const list = <T extends z.ZodType>(item: T) => z.array(item).nullish().transform((value) => value ?? [])
const values = z.record(z.string(), z.number().nullable()).nullish().transform((value) => value ?? {})

const summarySchema = z.object({
  key: text,
  name: text,
  posts: z.number(),
  posts_published: z.number().default(0),
  metrics: values,
  /** How many posts reported each metric. */
  reporting: z.record(z.string(), z.number()).nullish().transform((value) => value ?? {}),
})
export type Summary = z.infer<typeof summarySchema>

const excluded = { excluded_providers: list(z.string()) }

export const overviewSchema = z.object({ from: z.string(), to: z.string(), current: summarySchema, previous: summarySchema, ...excluded })
const compareSchema = z.object({ groups: list(summarySchema), ...excluded })
const postSchema = z.object({
  target_id: z.string(),
  post_id: z.string(),
  account_name: text,
  provider: z.string(),
  title: text,
  external_url: z.string().nullish().transform((value) => value ?? null),
  published_at: z.string(),
  metrics: values,
  counts_to_date: z.boolean().default(false),
})
const topSchema = z.object({ posts: list(postSchema), ...excluded })
const slotSchema = z.object({ weekday: optionalNumber, hour_from: optionalNumber, hour_to: optionalNumber, score: z.number(), posts: z.number() })
export type TimeSlot = z.infer<typeof slotSchema>
const bestSchema = z.object({ enough_data: z.boolean(), level: text, slots: list(slotSchema), weekdays: list(slotSchema), posts_analysed: z.number().default(0), ...excluded })
const daySchema = z.object({
  social_account_id: z.string(),
  account_name: text,
  provider: z.string(),
  date: z.string(),
  followers: optionalNumber,
  follower_delta: optionalNumber,
  reach: optionalNumber,
  impressions: optionalNumber,
  profile_views: optionalNumber,
})
export type AccountDay = z.infer<typeof daySchema>
const accountsSchema = z.object({ days: list(daySchema) })
const usageSchema = z.object({ lines: list(z.object({ month: z.string(), provider: z.string(), operation: z.string(), units: z.number(), cost_usd: optionalNumber })) })

export interface AnalyticsFilter extends QueryParams {
  from: string
  to: string
  brand_id?: string
  provider?: string
  simulated?: boolean
}

const base = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/analytics`

export const analyticsApi = {
  overview: (ws: string, query: AnalyticsFilter) => apiData(`${base(ws)}/overview`, overviewSchema, { query }),
  compare: (ws: string, query: AnalyticsFilter, by: string) => apiData(`${base(ws)}/compare`, compareSchema, { query: { ...query, by } }),
  topPosts: (ws: string, query: AnalyticsFilter, metric: Metric) => apiData(`${base(ws)}/top-posts`, topSchema, { query: { ...query, metric, limit: 20 } }),
  bestTimes: (ws: string, query: AnalyticsFilter) => apiData(`${base(ws)}/best-times`, bestSchema, { query: { brand_id: query.brand_id, provider: query.provider, simulated: query.simulated } }),
  accounts: (ws: string, query: AnalyticsFilter) => apiData(`${base(ws)}/accounts`, accountsSchema, { query }),
  usage: (ws: string, query: AnalyticsFilter) => apiData(`${base(ws)}/usage`, usageSchema, { query }),
  /** Same-origin download link; the session cookie authorises it. */
  exportUrl: (ws: string, query: AnalyticsFilter, format: 'csv' | 'xlsx' | 'pdf') => buildUrl(`${base(ws)}/export`, { ...query, format }),
}
