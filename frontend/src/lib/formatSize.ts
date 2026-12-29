/** Decimal units, as Finder counts them: whole bytes and KB, one decimal from 1 MB. */
export function formatSize(n: number): string {
  if (n < 1000) return n === 1 ? '1 byte' : `${n} bytes`
  // The bounds are where rounding reaches the next unit.
  if (n < 999_500) return `${Math.round(n / 1000)} KB`
  if (n < 999_950_000) return `${(n / 1_000_000).toFixed(1)} MB`
  return `${(n / 1_000_000_000).toFixed(1)} GB`
}
