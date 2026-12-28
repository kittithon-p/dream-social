/** Settings of one account (targets[].options), by the name the server knows them under. */
export type TargetOptions = Readonly<Record<string, unknown>>

export const YOUTUBE_LEVELS = ['private', 'unlisted', 'public'] as const
export const TIKTOK_SELF_ONLY = 'SELF_ONLY'

/** The options with one setting changed. What is empty or off is left out, the same as never having been set. */
export function withSetting(options: TargetOptions, name: string, value: string | boolean): Record<string, unknown> {
  const rest = Object.fromEntries(Object.entries(options).filter(([key]) => key !== name))
  return value === '' || value === false ? rest : { ...rest, [name]: value }
}

/** A switch as the server reads it (strconv.ParseBool): the API may have sent it as text. */
export const isOn = (value: unknown): boolean => value === true || (typeof value === 'string' && ['1', 't', 'T', 'TRUE', 'true', 'True'].includes(value))

/** The audience of a saved post is no longer among those the platform offers, so it would refuse the post. */
export function audienceGone(options: TargetOptions, offered: readonly string[]): boolean {
  const level = String(options.privacy_level ?? '')
  return level !== '' && !offered.includes(level)
}

/** The time the API gave a post for showing it on the platform, read as the server reads it: RFC 3339 or seconds. */
export function plannedTime(options: TargetOptions): Date | null {
  const raw = String(options.scheduled_publish_time ?? '')
  const seconds = /^\d+$/.test(raw) ? Number(raw) : 0
  if (seconds === 0 && !/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)$/.test(raw)) return null
  const at = new Date(seconds > 0 ? seconds * 1000 : raw)
  return Number.isNaN(at.getTime()) ? null : at
}
