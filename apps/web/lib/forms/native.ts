import { format, type Dictionary } from '@/lib/i18n'

export interface InvalidField {
  type: string
  min?: string
  max?: string
  validity: Pick<ValidityState, 'valueMissing' | 'typeMismatch' | 'badInput' | 'rangeUnderflow' | 'rangeOverflow' | 'stepMismatch'>
}

/** Our own words for what the browser found wrong with a field; its own are in the browser's language. */
export function invalidMessage(field: InvalidField, dict: Dictionary): string {
  const copy = dict.validation
  const { validity, type } = field
  if (validity.badInput) return type === 'number' ? copy.number : copy.invalid
  if (validity.valueMissing) return copy.required
  if (validity.typeMismatch) return type === 'email' ? copy.email : type === 'url' ? copy.url : copy.invalid
  if (validity.rangeUnderflow && field.min) return format(copy.min, { min: field.min })
  if (validity.rangeOverflow && field.max) return format(copy.max, { max: field.max })
  if (validity.stepMismatch && type === 'number') return copy.integer
  return copy.invalid
}
