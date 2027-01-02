<script lang="ts" module>
  export interface FormInit {
    mode: 'new' | 'edit' | 'adjust';
    id?: string;
    timezone: string;
    consumed_at?: string; // edit: the entry's time
    time_known?: boolean;
    vessel_id: number;
    volume_ml: number;
    variety_id: number;
    location_id: number;
    place: string | null;
    occasion_id: number | null;
    rating: number | null;
    cost_cents: number | null;
    note: string | null;
    is_refill: boolean;
    preset_id: number | null;
    title?: string;
  }
  export interface PresetRequest { name: string; pinned: boolean }
</script>

<script lang="ts">
  import Chips from './Chips.svelte';
  import type { EntryInput, Options, Place, Preset } from '../lib/types';
  import { instantToZoned, mlToOz, parseMoney, formatMoney, zonedToInstant } from '../lib/zoned';
  import { nextRev } from '../lib/time';
  import { untrack } from 'svelte';

  let {
    init,
    options,
    places,
    presets,
    onsave,
    ondelete,
    onclose,
  }: {
    init: FormInit;
    options: Options;
    places: Place[];
    presets: Preset[];
    onsave: (body: EntryInput, preset: PresetRequest | null) => void;
    ondelete?: () => void;
    onclose: () => void;
  } = $props();

  const live = <T extends { archived: boolean; id: number }>(xs: T[], keep: number | null) =>
    xs.filter((x) => !x.archived || x.id === keep);

  // The form copies init once and edits its own state from there (the parent
  // remounts the form for each drink).
  const start0 = untrack(() => $state.snapshot(init)) as FormInit;
  let vesselId = $state(start0.vessel_id);
  let volume = $state(start0.volume_ml);
  let varietyId = $state(start0.variety_id);
  let locationId = $state(start0.location_id);
  let place = $state(start0.place ?? '');
  let occasionId = $state<number | null>(start0.occasion_id);
  let rating = $state<number | null>(start0.rating);
  let cost = $state(formatMoney(start0.cost_cents));
  let note = $state(start0.note ?? '');
  let refill = $state(start0.is_refill);
  let presetId = $state<number | null>(start0.preset_id);
  let more = $state(start0.mode === 'edit' && !!(start0.occasion_id || start0.rating || start0.cost_cents != null || start0.note || start0.is_refill));

  const tz = start0.timezone;
  const start = start0.consumed_at ? instantToZoned(start0.consumed_at, tz) : instantToZoned(new Date(), tz);
  let timeMode = $state<'now' | '15' | '60' | 'pick'>(start0.mode === 'edit' ? 'pick' : 'now');
  let date = $state(start.date);
  let time = $state(start0.time_known === false ? '' : start.time);
  let timeUnknown = $state(start0.time_known === false);

  let savePreset = $state(false);
  let presetName = $state('');
  let pinPreset = $state(true);
  let error = $state('');

  const vessel = $derived(options.vessels.find((v) => v.id === vesselId));
  const sizeItems = $derived.by(() => {
    const sizes = vessel?.sizes ?? [];
    const items = sizes.map((s) => ({ value: s.ml, label: `${s.label}` }));
    if (!sizes.some((s) => s.ml === volume)) items.push({ value: volume, label: `${mlToOz(volume)} oz (as logged)` });
    return items;
  });
  const describeName = $derived(
    [vessel?.name, options.varieties.find((v) => v.id === varietyId)?.name, options.locations.find((l) => l.id === locationId)?.name]
      .filter(Boolean)
      .join(' · '),
  );
  const placeHits = $derived.by(() => {
    const q = place.trim().toLowerCase();
    const pool = q ? places.filter((p) => p.name.toLowerCase().includes(q) && p.name.toLowerCase() !== q) : places.filter((p) => p.location_id === locationId);
    return pool.slice(0, 6);
  });

  function pickVessel(id: number | null) {
    if (id == null) return;
    vesselId = id;
    const v = options.vessels.find((x) => x.id === id);
    if (v) volume = v.sizes[v.default_size]?.ml ?? v.sizes[0].ml;
    presetId = null;
  }

  function startFrom(p: Preset) {
    vesselId = p.vessel_id;
    volume = p.volume_ml;
    varietyId = p.variety_id;
    locationId = p.location_id;
    place = p.place ?? '';
    cost = formatMoney(p.cost_cents);
    presetId = p.id;
  }

  function setRefill(on: boolean) {
    refill = on;
    if (on) cost = '0.00';
  }

  function consumedAt(): { iso: string; known: boolean } | string {
    const now = Date.now();
    if (timeMode === 'now') return { iso: new Date(now).toISOString(), known: true };
    if (timeMode === '15') return { iso: new Date(now - 15 * 60_000).toISOString(), known: true };
    if (timeMode === '60') return { iso: new Date(now - 60 * 60_000).toISOString(), known: true };
    if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) return 'Pick a date.';
    if (!timeUnknown && !/^\d{2}:\d{2}$/.test(time)) return 'Pick a time, or choose "Time unknown".';
    const t = zonedToInstant(date, timeUnknown ? '12:00' : time, tz);
    if (t.getTime() > now + 5 * 60_000 && !timeUnknown) return "That time hasn't happened yet.";
    if (timeUnknown && date > instantToZoned(new Date(), tz).date) return "That day hasn't happened yet.";
    return { iso: t.toISOString(), known: !timeUnknown };
  }

  function save() {
    error = '';
    const when = consumedAt();
    if (typeof when === 'string') {
      error = when;
      timeMode = 'pick';
      return;
    }
    const cents = parseMoney(cost);
    if (cents === undefined) {
      error = 'Cost should be an amount like 2.49.';
      more = true;
      return;
    }
    const body: EntryInput = {
      consumed_at: when.iso,
      timezone: tz,
      time_known: when.known,
      vessel_id: vesselId,
      variety_id: varietyId,
      location_id: locationId,
      preset_id: presetId,
      place: place.trim() || null,
      occasion_id: occasionId,
      rating,
      note: note.trim() || null,
      volume_ml: volume,
      cost_cents: cents,
      is_refill: refill,
      rev: nextRev(),
    };
    onsave(body, savePreset ? { name: presetName.trim() || describeName, pinned: pinPreset } : null);
  }
