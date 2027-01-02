export interface Size { label: string; ml: number }
export interface Vessel { id: number; name: string; icon: string; sizes: Size[]; default_size: number; sort_order: number; archived: boolean }
export interface Variety { id: number; name: string; color: string; caffeine_mg_per_100ml: number; sort_order: number; archived: boolean }
export interface Option { id: number; name: string; icon: string; sort_order: number; archived: boolean }
export interface Preset {
  id: number; name: string; vessel_id: number; variety_id: number; location_id: number;
  place: string | null; volume_ml: number; cost_cents: number | null; pinned: boolean;
  sort_order: number; archived: boolean; last_used_at: string | null;
}
export interface Options { vessels: Vessel[]; varieties: Variety[]; locations: Option[]; occasions: Option[]; presets: Preset[] }

/** What the phone sends for PUT /api/entries/{id}. */
export interface EntryInput {
  consumed_at: string;
  timezone: string;
  time_known?: boolean;
  vessel_id: number;
  variety_id: number;
  location_id: number;
  preset_id?: number | null;
  place?: string | null;
  occasion_id?: number | null;
  rating?: number | null;
  note?: string | null;
  volume_ml: number;
  cost_cents?: number | null;
  is_refill?: boolean;
  rev: number;
}

export interface Entry extends Required<Omit<EntryInput, 'time_known'>> {
  id: string;
  time_known: boolean;
  local_date: string;
  local_minute: number | null;
  caffeine_mg: number;
  created_at: string;
  updated_at: string;
  deleted_at?: string | null;
  /** Client-only: true while the entry is waiting in the outbox. */
  pending?: boolean;
}

export interface Counts { today: number; year: number; streak: number }

export interface Place { name: string; count: number; location_id: number }

export interface Bootstrap {
  version: string;
  places: Place[];
  today: string;
  tracking_start: string;
  options: Options;
  recent: Entry[];
  counts: Counts;
}

export type OutboxItem =
  | { seq?: number; kind: 'put'; id: string; body: EntryInput; error?: string }
  | { seq?: number; kind: 'delete'; id: string; rev: number; error?: string };
