import type { FieldValues, Path, PathValue, UseFormReturn } from 'react-hook-form'

/** After a save: the form takes over the saved values, and what was typed while the answer was on its way stays as a change. */
export function resetKeepingTyped<Values extends FieldValues, Context, Output>(form: UseFormReturn<Values, Context, Output>, sent: Values, saved: Values) {
  const now = form.getValues()
  form.reset(saved)
  for (const key of Object.keys(saved) as Path<Values>[]) {
    if (JSON.stringify(now[key]) === JSON.stringify(sent[key])) continue
    form.setValue(key, now[key] as PathValue<Values, Path<Values>>, { shouldDirty: true })
  }
}
