// Shared chart helpers. The ramp is one hue (brand red), dark → light, validated
// for the app's dark surface with the dataviz validator (ordinal mode: monotone
// lightness, visible steps, lowest step ≥ 2:1 against the surface).
export const RAMP = ['#80303c', '#a8283a', '#cc2239', '#ee4058', '#ff8a9a'];
export const EMPTY = 'var(--panel)';
export const BAR = '#e0203a';

/** Which ramp step a count falls in, given the max; -1 for zero. */
export function step(count: number, max: number): number {
  if (count <= 0 || max <= 0) return -1;
  if (max <= RAMP.length) return Math.min(RAMP.length - 1, count - 1); // small counts: one step per drink
  return Math.min(RAMP.length - 1, Math.floor(((count - 1) / max) * RAMP.length));
}

export function fill(count: number, max: number): string {
  const s = step(count, max);
  return s < 0 ? EMPTY : RAMP[s];
}

export const WEEKDAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
export const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

export function hourLabel(h: number): string {
  const ampm = h < 12 ? 'AM' : 'PM';
  return `${h % 12 === 0 ? 12 : h % 12} ${ampm}`;
}

export function oz(ml: number): number {
  return Math.round(ml / 29.5735);
}

/** Days in a month grid (Sunday first), with leading blanks as null. */
export function monthGrid(year: number, month: number): (string | null)[] {
  const first = new Date(Date.UTC(year, month, 1));
  const days = new Date(Date.UTC(year, month + 1, 0)).getUTCDate();
  const cells: (string | null)[] = Array(first.getUTCDay()).fill(null);
  for (let d = 1; d <= days; d++) cells.push(`${year}-${String(month + 1).padStart(2, '0')}-${String(d).padStart(2, '0')}`);
  return cells;
}

/** Text color that stays readable on a ramp cell. */
export function ink(count: number, max: number): string {
  return step(count, max) >= 3 ? '#111' : 'var(--text)';
}
