import type { Metadata } from 'next'

import { pageTitle } from '@/lib/server-locale'
import { PostPage } from '@/components/posts/post-page'
import { Prefetched } from '@/components/app/prefetched'
import { postPageQueries } from '@/lib/server/pages'

export function generateMetadata(): Promise<Metadata> {
  return pageTitle('post')
}

export default async function Page({ params }: PageProps<'/posts/[postId]'>) {
  const { postId } = await params
  return (
    <Prefetched queries={(scope) => postPageQueries(scope, postId)}>
      <PostPage />
    </Prefetched>
  )
}
