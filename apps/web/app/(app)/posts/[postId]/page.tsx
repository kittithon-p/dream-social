import type { Metadata } from 'next'

import { PostPage } from '@/components/posts/post-page'

export const metadata: Metadata = { title: 'Post' }

export default function Page() {
  return <PostPage />
}
