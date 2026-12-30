// Numbers typed by the user. Any goes, as long as it is one.

/** The largest unit a length of time is a whole number of. */
export const unitOf = (secs: number) => (secs && secs % 86400 === 0 ? 86400 : secs && secs % 3600 === 0 ? 3600 : secs && secs % 60 === 0 ? 60 : 1);

/** One year: longer waits are the same as never. */
export const MAX_SECS = 366 * 86400;

/** What was typed, times unit, as a whole number; null when it is no number or out of range. "1,5" is 1.5. */
export function readNumber(s: string, unit = 1, min = 0, max = Infinity): number | null {
  const x = s.trim().replace(',', '.');
  if (!/^\d+(\.\d*)?$/.test(x)) return null;
  const v = Math.round(Number(x) * unit);
  return v >= min && v <= Math.min(max, MAX_SECS) ? v : null;
}
