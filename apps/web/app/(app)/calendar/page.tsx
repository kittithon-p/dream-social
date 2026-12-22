import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { CalendarView } from '@/components/calendar/calendar-view'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('calendar')
}

export default function Page() {
  return <CalendarView />
}
