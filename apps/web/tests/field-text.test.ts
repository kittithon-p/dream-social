import { describe, expect, it } from 'vitest'

import { ApiError } from '@/lib/api/client'
import { errorHeadline, errorMessage } from '@/lib/errors'
import { fieldText } from '@/lib/i18n/field-text'

import { enDict, thDict } from './dicts'
import { goSource, goSources } from './go-sources'

/** A cross-section of the server's messages; that none is missing is tested against its sources below. */
const MESSAGES = [
  'required', 'too long', 'too many', 'must be a valid e-mail address', 'must be an https URL',
  'must be an absolute http(s) URL without credentials', 'must be an IANA time zone such as Asia/Bangkok',
  'must not equal the e-mail address', 'incorrect password', 'invalid code', 'incorrect password for a@b.test',
  'must be at least 12 characters', 'must be at most 128 characters', 'must be 1-120 characters', '1-60 characters on one line',
  '1-100 characters of A-Z a-z 0-9 . _ ~ -', 'max 2000 characters', 'required, max 500 characters', 'required, at most 120 characters',
  'at most 500 ids', 'max 500 entries', 'must be 0-23', '0-10080', '1-60 hashtags', 'between 1 and 10', 'must be between 0 and 1,000,000',
  'must be YYYY-MM-DD', 'HH:MM', 'must be #RRGGBB', 'lowercase letters, digits and single dashes, max 60', 'already taken',
  'already exists', '2-40 lowercase letters, digits or underscores', 'reserved for a system role', 'cannot be changed',
  'select at least one permission', 'select at least one scope', 'select at least one brand or enable all_brands',
  'unknown role', 'must be on or after starts_on', 'enter the credentials again when the server changes',
  'not a client id of this platform', 'a Ghost Admin API key is required', 'choose at least one day',
  'template is required; AI rewriting is not available', 'must be 1-120 characters without / or \\',
]

describe('server field messages', () => {
  it('keeps the server words in English', () => {
    for (const message of MESSAGES) expect(fieldText(message, enDict)).toBe(message)
  })

  it('translates every listed message, with no English sentence and no unfilled value left', () => {
    for (const message of MESSAGES.filter((item) => item !== '1-60 hashtags')) {
      const text = fieldText(message, thDict)
      expect(text, message).not.toBe(thDict.errors.fields.invalid)
      expect(text, message).toMatch(/[\u0E00-\u0E7F]/)
      expect(text, message).not.toMatch(/\{(min|max|email)\}/)
    }
  })

  it('fills the numbers and the address', () => {
    expect(fieldText('must be at least 12 characters', thDict)).toContain('12')
    expect(fieldText('must be 1-120 characters', thDict)).toContain('120')
    expect(fieldText('incorrect password for a@b.test', thDict)).toContain('a@b.test')
  })

  it('never shows an unknown English message in another language', () => {
    expect(fieldText('something the web does not know', thDict)).toBe(thDict.errors.fields.invalid)
    expect(fieldText('toString', thDict)).toBe(thDict.errors.fields.invalid)
  })
})

