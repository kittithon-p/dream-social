'use client'

import { useMemo } from 'react'

import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { listTimeZones } from '@/lib/datetime'

/** Native select of IANA time zones (native keeps keyboard + screen reader behaviour solid). */
export function TimezoneSelect({ value, ...props }: Omit<React.ComponentProps<typeof NativeSelect>, 'children'> & { value: string }) {
  const zones = useMemo(() => {
    const list = listTimeZones()
    return value && !list.includes(value) ? [value, ...list] : list
  }, [value])
  return (
    <NativeSelect value={value} className="w-full" {...props}>
      {zones.map((zone) => (
        <NativeSelectOption key={zone} value={zone}>
          {zone.replace(/_/g, ' ')}
        </NativeSelectOption>
      ))}
    </NativeSelect>
  )
}
