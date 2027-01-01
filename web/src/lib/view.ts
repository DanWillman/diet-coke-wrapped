// Combines the last server view with writes still in the outbox, so the UI
// shows every entry the moment it is logged, online or not.
import type { Bootstrap, Counts, Entry, EntryInput, OutboxItem } from './types';
import { localDate } from './time';

export function entryFromInput(id: string, b: EntryInput, prev?: Entry): Entry {
  return {
    id,
    consumed_at: b.consumed_at,
    timezone: b.timezone,
    time_known: b.time_known ?? true,
    vessel_id: b.vessel_id,
    variety_id: b.variety_id,
    location_id: b.location_id,
    preset_id: b.preset_id ?? null,
    place: b.place ?? null,
    occasion_id: b.occasion_id ?? null,
    rating: b.rating ?? null,
    note: b.note ?? null,
    volume_ml: b.volume_ml,
    cost_cents: b.cost_cents ?? null,
    is_refill: b.is_refill ?? false,
    rev: b.rev,
    local_date: localDate(b.consumed_at, b.timezone),
    local_minute: null,
    caffeine_mg: prev?.caffeine_mg ?? 0,
    created_at: prev?.created_at ?? b.consumed_at,
    updated_at: b.consumed_at,
    pending: true,
  };
}

export function mergeEntries(server: Entry[], queue: OutboxItem[]): Entry[] {
  const byId = new Map(server.map((e) => [e.id, e]));
  for (const item of queue) {
    if (item.kind === 'put') byId.set(item.id, entryFromInput(item.id, item.body, byId.get(item.id)));
    else byId.delete(item.id);
  }
  return [...byId.values()].sort((a, b) => (a.consumed_at < b.consumed_at ? 1 : a.consumed_at > b.consumed_at ? -1 : a.id < b.id ? -1 : 1));
}

/** Headline counts adjusted for unsynced writes. */
export function headline(boot: Bootstrap | null, merged: Entry[], today: string): Counts {
  const year = today.slice(0, 4);
  const localToday = merged.filter((e) => e.local_date === today).length;
  if (!boot) return { today: localToday, year: merged.filter((e) => e.local_date.startsWith(year)).length, streak: localToday ? 1 : 0 };
  const inYear = (es: Entry[]) => es.filter((e) => e.local_date.startsWith(year)).length;
  const serverToday = boot.today === today ? boot.counts.today : boot.recent.filter((e) => e.local_date === today).length;
  let streak = boot.today === today ? boot.counts.streak : 0;
  if (serverToday === 0 && localToday > 0) streak += 1;
  if (serverToday > 0 && localToday === 0) streak = Math.max(0, streak - 1);
  return {
    today: localToday,
    year: Math.max(0, (boot.today.slice(0, 4) === year ? boot.counts.year : 0) + inYear(merged) - inYear(boot.recent)),
    streak,
  };
}
