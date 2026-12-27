'use client'

import { useI18n } from '@/components/providers/i18n-provider'
import { Checkbox } from '@/components/ui/checkbox'
import type { Brand } from '@/lib/api/schemas'

/** “All brands” radio + per-brand checkboxes. Used by invitations, member brand access and API keys. */
export function BrandAccessPicker({
  name,
  brands,
  allBrands,
  brandIds,
  onChange,
  allLabel,
  selectedLabel,
  legend,
  error,
  disabled,
}: {
  name: string
  brands: Brand[]
  allBrands: boolean
  brandIds: string[]
  onChange: (next: { allBrands: boolean; brandIds: string[] }) => void
  allLabel: string
  selectedLabel: string
  legend: string
  error?: string
  disabled?: boolean
}) {
  const { dict } = useI18n()
  const errorId = error ? `${name}-error` : undefined
  return (
    <fieldset className="grid gap-2" disabled={disabled} aria-describedby={errorId} data-invalid={error ? true : undefined}>
      <legend className="mb-1 text-sm font-medium">{legend}</legend>
      <label className="flex min-h-8 items-center gap-2 text-sm">
        <input type="radio" name={name} className="size-4 accent-[var(--primary)]" checked={allBrands} onChange={() => onChange({ allBrands: true, brandIds })} />
        {allLabel}
      </label>
      <label className="flex min-h-8 items-center gap-2 text-sm">
        <input type="radio" name={name} className="size-4 accent-[var(--primary)]" checked={!allBrands} onChange={() => onChange({ allBrands: false, brandIds })} />
        {selectedLabel}
      </label>
      {!allBrands ? (
        brands.length === 0 ? (
          <p className="ms-6 text-sm text-muted-foreground">{dict.team.invitations.noBrands}</p>
        ) : (
          <ul className="ms-6 grid gap-1.5 rounded-md border border-border p-3 sm:grid-cols-2">
            {brands.map((brand) => {
              const id = `${name}-${brand.id}`
              const checked = brandIds.includes(brand.id)
              return (
                <li key={brand.id} className="flex items-center gap-2">
                  <Checkbox
                    id={id}
                    checked={checked}
                    onCheckedChange={(value) =>
                      onChange({ allBrands: false, brandIds: value === true ? [...brandIds, brand.id] : brandIds.filter((item) => item !== brand.id) })
                    }
                  />
                  <label htmlFor={id} className="flex min-w-0 items-center gap-2 text-sm">
                    <span className="size-2.5 shrink-0 rounded-full" style={{ backgroundColor: brand.color }} aria-hidden />
                    <span dir="auto" className="truncate">{brand.name}</span>
                  </label>
                </li>
              )
            })}
          </ul>
        )
      ) : null}
      {error ? (
        <p id={errorId} className="text-sm text-destructive">
          {error}
        </p>
      ) : null}
    </fieldset>
  )
}

/** Compact label for a brand scope list. `brandIds === null` (API keys) also means all brands. */
export function brandScopeLabel(allBrands: boolean, brandIds: readonly string[] | null, brands: Brand[], allLabel: string): string {
  if (allBrands || brandIds === null) return allLabel
  const names = brandIds.map((id) => brands.find((brand) => brand.id === id)?.name).filter((name): name is string => Boolean(name))
  if (names.length === 0) return '—'
  return names.join(', ')
}
