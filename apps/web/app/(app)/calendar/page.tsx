import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { CalendarView } from '@/components/calendar/calendar-view'
import { Prefetched } from '@/components/app/prefetched'
import { calendarQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('calendar')
}

export default function Page() {
  return (
    <Prefetched queries={calendarQueries}>
      <CalendarView />
    </Prefetched>
  )
}
