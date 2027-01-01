import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { PostListView } from '@/components/posts/post-list-view'
import { Prefetched } from '@/components/app/prefetched'
import { postListQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('failed')
}

export default function Page() {
  return (
    <Prefetched queries={(scope) => postListQueries(scope, 'failed')}>
      <PostListView variant="failed" />
    </Prefetched>
  )
}
