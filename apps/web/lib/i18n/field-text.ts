import { format, type Dictionary } from '@/lib/i18n'
import { formatBytes } from '@/lib/pages/plans'

/**
 * The server explains a refused field in English only. These are its messages for the fields the web forms send;
 * the sentences live in the dictionary. A message that is not listed gets the general sentence.
 */
const EXACT: Record<string, string> = {}

function known(key: string, ...messages: string[]): void {
  for (const message of messages) EXACT[message] = key
}

known('required', 'required', 'required for this provider', 'required for this type', 'required for a new client id', 'required: tell the author why', 'message is required', 'webhook_id is required')
known('tooLong', 'too long', 'text too long')
known('tooMany', 'too many')
known('email', 'must be a valid e-mail address')
known('url', 'must be an http(s) URL', 'must be an http(s) URL without credentials', 'must be an absolute http(s) URL without credentials', 'required http(s) URL')
known('httpsUrl', 'must be an https URL', 'required https URL of the published post')
known('timezone', 'must be an IANA time zone', 'must be an IANA time zone such as Asia/Bangkok')
known('passwordIsEmail', 'must not equal the e-mail address')
known('wrongPassword', 'incorrect password')
known('wrongCode', 'invalid code')
known('date', 'must be YYYY-MM-DD', 'dates are YYYY-MM-DD')
known('time', 'must be HH:MM', 'HH:MM', 'HH:MM is required', 'weekdays are 0-6 and times are HH:MM')
known('color', 'must be #RRGGBB', 'must be a hex colour like #354FCC')
known('slug', 'lowercase letters, digits and single dashes, max 60')
known('currency', 'must be an ISO 4217 code such as USD')
known('language', 'must be one of the supported languages', 'must be a language tag such as en, th or pt-BR')
known(
  'taken',
  'already taken',
  'already exists',
  'already used by another brand in this workspace',
  'a template with this name already exists',
  'this brand already has a set with this name',
  'a folder with this name already exists here',
  'already connected in this workspace',
  'used by another plan',
)
known('roleKey', '2-40 lowercase letters, digits or underscores')
known('reservedKey', 'reserved for a system role')
known('cannotChange', 'cannot be changed')
known('selectPermission', 'select at least one permission')
known('selectScope', 'select at least one scope')
known('selectBrand', 'select at least one brand or enable all_brands', 'select at least one brand or omit for all brands', 'select at least one brand, or send null for all brands')
known(
  'unavailable',
  'unknown role',
  'contains an unknown brand',
  'no such plan',
  'not a website of this brand',
  'webhook not found for this brand',
  'campaign not found in this brand',
  'folder not found in this brand',
  'parent folder not found in this brand',
  "media not found in this brand's library",
  'social account not found',
  'not a plan that can be bought',
  'unknown or unavailable action',
)
known('otherBrand', 'belongs to another brand', 'social account belongs to another brand', 'accounts of this brand only', 'account_ids must be accounts of this brand')
known('endBeforeStart', 'must be on or after starts_on', 'before the start date', 'must be after from', 'must not be before from')
known('future', 'must be in the future')
known('enterSecretAgain', 'enter the key again when the server changes', 'enter the credentials again when the server changes')
known('httpsForKey', 'an API key needs https unless the server is on a private network')
known('clientId', 'not a client id of this platform')
known('clientSecret', 'no spaces, at most 500 characters')
known('ghostKeyRequired', 'a Ghost Admin API key is required')
known('ghostKey', 'the Ghost Admin API key must look like <id>:<secret>')
known('userPassword', 'username and app_password are both required')
known('chooseDay', 'choose at least one day')
known('chooseAccount', 'choose the accounts of the post first', 'choose 1-50 accounts')
known('oneLine', '1-60 characters on one line')
known('accountId', '1-100 characters of A-Z a-z 0-9 . _ : @ -')
known('hashtag', 'a hashtag is at most 100 characters without # < >')
known('folderName', 'must be 1-120 characters without / or \\')
known('folderSelf', 'a folder cannot be moved into itself or its subfolder')
known('oneDraft', 'at most one of create_draft or create_reminder per rule')
known('reminderSchedule', 'a reminder schedules itself; remove schedule_post')
known('templateRequired', 'template is required; AI rewriting is not available')
known('aboveZero', 'must be more than 0')
known('sheet', 'the address or id of a Google sheet')
known('version', 'not a version of this platform')
known('digits', 'at most 32 digits, for Meta only')
known('noTimes', 'the rule gives no time in the future')
known('withinYear', 'the last date is within a year of the start')

const PATTERNS: [RegExp, string][] = [
  [/^incorrect password for (?<email>\S+)$/, 'wrongPasswordFor'],
  [/^must be at least (?<min>\d+) characters$/, 'minChars'],
  [/^(?:must be )?(?<min>\d+)-(?<max>\d+) characters(?: of .*)?$/, 'length'],
  [/^(?:required, )?(?:must be at most|at most|max) (?<max>\d+) characters$/, 'maxChars'],
  [/^required, (?:at most|max) (?<max>\d+) characters$/, 'maxChars'],
  [/^each (?:hashtag|tag) must be at most (?<max>\d+) characters$/, 'maxChars'],
  [/^(?:at most|max) (?<max>\d+)(?: (?:hashtags|tags|models|entries|brands|targets|media items|ids|posts))?$/, 'maxItems'],
  [/^a brand can have at most (?<max>\d+) (?:sets|posting times)$/, 'maxItems'],
  [/^give (?<min>\d+)(?:-| to )(?<max>\d+) (?:posts|dates)$/, 'itemRange'],
  [/^the interval is at most (?<max>\d+)$/, 'maxItems'],
  [/^range must be at most (?<max>\d+) days$/, 'maxDays'],
  [/^\d{4}-\d{2}-\d{2} \d{2}:\d{2} has passed$/, 'future'],
  [/^(?:media is not usable|unknown account|brand not found:) /, 'unavailable'],
  [/^(?:must be )?(?<min>\d+)-(?<max>\d+)(?: hashtags)?$/, 'range'],
  [/^(?:must be )?between (?<min>\d+) and (?<max>[\d,]+)$/, 'range'],
]

export function fieldText(message: string, dict: Dictionary): string {
  const texts: Record<string, string> = dict.errors.fields
  // A number of bytes means little to anybody.
  const bytes = /^must be 1-(\d+) bytes for \w+$/.exec(message)?.[1]
  if (bytes) return format(texts.fileSize!, { size: formatBytes(Number(bytes), dict.meta.code) }, dict.meta.code)
  // English readers keep the server's own words, which are more exact than any general sentence.
  if (dict.meta.code === 'en') return message
  if (Object.hasOwn(EXACT, message)) return texts[EXACT[message]!]!
  for (const [pattern, key] of PATTERNS) {
    const match = pattern.exec(message)
    if (match) return format(texts[key]!, match.groups ?? {}, dict.meta.code)
  }
  return texts.invalid!
}
