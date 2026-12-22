import type { Metadata } from 'next'

import { pageTitle } from '@/lib/server-locale'
import { PostPage } from '@/components/posts/post-page'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('post')
}

export default function Page() {
  return <PostPage />
}
