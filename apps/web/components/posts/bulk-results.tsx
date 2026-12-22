'use client'

import { toast } from 'sonner'

import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import type { BulkResult } from '@/lib/api/bulk'
import { codeText } from '@/lib/i18n/server-text'

/** Says how a bulk action went; the posts it could not handle are listed with the reason, in a dialog. */
export function useBulkOutcome() {
  const { t, dict } = useI18n()
  return (results: BulkResult[], failed: (rows: BulkResult[]) => void) => {
    const done = results.filter((result) => result.ok).length
    const rest = results.filter((result) => !result.ok)
    if (done > 0) toast.success(t(dict.bulk.done, { count: done }))
    if (rest.length > 0) failed(rest)
  }
}

export function BulkFailures({ rows, label, onClose }: { rows: BulkResult[]; label: (postId: string) => string; onClose: () => void }) {
  const { t, dict } = useI18n()
  return (
    <Dialog open={rows.length > 0} onOpenChange={(open) => (open ? undefined : onClose())}>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t(dict.bulk.failedTitle, { count: rows.length })}</DialogTitle>
          <DialogDescription>{dict.bulk.failedBody}</DialogDescription>
        </DialogHeader>
        <ul className="divide-y divide-border rounded-md border border-border text-sm">
          {rows.map((row) => (
            <li key={row.post_id} className="space-y-0.5 px-3 py-2">
              <p dir="auto" className="truncate font-medium">{label(row.post_id)}</p>
              <p className="text-xs text-destructive">{codeText(dict.errors.codes, row.code, row.params, dict) ?? row.code}</p>
            </li>
          ))}
        </ul>
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose}>
            {dict.common.close}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
