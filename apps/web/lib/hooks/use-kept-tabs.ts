import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'

/**
 * Tabs with forms: once opened, a tab stays mounted, so looking at another one does not lose what was typed or codes
 * shown only once. The result gives the props of its TabsContent, which needs `data-[state=inactive]:hidden` as well.
 */
export function useKeptTabs<T extends string>(tab: T): (item: T) => { value: T; forceMount: true | undefined } {
  const [opened, setOpened] = useState<T[]>([tab])
  if (!opened.includes(tab)) setOpened([...opened, tab])
  // Coming back to a mounted tab is like opening it: a change from another device must show.
  const queryClient = useQueryClient()
  useEffect(() => void queryClient.refetchQueries({ type: 'active', stale: true }, { cancelRefetch: false }), [queryClient, tab])
  return (item) => ({ value: item, forceMount: opened.includes(item) || undefined })
}
