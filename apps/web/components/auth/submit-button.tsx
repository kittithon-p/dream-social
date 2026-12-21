import { Loader2 } from 'lucide-react'

import { Button } from '@/components/ui/button'

export function SubmitButton({ pending, children, pendingLabel, className }: { pending: boolean; children: React.ReactNode; pendingLabel: string; className?: string }) {
  return (
    <Button type="submit" size="lg" className={className ?? 'w-full'} disabled={pending} aria-busy={pending}>
      {pending ? <Loader2 className="animate-spin" aria-hidden /> : null}
      {pending ? pendingLabel : children}
    </Button>
  )
}
