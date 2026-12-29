import { cn } from '@/lib/utils'

export function Skeleton({ className }: { className?: string }) {
  return <div aria-hidden="true" className={cn('fp-skeleton rounded', className)} />
}

export function ContentSkeleton({ label, rows = 4, variant = 'rows' }: {
  label: string
  rows?: number
  variant?: 'rows' | 'cards'
}) {
  return (
    <div role="status" aria-busy="true" className={variant === 'cards' ? 'grid gap-4 sm:grid-cols-2' : 'divide-y'}>
      <span className="sr-only">{label}</span>
      {Array.from({ length: rows }, (_, index) => (
        <div key={index} aria-hidden="true" className={cn('min-w-0 space-y-3 px-6 py-5', variant === 'cards' && 'rounded-lg border')}>
          <Skeleton className={cn('h-4 max-w-full', index % 2 ? 'w-36' : 'w-48')} />
          <Skeleton className="h-3 w-3/4 max-w-80" />
          <Skeleton className="h-3 w-1/2 max-w-56" />
        </div>
      ))}
    </div>
  )
}