/** Reasons a person never meets in the web app: it does not send the field, offers only valid values or checks them first. */
const API_ONLY = [
  'openai, anthropic, gemini, openai_compatible or local',
  'official providers use their own address',
  'every model needs a name',
  'prices must be between 0 and 100000 USD per million tokens',
  'usd_thb must be a positive exchange rate',
  'give text, instructions or an article',
  'YYYY-MM',
  'must be a uuid',
  'unknown task',
  'invalid id',
  'must be platform, brand, campaign or account',
  'unknown metric',
  'must be csv, xlsx or pdf',
  'must be keys or left out',
  'provide either code or recovery_code',
  '0 (Sunday) to 6',
  'days_before 0-60; reminders use the template',
  'not a cursor',
  'must be active or paused',
  'must be a uuid or null',
  'must be image/jpeg, image/png, image/webp, image/gif, video/mp4 or video/quicktime',
  'videos must use purpose video or reel',
  'only videos can use purpose video or reel',
  'must be poster, reel, image, video or thumbnail',
  'must be image, video or gif',
  'must be 60-604800 seconds',
  'unknown kind',
  'not an id',
  'email must be now, digest or off',
  'for TikTok only',
  'for YouTube only',
  'must be queue or next_slot',
  'must be planned, active, completed or archived',
  'a campaign cannot move to another brand',
  'a template cannot move to another brand',
  'duplicate account',
  'too large',
  'duplicate position',
  "must be one of the post's targets",
  'unknown status',
  'references a resource of another brand',
  'duplicate entry',
  'a post cannot move to another brand; duplicate it instead',
  'required for mode at (or local_date + local_time + timezone)',
  'give either at or local_date/local_time, not both',
  'only for mode at',
  'must be at, queue or next_slot',
  'required: RFC 3339 or YYYY-MM-DD',
  'must be spread, publish_now or draft',
  'cannot be stored',
  'send accounts or external_account_ids, not both',
  'each account once',
  'an account can be replaced only once',
  'replaces_account_id is not used for this platform',
  'that account was connected through the same app',
  'keys look like provider.flag_name',
  'must be validate_only or live',
  'required query parameter',
  'between 1 and 500 records',
  'HH:MM or empty',
  'Buddhist-era year, e.g. 2570',
  '1, 2, 3, 4 or other',
  'required, YYYY-MM-DD (Gregorian year)',
  'YYYY-MM-DD (Gregorian year)',
  'HH:MM, needs a start date',
  'HH:MM, or empty when unknown',
  'RFC 3339 date-time',
  'invalid cursor',
  'cannot be set on create',
  'must be active or archived',
  'must be manual, automatic or risk_based',
  'must be approve or wait',
  'must be at least 1 unless mode is automatic',
  'must be none, ghost, wordpress, custom or rss',
  'must be active or suspended',
]

/** Messages put together in the server, with an example of each; null: the web app cannot cause it, like those above. */
const COMPOSED: Record<string, string | null> = {
  '"must be 1-" + strconv.Itoa(maxValue)': 'must be 1-100',
  '"must be 1-"+strconv.Itoa(maxN)': 'must be 1-100',
  reason: 'must be at least 12 characters',
  '"incorrect password for " + inv.Email': 'incorrect password for a@b.test',
  '"one of "+strings.Join(triggers, ", ")': null,
  '"one of "+strings.Join(thresholdMetrics, ", ")': null,
  // The conditions of an automation rule, chosen from lists on the page, and the rule of a repeating post: see seriesReasons.
  'err.Error()': null,
  '"choose from "+strings.Join(Names, ", ")': null,
  '"must be one of "+strings.Join(supportedTypes, ", ")': null,
  '"fields are "+strings.Join(sheetFields, ", ")': null,
  'fmt.Sprintf("must be 1-%d bytes for %s", limit, info.kind)': 'must be 1-10485760 bytes for image',
  '"unknown kind "+k.Kind': null,
  '"unknown scope "+sc': null,
  'sc+" was not requested by the client"': null,
  'sc+" needs a permission your role does not have"': null,
  '"brand not found: " + id.String()': 'brand not found: 0192',
  '"must be one of "+strings.Join(contentKinds, ", ")': null,
  '"allowed keys: "+strings.Join(compose.UTMKeys, ", ")': null,
  '"unknown provider "+k': null,
  '"must be one of "+strings.Join(targetFormats, ", ")': null,
  '"media is not usable (status "+a.Status+")"': 'media is not usable (status rejected)',
  '"a brand can have at most " + strconv.Itoa(maxSlots) + " posting times"': 'a brand can have at most 200 posting times',
  '"unknown account " + item.ExternalAccountID': 'unknown account 42',
  'sc+" cannot be granted to an AI agent key"': null,
  '"unknown permission " + p': null,
}

