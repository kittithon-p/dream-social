import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { PerWorkspace } from '@/components/app/per-workspace'
import { MediaLibrary } from '@/components/media/media-library'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('media')
}

export default function Page() {
  return (
    <PerWorkspace>
      <MediaLibrary />
    </PerWorkspace>
  )
}
