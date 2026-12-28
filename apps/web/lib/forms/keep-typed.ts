import { useCallback, useEffect, useRef } from 'react'
import type { FieldValues, Path, PathValue, UseFormReturn } from 'react-hook-form'

const isGroup = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null && !Array.isArray(value)

/** The fields typed since `sent`, each by itself: a group is looked into, a list counts as one value. */
function typedFields(now: unknown, sent: unknown, path: string): [string, unknown][] {
  if (isGroup(now) && isGroup(sent)) return Object.keys({ ...sent, ...now }).flatMap((key) => typedFields(now[key], sent[key], path ? `${path}.${key}` : key))
  return JSON.stringify(now) === JSON.stringify(sent) ? [] : [[path, now]]
}

/** After a save or a refresh: the form takes over the saved values, and only what was typed since `sent` stays as a change. */
export function resetKeepingTyped<Values extends FieldValues, Context, Output>(form: UseFormReturn<Values, Context, Output>, sent: Values, saved: Values) {
  const typed = typedFields(form.getValues(), sent, '')
  form.reset(saved)
  for (const [path, value] of typed) form.setValue(path as Path<Values>, value as PathValue<Values, Path<Values>>, { shouldDirty: true })
}

/**
 * Lays a newer saved copy (a save here, a refresh after somebody else's) under the form. Only what still differs from the copy
 * known before counts as typed, so a value that was saved elsewhere too does not cover the next change made there.
 * Answers with what to call after a save made here, with the values that were sent and the ones that came back.
 */
export function useFollowSaved<Values extends FieldValues, Context, Output>(form: UseFormReturn<Values, Context, Output>, saved: Values, readOnly = false) {
  const known = useRef(saved)
  useEffect(() => {
    if (JSON.stringify(known.current) === JSON.stringify(saved)) return
    if (readOnly) form.reset(saved)
    else resetKeepingTyped(form, known.current, saved)
    known.current = saved
  }, [form, saved, readOnly])
  return useCallback(
    (sent: Values, answered: Values) => {
      resetKeepingTyped(form, sent, answered)
      // Known from here on: a field put back to its old value while the save was under way is a change again.
      known.current = answered
    },
    [form],
  )
}