/** Reasons about the rule of a repeating post that its form cannot cause: it sends a known kind, well-formed times and one end. */
const SERIES_API_ONLY = ['dates are YYYY-MM-DD HH:MM', 'give either a last date or a number of posts', 'start is YYYY-MM-DD', 'unknown kind "x"', 'weekdays are 0 (Sunday) to 6']

/** Every reason written in the rule of a repeating post, with the limits of the server in place of its placeholders. */
function seriesReasons(): string[] {
  const source = goSource('internal/series/rule.go')
  return [...source.matchAll(/fmt\.Errorf\(/g)].map((call) => {
    const [pattern, value] = parts(source, call.index + call[0].length - 1)
    const limit = new RegExp(`\\b${value}\\s*=\\s*(\\d+)`).exec(source)?.[1]
    return (JSON.parse(pattern!) as string).replace('%d', () => limit!).replace('%s', '2027-01-02 10:00').replace('%q', '"x"')
  })
}

/** The arguments of a call, or the entries of a literal, from its opening bracket on. */
function parts(source: string, open: number): string[] {
  const found: string[] = []
  let depth = 0
  let start = open + 1
  for (let i = open; i < source.length; i++) {
    const char = source[i]!
    if (char === '"' || char === '`' || char === "'") {
      for (i++; source[i] !== char; i++) if (source[i] === '\\' && char !== '`') i++
    } else if ('([{'.includes(char)) depth++
    else if (')]}'.includes(char)) {
      depth--
      if (depth === 0) return [...found, source.slice(start, i).trim()]
    } else if (char === ',' && depth === 1) {
      found.push(source.slice(start, i).trim())
      start = i + 1
    }
  }
  return found
}

/** Every reason for refusing a field in the server's sources: those written out and the expressions that build one. */
function serverMessages(): { written: Set<string>; built: Set<string> } {
  const written = new Set<string>()
  const built = new Set<string>()
  const add = (expression: string) => (/^"(?:[^"\\]|\\.)*"$/.test(expression) ? written.add(JSON.parse(expression) as string) : built.add(expression))
  for (const source of goSources()) {
    if (!source.includes('httpx.Validation')) continue
    for (const call of source.matchAll(/\bv\.(?:Check|Add)\(/g)) add(parts(source, call.index + call[0].length - 1).at(-1)!)
    for (const literal of source.matchAll(/httpx\.Validation\{(?=[^}])/g)) {
      for (const entry of parts(source, literal.index + literal[0].length - 1)) if (entry) add(entry.replace(/^(?:"[^"]*"|[\w.]+(?:\([^)]*\))?):\s*/, ''))
    }
  }
  return { written, built }
}

describe('the messages in the server\'s sources', () => {
  const { written, built } = serverMessages()
  const unknown = (message: string) => fieldText(message, thDict) === thDict.errors.fields.invalid

  it('are all translated, or known to be out of reach of the web app', () => {
    expect(written.size).toBeGreaterThan(150)
    // A new message belongs into lib/i18n/field-text.ts; only one that no page can cause belongs into API_ONLY.
    expect([...written].filter(unknown).sort()).toEqual([...API_ONLY].sort())
  })

  it('are translated when they are put together, too', () => {
    expect([...built].sort()).toEqual(Object.keys(COMPOSED).sort())
    for (const example of Object.values(COMPOSED)) if (example) expect(unknown(example), example).toBe(false)
  })

  it('are translated for the rule of a repeating post', () => {
    const reasons = seriesReasons()
    expect(reasons).toContain('give 1 to 50 dates')
    expect(reasons.filter(unknown).sort()).toEqual(SERIES_API_ONLY)
  })

  it('stand next to the general sentence where no field can show them', () => {
    const refused = new ApiError({ status: 422, code: 'validation_failed', message: '', details: { rule: 'the rule gives no time in the future', other: 'something the web does not know' } })
    expect(errorMessage(refused, thDict)).toBe(`${errorHeadline(refused, thDict)} ${thDict.errors.fields.noTimes}`)
    expect(fieldText('must be 1-10485760 bytes for image', enDict)).toContain('10')
  })
})
