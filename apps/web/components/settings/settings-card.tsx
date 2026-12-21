import { cn } from '@/lib/utils'

export function SettingsCard({ id, title, description, children, className, aside }: { id: string; title: string; description?: string; children: React.ReactNode; className?: string; aside?: React.ReactNode }) {
  return (
    <section aria-labelledby={id} className={cn('rounded-lg border border-border bg-card', className)}>
      <div className="flex flex-col gap-2 border-b border-border px-5 py-4 sm:flex-row sm:items-start sm:justify-between">
        <div className="space-y-1">
          <h2 id={id} className="font-semibold">
            {title}
          </h2>
          {description ? <p className="text-sm text-muted-foreground">{description}</p> : null}
        </div>
        {aside}
      </div>
      <div className="px-5 py-5">{children}</div>
    </section>
  )
}
