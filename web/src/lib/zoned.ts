// Wall-clock <-> instant conversion in an arbitrary IANA time zone.

const partFmts = new Map<string, Intl.DateTimeFormat>();

function parts(t: number, tz: string) {
  let f = partFmts.get(tz);
  if (!f) {
    f = new Intl.DateTimeFormat('en-US', {
      timeZone: tz, hourCycle: 'h23', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit',
    });
    partFmts.set(tz, f);
  }
  const p: Record<string, number> = {};
  for (const x of f.formatToParts(new Date(t))) if (x.type !== 'literal') p[x.type] = Number(x.value);
  return p;
}

/** Offset of tz from UTC at instant t, in ms. */
function offset(t: number, tz: string): number {
  const p = parts(t, tz);
  const asUTC = Date.UTC(p.year, p.month - 1, p.day, p.hour % 24, p.minute, p.second);
  return asUTC - Math.floor(t / 1000) * 1000;
}

/** The instant when the wall clock in tz reads date (YYYY-MM-DD) and time (HH:MM). */
export function zonedToInstant(date: string, time: string, tz: string): Date {
  const [y, mo, d] = date.split('-').map(Number);
  const [h, mi] = time.split(':').map(Number);
  const guess = Date.UTC(y, mo - 1, d, h, mi);
  let t = guess - offset(guess, tz);
  // Second pass settles DST boundaries.
  t = guess - offset(t, tz);
  return new Date(t);
}

/** The wall-clock date and time of an instant in tz. */
export function instantToZoned(iso: string | Date, tz: string): { date: string; time: string } {
  const p = parts(typeof iso === 'string' ? Date.parse(iso) : iso.getTime(), tz);
  const pad = (n: number) => String(n).padStart(2, '0');
  return { date: `${p.year}-${pad(p.month)}-${pad(p.day)}`, time: `${pad(p.hour % 24)}:${pad(p.minute)}` };
}

export function mlToOz(ml: number): string {
  const oz = ml / 29.5735;
  return (Math.round(oz * 10) / 10).toString().replace(/\.0$/, '');
}

/** "3.50" / "$3.50" -> 350; blank -> null; junk -> undefined. */
export function parseMoney(s: string): number | null | undefined {
  const t = s.replace(/[$,\s]/g, '');
  if (t === '') return null;
  if (!/^\d+(\.\d{0,2})?$/.test(t)) return undefined;
  return Math.round(parseFloat(t) * 100);
}

export function formatMoney(cents: number | null | undefined): string {
  return cents == null ? '' : (cents / 100).toFixed(2);
}
