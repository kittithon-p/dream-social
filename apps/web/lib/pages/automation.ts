import { OPERATORS, type Action, type Automation, type AutomationRule, type Condition, type ConditionField, type Trigger, type TriggerConfig } from '@/lib/api/automation'
import { formatClock, formatPlainDate } from '@/lib/datetime'
import { intlLocale, type AppLocale } from '@/lib/i18n'

export interface RuleDraft {
  brandId: string
  name: string
  description: string
  trigger: Trigger
  time: string
  weekdays: number[]
  daysBefore: string
  metric: string
  atLeast: string
  windowDays: string
  conditions: Condition[]
  actions: Action[]
  maxPerHour: string
  paused: boolean
}

export function toDraft(rule: Automation | null, brandId: string): RuleDraft {
  const config: TriggerConfig = rule?.trigger_config ?? {}
  return {
    brandId: rule?.brand_id ?? brandId,
    name: rule?.name ?? '',
    description: rule?.description ?? '',
    trigger: (rule?.trigger_type as Trigger) ?? 'article_published',
    time: config.time ?? '09:00',
    weekdays: config.weekdays ?? [],
    daysBefore: config.days_before?.toString() ?? '3',
    metric: config.metric ?? 'engagements',
    atLeast: config.at_least?.toString() ?? '',
    windowDays: config.window_days?.toString() ?? '7',
    conditions: rule?.conditions ?? [],
    actions: rule && rule.actions.length > 0 ? rule.actions : [{ type: 'create_draft' }],
    maxPerHour: rule?.max_runs_per_hour.toString() ?? '10',
    paused: rule?.status === 'paused',
  }
}

/** Only the settings the chosen trigger reads are sent. */
function triggerConfig(draft: RuleDraft): TriggerConfig {
  switch (draft.trigger) {
    case 'scheduled_time':
      return { time: draft.time, ...(draft.weekdays.length > 0 ? { weekdays: [...draft.weekdays].sort((a, b) => a - b) } : {}) }
    case 'deadline_approaching':
    case 'token_expiring':
      return { days_before: Number(draft.daysBefore) }
    case 'engagement_threshold':
      return { metric: draft.metric, at_least: Number(draft.atLeast), window_days: Number(draft.windowDays) }
    default:
      return {}
  }
}

function cleanAction(action: Action): Action {
  switch (action.type) {
    case 'create_draft':
      return { type: action.type, ...(action.account_ids?.length ? { account_ids: action.account_ids } : {}), ...(action.template?.trim() ? { template: action.template } : {}), ...(action.use_ai ? { use_ai: true } : {}), ...(action.attach_picture ? { attach_picture: true } : {}) }
    case 'create_reminder':
      return { type: action.type, days_before: action.days_before ?? 1, ...(action.account_ids?.length ? { account_ids: action.account_ids } : {}), ...(action.template?.trim() ? { template: action.template } : {}) }
    case 'update_post':
      return { type: action.type, template: action.template ?? '' }
    case 'send_notification':
      return { type: action.type, message: action.message ?? '' }
    case 'call_webhook':
      return { type: action.type, ...(action.webhook_id ? { webhook_id: action.webhook_id } : {}) }
    default:
      return { type: action.type }
  }
}

export function toRule(draft: RuleDraft): AutomationRule {
  return {
    brand_id: draft.brandId,
    name: draft.name.trim(),
    description: draft.description.trim(),
    trigger_type: draft.trigger,
    trigger_config: triggerConfig(draft),
    conditions: draft.conditions,
    actions: draft.actions.map(cleanAction),
    max_runs_per_hour: Number(draft.maxPerHour),
    paused: draft.paused,
  }
}

export type RuleProblem = 'name' | 'atLeast' | 'condition' | 'template' | 'message' | 'webhook'

/** The first thing that keeps the rule from being saved, and the field it is in (`name`, `message.1`, …). */
export function ruleProblem(draft: RuleDraft): { problem: RuleProblem; field: string } | null {
  if (!draft.name.trim()) return { problem: 'name', field: 'name' }
  if (draft.trigger === 'engagement_threshold' && !(Number(draft.atLeast) > 0)) return { problem: 'atLeast', field: 'atLeast' }
  const condition = draft.conditions.findIndex((entry) => !entry.any && !entry.value?.trim())
  if (condition >= 0) return { problem: 'condition', field: `condition.${condition}` }
  const checks: [RuleProblem, (action: Action) => boolean][] = [
    ['template', (action) => action.type === 'update_post' && !action.template?.trim()],
    ['message', (action) => action.type === 'send_notification' && !action.message?.trim()],
    ['webhook', (action) => action.type === 'call_webhook' && !action.webhook_id],
  ]
  for (const [problem, wrong] of checks) {
    const index = draft.actions.findIndex(wrong)
    if (index >= 0) return { problem, field: `${problem}.${index}` }
  }
  return null
}

const RULE_DETAILS: Record<string, string> = {
  name: 'name',
  description: 'description',
  trigger_type: 'trigger',
  'trigger_config.time': 'time',
  'trigger_config.days_before': 'daysBefore',
  'trigger_config.metric': 'metric',
  'trigger_config.at_least': 'atLeast',
  'trigger_config.window_days': 'windowDays',
  max_runs_per_hour: 'maxPerHour',
}

/** The form field a server detail key is about; null when the form has none. */
export function ruleDetailField(key: string): string | null {
  const action = /^actions(?:\[(\d+)\])?$/.exec(key)
  if (action) return `action.${action[1] ?? 0}`
  return RULE_DETAILS[key] ?? null
}

/** Short name of a day; 0 is Sunday. 2023-12-31 was one. */
export function weekdayName(day: number, locale: AppLocale): string {
  return new Intl.DateTimeFormat(intlLocale(locale), { weekday: 'short', timeZone: 'UTC' }).format(new Date(Date.UTC(2023, 11, 31 + day)))
}

/** The value of a condition as a person reads it: days and times follow the language like everywhere else. */
export function conditionValue(condition: Condition, locale: AppLocale): string {
  const value = condition.value ?? ''
  if (condition.op === 'weekday_is') return weekdayName(Number(value), locale)
  if (condition.field === 'date') return formatPlainDate(value, locale)
  return condition.field === 'time' ? formatClock(value, locale) : value
}

/** The same condition with another operator. A day of the week and a date are written differently, so the value starts anew. */
export function withOperator(condition: Condition, op: string): Condition {
  const [before, after] = [condition.op === 'weekday_is', op === 'weekday_is']
  return { ...condition, op, value: before === after ? condition.value : after ? '1' : '' }
}

/** A new condition for a field, with its first operator and a sensible starting value. */
export function newCondition(field: ConditionField): Condition {
  return { field, op: OPERATORS[field][0], value: field === 'media_available' ? 'true' : '' }
}
