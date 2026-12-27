'use client'

import { useApp } from '@/components/app/app-context'
import { Field } from '@/components/common/field'
import { BrandDot } from '@/components/posts/status-badge'
import { useI18n } from '@/components/providers/i18n-provider'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'

/** Whether a connection may go to this brand now: it can be archived, or closed to this person, while a dialog is open. */
export function useBrandOpen(brandId: string): boolean {
  return useApp().brands.some((brand) => brand.id === brandId && brand.status === 'active')
}

/** Which brand a connection goes to: a choice for a new account, only the name when there is nothing to choose. */
export function ConnectBrand({ brandId, onChange, disabled }: { brandId: string; onChange?: (brandId: string) => void; disabled?: boolean }) {
  const { dict } = useI18n()
  const { brands } = useApp()
  const open = useBrandOpen(brandId)
  const active = brands.filter((brand) => brand.status === 'active')
  if (onChange && (active.length > 1 || !open)) {
    return (
      <Field label={dict.platformApps.brandFor}>
        {(control) => (
          <NativeSelect {...control} className="w-full" value={open ? brandId : ''} disabled={disabled} onChange={(event) => onChange(event.target.value)}>
            {open ? null : <NativeSelectOption value="">{dict.mediaPage.chooseBrand}</NativeSelectOption>}
            {active.map((brand) => (
              <NativeSelectOption key={brand.id} value={brand.id}>
                {brand.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
    )
  }
  const brand = brands.find((entry) => entry.id === brandId)
  if (!brand) return null
  return (
    <p className="flex items-center gap-2 text-sm">
      <span className="text-muted-foreground">{dict.socialAccounts.mock.brand}:</span>
      <BrandDot color={brand.color} />
      <bdi className="min-w-0 truncate font-medium">{brand.name}</bdi>
    </p>
  )
}
