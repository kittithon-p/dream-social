import { z } from 'zod'

import { apiData } from './client'

/** What the installation still needs (internal/setup); states and codes only, never a setting's value. */
export const setupStatusSchema = z.object({
  public_url: z.string(),
  items: z.array(z.object({ key: z.string(), state: z.string(), code: z.string().nullish().transform((value) => value ?? ''), at: z.string().nullish().transform((value) => value ?? null) })),
  platforms: z.array(z.object({ provider: z.string(), configured: z.boolean() })),
})
export type SetupStatus = z.infer<typeof setupStatusSchema>

export const setupApi = { status: () => apiData('/operator/setup', setupStatusSchema) }
