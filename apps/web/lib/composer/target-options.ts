import { utcDay } from '@/lib/datetime'

/** Settings of one account (targets[].options), by the name the server knows them under. */
export type TargetOptions = Readonly<Record<string, unknown>>

export const YOUTUBE_LEVELS = ['private', 'unlisted', 'public'] as const
export const TIKTOK_SELF_ONLY = 'SELF_ONLY'

/** The options with one setting changed. What is empty or off is left out, the same as never having been set. */
export function withSetting(options: TargetOptions, name: string, value: string | boolean): Record<string, unknown> {
  const rest = Object.fromEntries(Object.entries(options).filter(([key]) => key !== name))
  return value === '' || value === false ? rest : { ...rest, [name]: value }
}

/** A setting as the server reads it: text or a number, nothing for anything else. */
export const optionText = (options: TargetOptions, name: string): string => {
  const value = options[name]
  return typeof value === 'string' ? value : typeof value === 'number' ? String(value) : ''
}

/** A switch as the server reads it (strconv.ParseBool): the API may have sent it as text. */
export const isOn = (value: unknown): boolean => value === true || (typeof value === 'string' && ['1', 't', 'T', 'TRUE', 'true', 'True'].includes(value))

/** Until TikTok has reviewed the app it shows every post to the owner alone, whatever the account offers. */
export const tiktokAudiences = (creator: { reviewed: boolean; privacy_levels: readonly string[] }): readonly string[] => (creator.reviewed ? creator.privacy_levels : [TIKTOK_SELF_ONLY])

/** The audience of a saved post is no longer among those the platform offers, so it would refuse the post. */
export function audienceGone(options: TargetOptions, offered: readonly string[]): boolean {
  const level = optionText(options, 'privacy_level')
  return level !== '' && !offered.includes(level)
}

const RFC3339 = /^(\d{4})-(\d\d)-(\d\d)T(\d{1,2}):(\d\d):(\d\d)(?:[.,](\d+))?(?:Z|([+-])(\d\d):(\d\d))$/

/**
 * The time the API gave a post for showing it on the platform: RFC 3339 or seconds. It has to be read exactly as the
 * server reads it (adapterkit.OptTime), because a time that is not seen here would make a video public all the same.
 * Both are tested with internal/social/adapterkit/testdata/times.json.
 */
export function plannedTime(options: TargetOptions): Date | null {
  const raw = optionText(options, 'scheduled_publish_time')
  const at = /^\+?\d+$/.test(raw) ? new Date(Number(raw) > 0 ? Number(raw) * 1000 : NaN) : fromRfc3339(raw)
  return at && !Number.isNaN(at.getTime()) ? at : null
}

function fromRfc3339(raw: string): Date | null {
  const found = RFC3339.exec(raw)
  if (!found) return null
  const [year, month, day, hour, minute, second] = found.slice(1, 7).map(Number) as [number, number, number, number, number, number]
  const [ahead, aheadMinutes] = [Number(found[9] ?? 0), Number(found[10] ?? 0)]
  const date = utcDay(year, month - 1, day)
  // Date would turn 30 February into 2 March and 24:00 into the next day; the server refuses both.
  if (date.getUTCMonth() !== month - 1 || date.getUTCDate() !== day || hour > 23 || minute > 59 || second > 59 || ahead > 24 || aheadMinutes > 60) return null
  const offset = (ahead * 60 + aheadMinutes) * (found[8] === '-' ? -1 : 1)
  return new Date(date.getTime() + ((hour * 60 + minute - offset) * 60 + second) * 1000 + Math.trunc(Number(`0.${found[7] ?? 0}`) * 1000))
}
