import { navigationStarted } from '@/lib/navigation-pending'

export function onRouterTransitionStart(url: string, type: 'push' | 'replace' | 'traverse'): void {
  navigationStarted(url, type)
}
