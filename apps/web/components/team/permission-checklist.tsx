'use client'

import { useI18n } from '@/components/providers/i18n-provider'
import { Checkbox } from '@/components/ui/checkbox'
import type { Permission } from '@/lib/api/schemas'
import type { Dictionary } from '@/lib/i18n'
import { groupPermissions } from '@/lib/permissions'
import { cn } from '@/lib/utils'

type CategoryKey = keyof Dictionary['team']['categories']

export function categoryLabel(category: string, dict: Dictionary): string {
  const categories = dict.team.categories
  return category in categories ? categories[category as CategoryKey] : category
}

/**
 * Permission checkboxes grouped by category, with Thai (or English) descriptions from the catalog.
 * `selectable` limits which keys may be toggled; `disabledReason` explains locked rows.
 */
export function PermissionChecklist({
  idPrefix,
  catalog,
  value,
  onChange,
  selectable,
  disabledReason,
  readOnly = false,
}: {
  idPrefix: string
  catalog: Permission[]
  value: readonly string[]
  onChange?: (next: string[]) => void
  selectable?: Set<string>
  disabledReason?: (key: string) => string | undefined
  readOnly?: boolean
}) {
  const { dict, t } = useI18n()
  const selected = new Set(value)
  const groups = groupPermissions(catalog)
  const canToggle = (key: string) => !readOnly && (!selectable || selectable.has(key))

  function toggle(key: string, checked: boolean) {
    if (!onChange) return
    const next = new Set(selected)
    if (checked) next.add(key)
    else next.delete(key)
    onChange(catalog.map((permission) => permission.key).filter((permissionKey) => next.has(permissionKey)))
  }

  function toggleGroup(keys: string[], checked: boolean) {
    if (!onChange) return
    const next = new Set(selected)
    for (const key of keys) {
      if (!canToggle(key)) continue
      if (checked) next.add(key)
      else next.delete(key)
    }
    onChange(catalog.map((permission) => permission.key).filter((permissionKey) => next.has(permissionKey)))
  }

  return (
    <div className="grid gap-4">
      <p className="tabular text-xs text-muted-foreground" aria-live="polite">
        {t(dict.team.roles.selectedCount, { count: value.length, total: catalog.length })}
      </p>
      {groups.map((group) => {
        const toggleable = group.permissions.map((permission) => permission.key).filter(canToggle)
        const allChecked = toggleable.length > 0 && toggleable.every((key) => selected.has(key))
        const someChecked = toggleable.some((key) => selected.has(key))
        const groupId = `${idPrefix}-${group.category}`
        return (
          <fieldset key={group.category} className="rounded-md border border-border">
            <legend className="sr-only">{categoryLabel(group.category, dict)}</legend>
            <div className="flex items-center justify-between gap-3 border-b border-border bg-muted/50 px-4 py-2">
              <span className="text-sm font-medium" aria-hidden>
                {categoryLabel(group.category, dict)}
              </span>
              {!readOnly && toggleable.length > 1 ? (
                <div className="flex items-center gap-2">
                  <Checkbox
                    id={`${groupId}-all`}
                    checked={allChecked ? true : someChecked ? 'indeterminate' : false}
                    onCheckedChange={(checked) => toggleGroup(toggleable, checked === true)}
                  />
                  <label htmlFor={`${groupId}-all`} className="text-xs text-muted-foreground">
                    {dict.team.roles.selectAll}
                  </label>
                </div>
              ) : null}
            </div>
            <ul className="divide-y divide-border">
              {group.permissions.map((permission) => {
                const id = `${idPrefix}-${permission.key}`
                const enabled = canToggle(permission.key)
                const reason = enabled ? undefined : disabledReason?.(permission.key)
                // The database describes permissions in Thai and English only; the dictionary covers every language.
                const description = (dict.permissions as Record<string, string>)[permission.key] ?? permission.description_en
                return (
                  <li key={permission.key} className={cn('flex items-start gap-3 px-4 py-2.5', !enabled && !readOnly && 'opacity-60')}>
                    <Checkbox
                      id={id}
                      className="mt-1"
                      checked={selected.has(permission.key)}
                      disabled={!enabled}
                      onCheckedChange={(checked) => toggle(permission.key, checked === true)}
                      aria-describedby={reason ? `${id}-reason` : undefined}
                    />
                    <label htmlFor={id} className="min-w-0 flex-1">
                      <span className="block text-sm">{description}</span>
                      <code className="font-mono text-xs text-muted-foreground">{permission.key}</code>
                      {reason ? (
                        <span id={`${id}-reason`} className="block text-xs text-muted-foreground">
                          {reason}
                        </span>
                      ) : null}
                    </label>
                  </li>
                )
              })}
            </ul>
          </fieldset>
        )
      })}
    </div>
  )
}