</script>

<div class="sheet" role="dialog" aria-modal="true" aria-labelledby="form-title" data-busy>
  <header>
    <button type="button" class="link" onclick={onclose}>Cancel</button>
    <h2 id="form-title">{init.title ?? (init.mode === 'edit' ? 'Edit drink' : 'New drink')}</h2>
    <button type="button" class="link strong" onclick={save}>Save</button>
  </header>

  <div class="body">
    {#if init.mode === 'new' && presets.length}
      <section>
        <h3>Start from</h3>
        <Chips label="Start from a preset" wrap={false} items={presets.map((p) => ({ value: p.id, label: p.name }))}
          selected={presetId} onselect={(id) => { const p = presets.find((x) => x.id === id); if (p) startFrom(p); }} />
      </section>
    {/if}

    <section>
      <h3>When</h3>
      <Chips label="When" items={init.mode === 'edit'
          ? [{ value: 'pick', label: 'As logged' }, { value: 'now', label: 'Now' }]
          : [{ value: 'now', label: 'Now' }, { value: '15', label: '15 min ago' }, { value: '60', label: '1 hour ago' }, { value: 'pick', label: 'Pick…' }]}
        selected={timeMode} onselect={(v) => v && (timeMode = v as typeof timeMode)} />
      {#if timeMode === 'pick'}
        <div class="when">
          <label>Date <input type="date" bind:value={date} max={instantToZoned(new Date(), tz).date} /></label>
          <label>Time <input type="time" bind:value={time} disabled={timeUnknown} /></label>
        </div>
        <label class="check"><input type="checkbox" bind:checked={timeUnknown} /> Time unknown</label>
        {#if tz !== Intl.DateTimeFormat().resolvedOptions().timeZone}
          <p class="hint">Times are in {tz}, where this drink was logged.</p>
        {/if}
      {/if}
    </section>

    <section>
      <h3>Vessel</h3>
      <Chips label="Vessel" items={live(options.vessels, init.vessel_id).map((v) => ({ value: v.id, label: v.name }))}
        selected={vesselId} onselect={pickVessel} />
      {#if sizeItems.length > 1}
        <div class="sub">
          <Chips label="Size" items={sizeItems} selected={volume} onselect={(v) => { if (v != null) { volume = v; presetId = null; } }} />
        </div>
      {/if}
    </section>

    <section>
      <h3>Variety</h3>
      <Chips label="Variety" items={live(options.varieties, init.variety_id).map((v) => ({ value: v.id, label: v.name, color: v.color }))}
        selected={varietyId} onselect={(v) => { if (v != null) { varietyId = v; presetId = null; } }} />
    </section>

    <section>
      <h3>Where</h3>
      <Chips label="Location" items={live(options.locations, init.location_id).map((l) => ({ value: l.id, label: l.name }))}
        selected={locationId} onselect={(v) => { if (v != null) { locationId = v; presetId = null; } }} />
      <input class="text" type="text" placeholder="Place name (optional)" bind:value={place} autocomplete="off" enterkeyhint="done" maxlength="200" />
      {#if placeHits.length}
        <div class="sub">
          <Chips label="Recent places" wrap={false} items={placeHits.map((p) => ({ value: p.name, label: p.name }))} selected={null}
            onselect={(n) => { if (n) { place = n; const p = places.find((x) => x.name === n); if (p) locationId = p.location_id; } }} />
        </div>
      {/if}
    </section>

    <button type="button" class="more" aria-expanded={more} onclick={() => (more = !more)}>
      {more ? '−' : '+'} More <span class="muted">occasion, rating, cost, refill, note</span>
    </button>

    {#if more}
      <section>
        <h3>Occasion</h3>
        <Chips label="Occasion" allowNone items={live(options.occasions, init.occasion_id).map((o) => ({ value: o.id, label: o.name }))}
          selected={occasionId} onselect={(v) => (occasionId = v)} />
      </section>
      <section>
        <h3>Rating</h3>
        <Chips label="Rating" allowNone items={[1, 2, 3, 4, 5].map((n) => ({ value: n, label: '★'.repeat(n) }))}
          selected={rating} onselect={(v) => (rating = v)} />
      </section>
      <section class="row">
        <label class="cost">Cost <span class="dollar">$</span><input type="text" inputmode="decimal" placeholder="unknown" bind:value={cost} /></label>
        <label class="check"><input type="checkbox" checked={refill} onchange={(e) => setRefill(e.currentTarget.checked)} /> Refill</label>
      </section>
      <section>
        <h3>Note</h3>
        <textarea rows="2" bind:value={note} maxlength="2000" placeholder="Optional"></textarea>
      </section>
    {/if}

    {#if init.mode !== 'edit'}
      <section class="preset">
        <label class="check"><input type="checkbox" bind:checked={savePreset} /> Save as preset</label>
        {#if savePreset}
          <input class="text" type="text" placeholder={describeName} bind:value={presetName} maxlength="60" />
          <label class="check"><input type="checkbox" bind:checked={pinPreset} /> Pin to home screen</label>
        {/if}
      </section>
    {/if}

    {#if error}<p class="error" role="alert">{error}</p>{/if}

    <button type="button" class="save" onclick={save}>{init.mode === 'edit' ? 'Save changes' : 'Log it'}</button>
    {#if ondelete}
      <button type="button" class="delete" onclick={ondelete}>Delete this drink</button>
    {/if}
  </div>
</div>

<style>
  .sheet {
    position: fixed; inset: 0; z-index: 20; background: var(--bg); display: flex; flex-direction: column;
    animation: up 180ms ease-out;
  }
  @keyframes up { from { transform: translateY(30px); opacity: 0; } to { transform: none; opacity: 1; } }
  header {
    display: flex; align-items: center; justify-content: space-between; gap: 8px;
    padding: calc(env(safe-area-inset-top) + 4px) 8px 4px; border-bottom: 1px solid var(--line);
  }
  h2 { font-size: 17px; margin: 0; }
  .link { min-height: 48px; padding: 0 12px; color: var(--silver); }
  .link.strong { font-weight: 800; color: var(--red); }
  .body {
    flex: 1; overflow-y: auto; padding: 8px 16px calc(env(safe-area-inset-bottom) + 24px);
    max-width: 560px; width: 100%; margin: 0 auto; display: flex; flex-direction: column; gap: 18px;
  }
  h3 { font-size: 13px; text-transform: uppercase; letter-spacing: 0.08em; color: var(--muted); margin: 8px 0; }
  .sub { margin-top: 8px; }
  .when { display: flex; gap: 12px; margin-top: 10px; }
  .when label { flex: 1; display: flex; flex-direction: column; gap: 4px; color: var(--muted); font-size: 13px; }
  input[type='date'], input[type='time'], .text, textarea, .cost input {
    min-height: 48px; border-radius: 12px; border: 1px solid var(--line); background: var(--panel); color: var(--text);
    padding: 0 12px; font-size: 16px; width: 100%;
  }
  textarea { padding: 12px; resize: vertical; font-family: inherit; }
  .text { margin-top: 10px; }
  .check { display: flex; align-items: center; gap: 10px; min-height: 48px; }
  .check input { width: 22px; height: 22px; accent-color: var(--red); }
  .hint { color: var(--muted); font-size: 13px; margin: 4px 0 0; }
  .more { text-align: left; min-height: 48px; font-weight: 700; border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); }
  .muted { color: var(--muted); font-weight: 400; font-size: 14px; }
  .row { display: flex; gap: 16px; align-items: center; }
  .cost { display: flex; align-items: center; gap: 8px; flex: 1; position: relative; }
  .cost .dollar { position: absolute; left: 52px; color: var(--muted); }
  .cost input { padding-left: 22px; }
  .preset { border-top: 1px solid var(--line); padding-top: 8px; }
  .error { color: #ff8a9a; margin: 0; }
  .save {
    min-height: 56px; border-radius: 16px; font-weight: 800; font-size: 18px;
    background: linear-gradient(150deg, var(--red), var(--red-deep)); color: #fff;
  }
  .delete { min-height: 48px; color: #ff8a9a; font-weight: 600; }
</style>
