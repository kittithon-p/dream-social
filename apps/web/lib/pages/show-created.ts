import { showAddress } from '@/lib/address'
import { leavingNow } from '@/lib/unsaved'

/**
 * A new post got its id with its first save: the composer takes it over and the address names it, so that a reload opens
 * the draft. Nothing of that once the person has agreed to leave (their link would be lost to the change of the address,
 * and a link to a blank composer would show this draft), or when the composer is already gone.
 */
export function showCreatedPost(postId: string, { adopt, gone }: { adopt: (postId: string) => void; gone: boolean }): void {
  if (leavingNow()) return
  adopt(postId)
  if (!gone) showAddress(`/posts/new?post=${postId}`)
}
