import { Waiting } from '@/components/common/waiting'
import { Button } from '@/components/ui/button'
import { useTakenOver } from '@/lib/hooks/use-taken-over'
import { cn } from '@/lib/utils'

/**
 * The button of the pages before the sign-in. These pages can be typed on as soon as they are drawn, but until React
 * has taken them over the browser would send the form by itself: the page is loaded again and what was typed, the
 * password too, ends up in its address. A form whose button is off sends nothing, neither by a click nor by Enter,
 * and what was typed stays. Forms with a secret are method="post" besides, for programs that send without the button.
 */
export function SubmitButton({ pending, children, pendingLabel, className }: { pending: boolean; children: React.ReactNode; pendingLabel: string; className?: string }) {
  const takenOver = useTakenOver()
  return (
    <Button type="submit" size="lg" className={cn(className ?? 'w-full', !takenOver && 'disabled:opacity-100')} disabled={pending || !takenOver} aria-busy={pending}>
      <Waiting pending={pending} label={pendingLabel}>{children}</Waiting>
    </Button>
  )
}
