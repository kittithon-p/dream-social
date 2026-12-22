import type { Metadata } from 'next'

import { PostListView } from '@/components/posts/post-list-view'

export const metadata: Metadata = { title: 'Published' }

export default function Page() {
  return <PostListView variant="published" />
}
