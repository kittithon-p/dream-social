import { Skeleton } from '@/components/ui/skeleton'

export function AuthFallback() {
  return (
    <div role="status" aria-busy="true" className="space-y-4">
      <span className="sr-only">กำลังโหลด…</span>
      <Skeleton className="h-8 w-2/3" />
      <Skeleton className="h-4 w-full" />
      <Skeleton className="mt-6 h-10 w-full" />
      <Skeleton className="h-10 w-full" />
      <Skeleton className="h-10 w-full" />
    </div>
  )
}
