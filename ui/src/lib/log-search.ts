// Anonymous searches operate on displayed text, including the source label.
// Ordinary searches follow the server's line-only query semantics.
function foldAscii(text: string): string {
  return text.replace(/[A-Z]/g, (letter) => letter.toLowerCase())
}

const rangeSeconds = { '6h': 6 * 3600, '24h': 24 * 3600, '7d': 7 * 24 * 3600 } as const

// serverTime is the latest received server observation, not browser wall time.
export function withinLogRange(ts: number, range: keyof typeof rangeSeconds, serverTime: number): boolean {
  return Number.isFinite(ts) && ts >= serverTime - rangeSeconds[range] && ts <= serverTime
}

export function matchesLiveLogSearch(
  row: { source: string; line: string },
  query: string,
  rewrite?: (line: string) => string,
): boolean {
  const fold = rewrite ? (text: string) => text.toLowerCase() : foldAscii
  const needle = fold(query.trim())
  if (!needle) return true
  const line = rewrite ? rewrite(row.line) : row.line
  return fold(line).includes(needle) || (!!rewrite && fold(row.source).includes(needle))
}
