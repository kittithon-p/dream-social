'use client'

import { useRouter } from 'next/navigation'
import { useEffect, useState } from 'react'

import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { useI18n } from '@/components/providers/i18n-provider'
import { leave, losesInput, setAsker } from '@/lib/unsaved'

/** The parts of the Navigation API used here; browsers without it go back without a question. */
interface NavigateEvent extends Event {
  navigationType: string
  destination: { url: string; key: string }
}
interface NavigationApi extends EventTarget {
  traverseTo(key: string): { finished: Promise<unknown> }
}

/** The address a plain click on a link opens in this tab, or null when the click is about something else. */
function linkTarget(event: MouseEvent): { url: URL; link: HTMLAnchorElement } | null {
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return null
  const link = event.target instanceof Element ? event.target.closest<HTMLAnchorElement>('a[href]') : null
  if (!link || (link.target && link.target !== '_self') || link.hasAttribute('download')) return null
  const url = new URL(link.href)
  return url.origin === window.location.origin ? { url, link } : null
}

/** Asks before typed text is lost by a link, the back button, another workspace, signing out or closing the tab. */
export function UnsavedGuard() {
  const { dict } = useI18n()
  const router = useRouter()
  const [step, setStep] = useState<{ go: () => void } | null>(null)

  useEffect(() => {
    const onUnload = (event: BeforeUnloadEvent) => {
      if (losesInput(null, window.location)) event.preventDefault()
    }
    const onClick = (event: MouseEvent) => {
      const target = linkTarget(event)
      if (!target || !losesInput(target.url, window.location)) return
      // The link does nothing yet, and neither does what its page does on the click, such as choosing a brand.
      event.preventDefault()
      event.stopPropagation()
      // A menu closes by itself only when its link was followed.
      if (target.link.closest('[role="menu"]')) document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      const { url, link } = target
      setStep({ go: () => leave(() => (link.isConnected ? link.click() : router.push(`${url.pathname}${url.search}${url.hash}`))) })
    }
    const navigation = (window as unknown as { navigation?: NavigationApi }).navigation
    const onNavigate = (event: Event) => {
      const { navigationType, destination, cancelable } = event as NavigateEvent
      if (navigationType !== 'traverse' || !cancelable || !losesInput(new URL(destination.url), window.location)) return
      event.preventDefault()
      setStep({ go: () => leave(() => void navigation?.traverseTo(destination.key).finished.catch(() => undefined)) })
    }
    const removeAsker = setAsker((go) => setStep({ go }))
    window.addEventListener('beforeunload', onUnload)
    window.addEventListener('click', onClick, true)
    navigation?.addEventListener('navigate', onNavigate)
    return () => {
      removeAsker()
      window.removeEventListener('beforeunload', onUnload)
      window.removeEventListener('click', onClick, true)
      navigation?.removeEventListener('navigate', onNavigate)
    }
  }, [router])

  return (
    <ConfirmDialog
      open={step !== null}
      onOpenChange={(open) => (open ? undefined : setStep(null))}
      title={dict.unsaved.title}
      description={dict.unsaved.body}
      confirmLabel={dict.unsaved.leave}
      onConfirm={() => {
        setStep(null)
        step?.go()
      }}
    />
  )
}
