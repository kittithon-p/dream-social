'use client'

import { useId, useState } from 'react'

import { useI18n } from '@/components/providers/i18n-provider'
import { invalidMessage } from '@/lib/forms/native'

type Field = HTMLInputElement | HTMLTextAreaElement

/**
 * Keeps the browser's own validation (required, type, range) but says it with the app's words under the field,
 * instead of the browser's bubble, which is in the browser's language. Fields checked by a schema never get here.
 */
export function useFieldError<T extends Field>(props: { onInvalid?: React.FormEventHandler<T>; onInput?: React.FormEventHandler<T>; 'aria-invalid'?: React.AriaAttributes['aria-invalid']; 'aria-describedby'?: string }) {
  const { dict } = useI18n()
  const id = useId()
  const [message, setMessage] = useState<string | null>(null)
  return {
    message,
    id: `${id}-error`,
    attributes: {
      'aria-invalid': message ? true : props['aria-invalid'],
      'aria-describedby': [props['aria-describedby'], message ? `${id}-error` : null].filter(Boolean).join(' ') || undefined,
      onInvalid: (event: React.FormEvent<T>) => {
        props.onInvalid?.(event)
        event.preventDefault()
        const field = event.currentTarget
        setMessage(invalidMessage(field, dict))
        // Without the browser's bubble, the first wrong field has to be given the focus here.
        if (field.form?.querySelector('input:invalid, textarea:invalid, select:invalid') === field) field.focus()
      },
      onInput: (event: React.FormEvent<T>) => {
        props.onInput?.(event)
        if (event.currentTarget.validity.valid) setMessage(null)
      },
    },
  }
}
