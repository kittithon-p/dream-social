'use client'

import { useI18n } from '@/components/providers/i18n-provider'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { ALL_BRANDS } from '@/lib/stores/workspace-store'

import { useApp } from './app-context'

/** Global brand filter (persisted). Shows active brands only; hidden without brands.read. */
export function BrandFilter() {
  const { dict } = useI18n()
  const { brands, brandSelection, setBrand, can, selectedBrand, brandsQuery } = useApp()
  if (!can('brands.read')) return null
  const active = brands.filter((brand) => brand.status === 'active')
  return (
    <div className="flex min-w-0 items-center gap-2">
      <label htmlFor="brand-filter" className="hidden text-sm text-muted-foreground sm:block">
        {dict.shell.brandFilter}
      </label>
      {/* Gives way on a narrow phone, so that the bell and the menus beside it stay free. */}
      <div className="relative flex w-44 min-w-0 items-center *:data-[slot=native-select-wrapper]:w-full sm:w-56">
        <span
          className="pointer-events-none absolute start-3 z-10 size-2.5 rounded-full ring-1 ring-black/10"
          style={{ backgroundColor: selectedBrand?.color ?? 'transparent' }}
          aria-hidden
        />
        <NativeSelect
          id="brand-filter"
          aria-label={dict.shell.brandFilterLabel}
          value={brandSelection}
          disabled={brandsQuery.isPending}
          onChange={(event) => setBrand(event.target.value)}
          className={selectedBrand ? 'truncate ps-8' : 'truncate'}
        >
          <NativeSelectOption value={ALL_BRANDS}>{dict.common.allBrands}</NativeSelectOption>
          {active.map((brand) => (
            <NativeSelectOption key={brand.id} value={brand.id}>
              {brand.name}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </div>
    </div>
  )
}
