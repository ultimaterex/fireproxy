// Anchor the server's sampled lease duration to before the request began.
// Subtracting the whole request duration is conservative about transit time.
// Cache eviction or a source change can invalidate the snapshot sooner.
export function snapshotLeaseDeadline(expiresInMs: number | undefined, requestStarted: number): number | null {
  if (expiresInMs === undefined) return null
  if (!Number.isSafeInteger(expiresInMs) || expiresInMs < 0 || expiresInMs > 600_000 || !Number.isFinite(requestStarted) || requestStarted < 0) return null
  return requestStarted + expiresInMs
}
