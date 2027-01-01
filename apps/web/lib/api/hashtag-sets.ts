import { queryOptions, useQuery } from '@tanstack/react-query'
import { z } from 'zod'

import { apiData, apiVoid } from './client'

const setSchema = z.object({ id: z.string(), name: z.string(), tags: z.array(z.string()), updated_at: z.string() })
export type HashtagSet = z.infer<typeof setSchema>

const enc = encodeURIComponent
const base = (workspaceId: string, brandId: string) => `/workspaces/${enc(workspaceId)}/brands/${enc(brandId)}/hashtag-sets`

export const hashtagSetsApi = {
  list: (w: string, b: string) => apiData(base(w, b), z.array(setSchema)),
  create: (w: string, b: string, body: { name: string; tags: string[] }) => apiData(base(w, b), setSchema, { method: 'POST', body }),
  update: (w: string, b: string, id: string, body: { name: string; tags: string[] }) => apiData(`${base(w, b)}/${enc(id)}`, setSchema, { method: 'PATCH', body }),
  remove: (w: string, b: string, id: string) => apiVoid(`${base(w, b)}/${enc(id)}`, { method: 'DELETE' }),
}

export const hashtagSetsKey = (workspaceId: string, brandId: string) => ['hashtag-sets', workspaceId, brandId] as const

export const hashtagSetsQuery = (workspaceId: string, brandId: string) =>
  queryOptions({ queryKey: hashtagSetsKey(workspaceId, brandId), queryFn: () => hashtagSetsApi.list(workspaceId, brandId) })

export function useHashtagSets(workspaceId: string, brandId: string, enabled = true) {
  return useQuery({ ...hashtagSetsQuery(workspaceId, brandId), enabled: enabled && brandId !== '' })
}
