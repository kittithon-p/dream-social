import { Repeat } from 'lucide-react'

import { PlatformIcon } from '@/components/common/platform-icon'

/**
 * What one calendar event shows. Brand tags, account names and titles are written by people in any script, so
 * each is isolated from the interface direction; the text is cut at the end of the title, whatever its script.
 */
export function EventContent({ provider, timeText, tag, account, label, view, recurring }: { provider: string; timeText: string; tag: string; account: string; label: string; view: string; recurring?: string }) {
  // A month cell has room for about a dozen characters: the title matters more there than the account.
  const month = view.startsWith('dayGrid')
  return (
    <span className={view.startsWith('timeGrid') ? 'ds-ev ds-ev-stack' : view.startsWith('list') ? 'ds-ev ds-ev-list' : 'ds-ev'}>
      {timeText ? <bdi className="ds-ev-time">{timeText}</bdi> : null}
      <span className="ds-ev-line">
        {provider ? <PlatformIcon provider={provider} className="size-3 self-center" /> : null}
        {recurring ? <Repeat role="img" aria-label={recurring} className="size-3 self-center" /> : null}
        {tag ? <bdi className="ds-ev-tag">{tag}</bdi> : null}
        {/* Separate boxes: each is cut at its own end, whichever way it reads. */}
        <span className={month ? 'sr-only' : 'ds-ev-account'} dir="auto">
          {account}
        </span>
        {month ? null : <span aria-hidden>·</span>}
        <span className="ds-ev-title" dir="auto">
          {label}
        </span>
      </span>
    </span>
  )
}
