/** Settings of one account (targets[].options), by the name the server knows them under. */
export type TargetOptions = Readonly<Record<string, unknown>>

export const YOUTUBE_LEVELS = ['private', 'unlisted', 'public'] as const
export const TIKTOK_SELF_ONLY = 'SELF_ONLY'

/** The options with one setting changed. What is empty or off is left out, the same as never having been set. */
export function withSetting(options: TargetOptions, name: string, value: string | boolean): Record<string, unknown> {
  const rest = Object.fromEntries(Object.entries(options).filter(([key]) => key !== name))
  return value === '' || value === false ? rest : { ...rest, [name]: value }
}
