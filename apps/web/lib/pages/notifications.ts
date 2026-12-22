import { safePath } from '@/lib/safe-path'

/** Notification links are only followed inside the app. */
export function internalPath(value: string | null | undefined): string | null {
  return safePath(value)
}
