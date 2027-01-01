'use client'

import { useId, useMemo, useState } from 'react'

import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { listTimeZones } from '@/lib/datetime'

/** The zones the server drew into this select, when the page is being taken over. */
function drawnZones(id: string): string[] | null {
  if (typeof document === 'undefined') return null
  const drawn = Array.from(document.querySelectorAll<HTMLSelectElement>('select[data-zones]')).find((select) => select.dataset.zones === id)
  return drawn ? Array.from(drawn.options, (option) => option.value) : null
}

/** Native select of IANA time zones (native keeps keyboard + screen reader behaviour solid). */
export function TimezoneSelect({ value, ...props }: Omit<React.ComponentProps<typeof NativeSelect>, 'children'> & { value: string }) {
  // The server and each browser know the zones by slightly different lists and old names (Asmera, Asmara). The
  // browser keeps the list it was drawn with: its width is the longest name, so a second list would move the page.
  const id = useId()
  const [drawn] = useState(() => drawnZones(id))
  const zones = useMemo(() => {
    const list = drawn ?? listTimeZones()
    return value && !list.includes(value) ? [value, ...list] : list
  }, [drawn, value])
  return (
    <NativeSelect value={value} className="w-full" data-zones={id} {...props}>
      {zones.map((zone) => (
        <NativeSelectOption key={zone} value={zone}>
          {zone.replace(/_/g, ' ')}
        </NativeSelectOption>
      ))}
    </NativeSelect>
  )
}
