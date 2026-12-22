import type { Metadata } from 'next'

import { PostListView } from '@/components/posts/post-list-view'

export const metadata: Metadata = { title: 'Drafts' }

export default function Page() {
  return <PostListView variant="drafts" />
}
