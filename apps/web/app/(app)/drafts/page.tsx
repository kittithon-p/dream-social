import type { Metadata } from 'next'

import { navTitle } from '@/lib/server-locale'
import { PostListView } from '@/components/posts/post-list-view'

export function generateMetadata(): Promise<Metadata> {
  return navTitle('drafts')
}

export default function Page() {
  return <PostListView variant="drafts" />
}
