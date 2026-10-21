export function NetworkSkeleton({ label, rows = 3 }: { label: string; rows?: number }) {
  return (
    <div role="status" aria-busy="true" className="divide-y">
      <span className="sr-only">{label}</span>
      {Array.from({ length: rows }, (_,index) => (
        <div key={index} aria-hidden="true" className="flex flex-wrap items-center justify-between gap-4 px-6 py-4">
          <div className="min-w-0 flex-1 space-y-2.5">
            <div className={`fp-skeleton h-3.5 rounded ${index % 2 ? 'w-28' : 'w-36'} max-w-full`} />
            <div className="fp-skeleton h-2.5 w-24 max-w-full rounded" />
          </div>
          <div className="flex items-center gap-3">
            <div className="fp-skeleton h-3 w-20 rounded" />
            <div className="fp-skeleton h-6 w-6 rounded" />
            <div className="fp-skeleton hidden h-6 w-6 rounded sm:block" />
          </div>
        </div>
      ))}
    </div>
  )
}
