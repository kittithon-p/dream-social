'use client'

import { Check, Copy } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'

export function CopyButton({ value, label, variant = 'outline', size = 'sm', onCopied }: { value: string; label?: string; variant?: 'outline' | 'secondary' | 'ghost' | 'default'; size?: 'sm' | 'default' | 'icon-sm'; onCopied?: () => void }) {
  const { dict } = useI18n()
  const [copied, setCopied] = useState(false)

  async function copy() {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
      toast.success(dict.common.copied)
      window.setTimeout(() => setCopied(false), 2000)
      onCopied?.()
    } catch {
      toast.error(dict.common.copyFailed)
    }
  }

  const text = label ?? dict.common.copy
  return (
    <Button type="button" variant={variant} size={size} onClick={copy} aria-label={size === 'icon-sm' ? text : undefined}>
      {copied ? <Check aria-hidden /> : <Copy aria-hidden />}
      {size === 'icon-sm' ? null : copied ? dict.common.copied : text}
    </Button>
  )
}
