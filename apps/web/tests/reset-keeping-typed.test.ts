import { createFormControl } from 'react-hook-form'
import { describe, expect, it } from 'vitest'

import { resetKeepingTyped } from '@/lib/forms/keep-typed'

type Values = { name: string; locale: string; hours: { from: string }[]; rules?: { limit: number; duplicates: boolean; days: number[] } }
const make = () => {
  const form = createFormControl<Values>({ defaultValues: { name: 'Old', locale: 'en', hours: [{ from: '09:00' }] } })
  // What useForm does on a page; without it the library answers with the default values.
  const mount = () => {
    form.control._state.mount = true
  }
  mount()
  return { form: form as unknown as Parameters<typeof resetKeepingTyped<Values, unknown, Values>>[0], mount }
}

describe('resetKeepingTyped', () => {
  it('takes over the saved values when nothing was typed meanwhile', () => {
    const { form, mount } = make()
    form.setValue('name', ' New ')
    const sent = structuredClone(form.getValues())
    resetKeepingTyped(form, sent, { ...sent, name: 'New' })
    mount()
    expect(form.getValues('name')).toBe('New')
  })
  it('keeps what was typed while the answer was on its way, also in lists', () => {
    const { form, mount } = make()
    form.setValue('name', 'New')
    const sent = structuredClone(form.getValues())
    form.setValue('name', 'Newer')
    form.setValue('hours.0.from', '10:00')
    resetKeepingTyped(form, sent, { ...sent, locale: 'th' })
    mount()
    expect(form.getValues()).toEqual({ name: 'Newer', locale: 'th', hours: [{ from: '10:00' }] })
  })
  it('forgets a typed value that was saved elsewhere too, so that the next change made there shows', () => {
    const { form, mount } = make()
    const known = structuredClone(form.getValues())
    form.setValue('name', 'B', { shouldDirty: true })
    form.setValue('locale', 'th', { shouldDirty: true })
    const second = { ...known, name: 'B' }
    resetKeepingTyped(form, known, second)
    mount()
    expect(form.getValues()).toMatchObject({ name: 'B', locale: 'th' })
    resetKeepingTyped(form, second, { ...known, name: 'C' })
    mount()
    expect(form.getValues()).toMatchObject({ name: 'C', locale: 'th' })
  })
  it('keeps one typed field of a group and takes over what somebody else changed next to it', () => {
    const { form, mount } = make()
    form.setValue('rules', { limit: 5, duplicates: false, days: [1, 2] })
    const sent = structuredClone(form.getValues())
    form.setValue('rules.limit', 8)
    resetKeepingTyped(form, sent, { ...sent, rules: { limit: 5, duplicates: true, days: [3] } })
    mount()
    expect(form.getValues('rules')).toEqual({ limit: 8, duplicates: true, days: [3] })
  })
})
