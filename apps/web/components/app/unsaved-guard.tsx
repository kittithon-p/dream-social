'use client'

import { useRouter } from 'next/navigation'
import { useEffect, useState } from 'react'

import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { useI18n } from '@/components/providers/i18n-provider'
import { depart, leave, lossOnLeaving, setAsker, type Loss } from '@/lib/unsaved'

import { askAgainOnArrival } from './use-workspace-switch'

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
  return { url: new URL(link.href), link }
}

/** Whether opening the address takes the present page away: not for another tab of a page or a place on it, and not for a mail program. */
function opensAnotherPage(url: URL): boolean {
  return (url.protocol === 'http:' || url.protocol === 'https:') && (url.origin !== window.location.origin || url.pathname !== window.location.pathname)
}

/** Asks before typed text or recovery codes are lost by a link, the back button, another workspace, signing out or closing the tab. */
export function UnsavedGuard() {
  const { dict } = useI18n()
  const router = useRouter()
  const [step, setStep] = useState<{ go: () => void; loss: Loss } | null>(null)
  // The words stay while the dialog closes.
  const [loss, setLoss] = useState<Loss>(null)
  if (step && step.loss !== loss) setLoss(step.loss)

  useEffect(() => {
    const ask = (loss: Loss, go: () => void) => {
      askAgainOnArrival()
      setStep({ loss, go })
    }
    const onUnload = (event: BeforeUnloadEvent) => {
      if (lossOnLeaving(null, window.location)) event.preventDefault()
    }
    const onClick = (event: MouseEvent) => {
      const target = linkTarget(event)
      if (!target) return
      const { url, link } = target
      // Of another site the browser asks by itself, when the page goes.
      const loss = url.origin === window.location.origin ? lossOnLeaving(url, window.location) : null
      if (!loss) {
        if (opensAnotherPage(url)) depart()
        return
      }
      // The link does nothing yet, and neither does what its page does on the click, such as choosing a brand.
      event.preventDefault()
      event.stopPropagation()
      // A menu closes by itself only when its link was followed.
      if (link.closest('[role="menu"]')) document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      ask(loss, () => leave(() => (link.isConnected ? link.click() : router.push(`${url.pathname}${url.search}${url.hash}`))))
    }
    const navigation = (window as unknown as { navigation?: NavigationApi }).navigation
    const onNavigate = (event: Event) => {
      const { navigationType, destination, cancelable } = event as NavigateEvent
      if (navigationType !== 'traverse') return
      const url = new URL(destination.url)
      const loss = cancelable ? lossOnLeaving(url, window.location) : null
      if (!loss) {
        if (opensAnotherPage(url)) depart()
        return
      }
      event.preventDefault()
      ask(loss, () => leave(() => void navigation?.traverseTo(destination.key).finished.catch(() => undefined)))
    }
    const removeAsker = setAsker((go, loss, ofSwitch) => {
      if (!ofSwitch) askAgainOnArrival()
      // Another workspace can arrive while a question is open: the answer is for both steps.
      setStep((open) => (open ? { loss: open.loss === 'codes' ? 'codes' : loss, go: () => [open.go, go].forEach((each) => each()) } : { go, loss }))
    })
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
      description={loss === 'codes' ? dict.unsaved.codes : dict.unsaved.body}
      confirmLabel={dict.unsaved.leave}
      onConfirm={() => {
        setStep(null)
        step?.go()
      }}
    />
  )
}
