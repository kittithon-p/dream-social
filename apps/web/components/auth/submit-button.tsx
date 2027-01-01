
import { Waiting } from '@/components/common/waiting'
import { Button } from '@/components/ui/button'

export function SubmitButton({ pending, children, pendingLabel, className }: { pending: boolean; children: React.ReactNode; pendingLabel: string; className?: string }) {
  return (
    <Button type="submit" size="lg" className={className ?? 'w-full'} disabled={pending} aria-busy={pending}>
      <Waiting pending={pending} label={pendingLabel}>{children}</Waiting>
    </Button>
  )
}
