'use client'

import { useMemo, useSyncExternalStore } from 'react'

import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { listTimeZones } from '@/lib/datetime'

const subscribeNothing = () => () => {}

/** Native select of IANA time zones (native keeps keyboard + screen reader behaviour solid). */
export function TimezoneSelect({ value, ...props }: Omit<React.ComponentProps<typeof NativeSelect>, 'children'> & { value: string }) {
  // The server and each browser know the zones by slightly different lists and old names. Only the chosen one shows
  // while the select is closed, so the page is drawn with that one and the list follows when the browser has it.
  const takenOver = useSyncExternalStore(subscribeNothing, () => true, () => false)
  const zones = useMemo(() => {
    if (!takenOver) return value ? [value] : []
    const list = listTimeZones()
    return value && !list.includes(value) ? [value, ...list] : list
  }, [takenOver, value])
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
