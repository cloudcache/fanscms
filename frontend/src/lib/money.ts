// Money helpers. The API now represents all fiat amounts as INTEGER minor units
// (cents/分) — e.g. 1999 means ¥19.99. Ling is a separate integer unit and is NOT
// converted here. Always render money through these helpers; never display raw cents.

/** centsToYuan converts integer minor units to a major-unit number (1999 → 19.99). */
export function centsToYuan(cents: number | null | undefined): number {
  if (cents == null) return 0;
  return cents / 100;
}

/** yuanToCents converts a user-entered major-unit value to integer minor units
 * (19.99 → 1999). Accepts a number or numeric string; rounds to the nearest cent. */
export function yuanToCents(yuan: number | string | null | undefined): number {
  if (yuan == null || yuan === '') return 0;
  const n = typeof yuan === 'string' ? parseFloat(yuan) : yuan;
  if (!isFinite(n)) return 0;
  return Math.round(n * 100);
}

/** formatMoney renders minor units as a fixed 2-dp string, optionally with a currency. */
export function formatMoney(cents: number | null | undefined, currency?: string): string {
  const s = centsToYuan(cents).toFixed(2);
  return currency ? `${s} ${currency}` : s;
}
