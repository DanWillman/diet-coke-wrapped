<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from './lib/api';
  import { kv } from './lib/idb';
  import { Sync, type SyncState } from './lib/sync';
  import { clockTime, deviceTimezone, localDate, nextRev } from './lib/time';
  import { headline, mergeEntries } from './lib/view';
  import type { Bootstrap, Entry, EntryInput, Preset } from './lib/types';
  import EntryForm, { type FormInit, type PresetRequest } from './components/EntryForm.svelte';
  import EntryRow from './components/EntryRow.svelte';
  import Settings from './components/Settings.svelte';
  import History from './components/History.svelte';
  import Stats from './components/Stats.svelte';

  const sync = new Sync();
  const tz = deviceTimezone();

  let boot = $state<Bootstrap | null>(null);
  let syncState = $state<SyncState>(sync.state);
  let loaded = $state(false);
  let now = $state(new Date());
  let form = $state<FormInit | null>(null);
  let settingsOpen = $state(false);
  let view = $state<'log' | 'history' | 'stats'>('log');
  // Bumped whenever server data may have changed, so History/Stats refetch.
  let refreshKey = $state(0);

  type Toast =
    | { kind: 'logged'; id: string; body: EntryInput; label: string }
    | { kind: 'deleted'; id: string; body: EntryInput; label: string }
    | { kind: 'info'; text: string };
  let toast = $state<Toast | null>(null);
  let toastTimer: ReturnType<typeof setTimeout> | undefined;

  const today = $derived(localDate(now, tz));
  const entries = $derived(mergeEntries(boot?.recent ?? [], syncState.queue));
  const todays = $derived(entries.filter((e) => e.local_date === today));
  const earlier = $derived.by(() => {
    const groups: { date: string; items: Entry[] }[] = [];
    for (const e of entries) {
      if (e.local_date >= today) continue;
      const g = groups[groups.length - 1];
      if (g && g.date === e.local_date) g.items.push(e);
      else groups.push({ date: e.local_date, items: [e] });
    }
    return groups;
  });
  const counts = $derived(headline(boot, entries, today));
  const latest = $derived(entries.find((e) => e.local_date <= today));
  const livePresets = $derived((boot?.options.presets ?? []).filter((p) => !p.archived));

  // Tile order is fixed while the screen is open so tiles never move under a thumb.
  let tiles = $state<Preset[]>([]);
  function initTiles(b: Bootstrap) {
    tiles = b.options.presets.filter((p) => !p.archived).slice(0, 6);
  }
  function refreshTiles(b: Bootstrap) {
    // Keep existing positions; update names in place and append new presets at the end.
    const fresh = new Map(b.options.presets.filter((p) => !p.archived).map((p) => [p.id, p]));
    const kept = tiles.filter((t) => fresh.has(t.id)).map((t) => fresh.get(t.id)!);
    for (const p of fresh.values()) if (kept.length < 6 && !kept.some((k) => k.id === p.id) && p.pinned) kept.push(p);
    tiles = kept;
  }

  async function loadBootstrap() {
    const res = await api<Bootstrap>(`/api/bootstrap?tz=${encodeURIComponent(tz)}`);
    if (res.kind === 'ok') {
      boot = res.data;
      refreshKey++;
      await kv.set('bootstrap', res.data);
      if (!tiles.length) initTiles(res.data);
      else refreshTiles(res.data);
    } else if (res.kind === 'auth') {
      sync.markSignInNeeded();
    }
  }

  function sendNow() {
    void sync.flush().then(() => loadBootstrap());
  }

  onMount(() => {
    const unsub = sync.subscribe((s) => (syncState = s));
    sync.onSent = () => void loadBootstrap();
    (async () => {
      const cached = await kv.get<Bootstrap>('bootstrap');
      if (cached) {
        boot = cached;
        initTiles(cached);
      }
      await sync.refresh();
      loaded = true;
      sendNow();
    })();
    const onVisible = () => {
      if (document.visibilityState === 'visible') {
        now = new Date();
        sendNow();
      }
    };
    const onOnline = () => sendNow();
    document.addEventListener('visibilitychange', onVisible);
    addEventListener('online', onOnline);
    const clock = setInterval(() => (now = new Date()), 30_000);
    const retry = setInterval(() => {
      if (syncState.pending > 0 && !syncState.needsSignIn && navigator.onLine !== false) void sync.flush();
    }, 30_000);
    return () => {
      unsub();
      document.removeEventListener('visibilitychange', onVisible);
      removeEventListener('online', onOnline);
      clearInterval(clock);
      clearInterval(retry);
    };
  });

  // ---------- helpers ----------

  function inputFromEntry(e: Entry): EntryInput {
    return {
      consumed_at: e.consumed_at, timezone: e.timezone, time_known: e.time_known, vessel_id: e.vessel_id,
      variety_id: e.variety_id, location_id: e.location_id, preset_id: e.preset_id, place: e.place,
      occasion_id: e.occasion_id, rating: e.rating, note: e.note, volume_ml: e.volume_ml, cost_cents: e.cost_cents,
      is_refill: e.is_refill, rev: e.rev,
    };
  }

  function name(kind: 'vessels' | 'varieties' | 'locations', id: number) {
    return (boot?.options[kind] as { id: number; name: string }[] | undefined)?.find((x) => x.id === id)?.name ?? '?';
  }

  function describe(e: { preset_id: number | null; vessel_id: number; variety_id: number; location_id: number; volume_ml: number }) {
    const p = e.preset_id ? boot?.options.presets.find((x) => x.id === e.preset_id) : undefined;
    if (p && p.vessel_id === e.vessel_id && p.variety_id === e.variety_id && p.location_id === e.location_id && p.volume_ml === e.volume_ml)
      return p.name;
    const v = boot?.options.vessels.find((x) => x.id === e.vessel_id);
    const size = v && v.sizes.length > 1 ? v.sizes.find((s) => s.ml === e.volume_ml)?.label : undefined;
    return [size ? `${size} ${v!.name.toLowerCase()}` : name('vessels', e.vessel_id), name('varieties', e.variety_id), name('locations', e.location_id)].join(' · ');
  }

  function detail(e: Entry) {
    const bits: string[] = [];
    if (e.place) bits.push(e.place);
    if (e.is_refill) bits.push('refill');
    if (e.rating) bits.push('★'.repeat(e.rating));
    if (e.note) bits.push(`“${e.note.length > 40 ? e.note.slice(0, 40) + '…' : e.note}”`);
    return bits.join(' · ');
  }

  function timeLabel(e: Entry) {
    return e.time_known ? clockTime(e.consumed_at, e.timezone) : '—';
  }

  function dayLabel(d: string) {
    const y = new Date(now.getTime() - 86_400_000);
    if (d === localDate(y, tz)) return 'Yesterday';
    const [yy, mm, dd] = d.split('-').map(Number);
    return new Date(yy, mm - 1, dd).toLocaleDateString([], { weekday: 'short', month: 'short', day: 'numeric', year: yy === now.getFullYear() ? undefined : 'numeric' });
  }

  function showToast(t: Toast, ms = 6000) {
    clearTimeout(toastTimer);
    toast = t;
    toastTimer = setTimeout(() => (toast = null), ms);
  }

  // ---------- actions ----------

  const lastTap = new Map<number, number>();
  let suppressClick = false;

  async function log(body: EntryInput, label: string) {
    const id = crypto.randomUUID();
    navigator.vibrate?.(15);
    await sync.enqueue({ kind: 'put', id, body });
    showToast({ kind: 'logged', id, body, label });
  }

  async function logPreset(p: Preset) {
    if (suppressClick) { suppressClick = false; return; }
    // Ignore an accidental double tap on the same tile; a deliberate second drink still works.
    const t = Date.now();
    if (t - (lastTap.get(p.id) ?? 0) < 1000) return;
    lastTap.set(p.id, t);
    await log({
      consumed_at: new Date().toISOString(), timezone: tz, vessel_id: p.vessel_id, variety_id: p.variety_id,
      location_id: p.location_id, preset_id: p.id, place: p.place, volume_ml: p.volume_ml, cost_cents: p.cost_cents, rev: nextRev(),
    }, p.name);
  }

  // Long-press a tile to adjust it before logging.
  let pressTimer: ReturnType<typeof setTimeout> | undefined;
  function pressStart(p: Preset) {
    clearTimeout(pressTimer);
    pressTimer = setTimeout(() => { suppressClick = true; navigator.vibrate?.(10); openAdjust(p); }, 500);
  }
  function pressEnd() { clearTimeout(pressTimer); }

  function openAdjust(p: Preset) {
    form = {
      mode: 'adjust', title: `Adjust: ${p.name}`, timezone: tz, vessel_id: p.vessel_id, volume_ml: p.volume_ml, variety_id: p.variety_id,
      location_id: p.location_id, place: p.place, occasion_id: null, rating: null, cost_cents: p.cost_cents, note: null,
      is_refill: false, preset_id: p.id,
    };
  }

  function openNew() {
    const last = latest;
    const o = boot?.options;
    if (!o) return;
    const v = o.vessels.find((x) => !x.archived) ?? o.vessels[0];
    form = last
      ? { mode: 'new', timezone: tz, vessel_id: last.vessel_id, volume_ml: last.volume_ml, variety_id: last.variety_id, location_id: last.location_id,
          place: last.place, occasion_id: null, rating: null, cost_cents: last.is_refill ? null : last.cost_cents, note: null, is_refill: false, preset_id: null }
      : { mode: 'new', timezone: tz, vessel_id: v.id, volume_ml: v.sizes[v.default_size].ml, variety_id: o.varieties[0].id, location_id: o.locations[0].id,
          place: null, occasion_id: null, rating: null, cost_cents: null, note: null, is_refill: false, preset_id: null };
  }

  function openEdit(e: Entry) {
    form = {
      mode: 'edit', id: e.id, timezone: e.timezone, consumed_at: e.consumed_at, time_known: e.time_known, vessel_id: e.vessel_id,
      volume_ml: e.volume_ml, variety_id: e.variety_id, location_id: e.location_id, place: e.place, occasion_id: e.occasion_id,
      rating: e.rating, cost_cents: e.cost_cents, note: e.note, is_refill: e.is_refill, preset_id: e.preset_id,
    };
  }

  async function onFormSave(body: EntryInput, preset: PresetRequest | null) {
    const f = form!;
    form = null;
    if (f.mode === 'edit' && f.id) {
      await sync.enqueue({ kind: 'put', id: f.id, body });
      showToast({ kind: 'info', text: 'Saved' }, 2500);
    } else {
      await log(body, describe({ ...body, preset_id: body.preset_id ?? null }));
    }
    if (preset) void createPreset(body, preset);
  }

  async function createPreset(b: EntryInput, p: PresetRequest) {
    const res = await api<Preset>('/api/presets', {
      method: 'POST',
      body: JSON.stringify({ name: p.name, vessel_id: b.vessel_id, variety_id: b.variety_id, location_id: b.location_id, place: b.place,
        volume_ml: b.volume_ml, cost_cents: b.is_refill ? null : b.cost_cents, pinned: p.pinned }),
    });
    if (res.kind === 'ok') {
      if (p.pinned && tiles.length < 6) tiles = [...tiles, res.data];
      await loadBootstrap();
    } else {
      showToast({ kind: 'info', text: "The drink is logged, but the preset couldn't be saved (offline?). Try again later." }, 6000);
    }
  }

  async function remove(e: Entry) {
    if (form?.id === e.id) form = null;
    const body = inputFromEntry(e);
    await sync.enqueue({ kind: 'delete', id: e.id, rev: nextRev() });
    showToast({ kind: 'deleted', id: e.id, body, label: describe(e) });
  }

  async function undo() {
    const t = toast;
    if (!t || t.kind === 'info') return;
    clearTimeout(toastTimer);
    toast = null;
    if (t.kind === 'logged') await sync.enqueue({ kind: 'delete', id: t.id, rev: nextRev() });
    else await sync.enqueue({ kind: 'put', id: t.id, body: { ...t.body, rev: nextRev() } });
  }

  // Optional chips on the "Logged" toast: each tap updates the entry just logged.
  async function amend(patch: Partial<EntryInput>) {
    const t = toast;
    if (!t || t.kind !== 'logged') return;
    const body = { ...t.body, ...patch, rev: nextRev() };
    if (patch.is_refill) body.cost_cents = 0;
    await sync.enqueue({ kind: 'put', id: t.id, body });
    showToast({ ...t, body });
  }

  async function refill() {
    const e = latest;
    if (!e) return;
    await log({ ...inputFromEntry(e), consumed_at: new Date().toISOString(), timezone: tz, time_known: true, is_refill: true,
      cost_cents: 0, rating: null, note: null, occasion_id: e.occasion_id, rev: nextRev() }, `Refill: ${describe(e)}`);
  }

  function signIn() {
    // A full navigation so Cloudflare can show its login; the service worker never serves /reauth.
    location.href = '/reauth';
  }
</script>

<main data-busy={toast || form || settingsOpen ? '' : undefined}>
  <header>
    <div class="tabs" role="tablist" aria-label="Sections">
      <button role="tab" aria-selected={view === 'log'} class:on={view === 'log'} onclick={() => (view = 'log')}>Log</button>
      <button role="tab" aria-selected={view === 'history'} class:on={view === 'history'} onclick={() => (view = 'history')} disabled={!boot}>History</button>
      <button role="tab" aria-selected={view === 'stats'} class:on={view === 'stats'} onclick={() => (view = 'stats')} disabled={!boot}>Stats</button>
    </div>
    <button class="icon" aria-label="Settings" onclick={() => (settingsOpen = true)} disabled={!boot}>⚙︎</button>
  </header>
  {#if syncState.pending > 0}
    <p class="badge" role="status">{syncState.pending} waiting to sync</p>
  {/if}

  {#if syncState.needsSignIn}
    <button class="banner" onclick={signIn}>Sign in to sync <span aria-hidden="true">→</span></button>
  {/if}

  {#each syncState.failed as f (f.seq)}
    <div class="failed" role="alert">
      <span>A change couldn't be saved: {f.error}</span>
      <button onclick={() => sync.discard(f.seq!)}>Discard</button>
    </div>
  {/each}

  {#if view === 'log'}
  <section class="strip" aria-label="Summary">
    <div class="big"><strong>{counts.today}</strong><span>today</span></div>
    <div><strong>{counts.year}</strong><span>this year</span></div>
    <div><strong>{counts.streak}</strong><span>day streak</span></div>
  </section>

  <section class="list" aria-label="Drinks">
    <div class="list-head">
      <h2>Today</h2>
      {#if latest}
        <button class="pill" onclick={refill} aria-label={`Log a refill of ${describe(latest)}`}>+1 refill</button>
      {/if}
    </div>
    {#if todays.length === 0}
      <p class="empty">{loaded ? 'Nothing yet today.' : ''}</p>
    {:else}
      <ul>
        {#each todays as e (e.id)}
          <EntryRow entry={e} time={timeLabel(e)} label={describe(e)} detail={detail(e)} onedit={() => openEdit(e)} ondelete={() => remove(e)} />
        {/each}
      </ul>
    {/if}
    {#each earlier as g (g.date)}
      <h2 class="day">{dayLabel(g.date)} <span class="n">{g.items.length}</span></h2>
      <ul>
        {#each g.items as e (e.id)}
          <EntryRow entry={e} time={timeLabel(e)} label={describe(e)} detail={detail(e)} onedit={() => openEdit(e)} ondelete={() => remove(e)} />
        {/each}
      </ul>
    {/each}
  </section>

  {:else if view === 'history' && boot}
    <History {boot} {today} queue={syncState.queue} {refreshKey} {describe} {detail} {timeLabel} onedit={openEdit} ondelete={remove} />
  {:else if view === 'stats' && boot}
    <Stats {today} {refreshKey} />
  {/if}

  <!-- In the flow above the tiles (not floating over them), so a deliberate
       second tap is never blocked and tiles never move. -->
  <div class="toast-slot" class:collapse={view !== 'log' && !toast}>
    {#if toast}
      <div class="toast" role="status">
        <div class="toast-main">
          <span>
            {#if toast.kind === 'logged'}Logged {toast.label}
            {:else if toast.kind === 'deleted'}Deleted {toast.label}
            {:else}{toast.text}{/if}
          </span>
          {#if toast.kind !== 'info'}<button class="undo" onclick={undo}>Undo</button>{/if}
        </div>
        {#if toast.kind === 'logged' && boot}
          {@const body = toast.body}
          <div class="quick" aria-label="Add details">
            {#each [1, 2, 3, 4, 5] as n}
              <button class="star" class:on={(body.rating ?? 0) >= n} aria-label={`Rate ${n}`} onclick={() => amend({ rating: body.rating === n ? null : n })}>★</button>
            {/each}
            <button class="chip" class:on={body.is_refill} onclick={() => amend({ is_refill: !body.is_refill })}>Refill</button>
            {#each boot.options.occasions.filter((o) => !o.archived) as o (o.id)}
              <button class="chip" class:on={body.occasion_id === o.id} onclick={() => amend({ occasion_id: body.occasion_id === o.id ? null : o.id })}>{o.name}</button>
            {/each}
          </div>
        {/if}
      </div>
    {/if}
  </div>

  {#if view === 'log'}
  <section class="tiles" aria-label="Log a drink">
    {#if tiles.length === 0 && loaded && !boot}
      <p class="empty">Connect once to finish setting up.</p>
    {/if}
    {#each tiles as p (p.id)}
      <button class="tile" class:wide={tiles.length === 1} onclick={() => logPreset(p)} onpointerdown={() => pressStart(p)} onpointerup={pressEnd}
        onpointerleave={pressEnd} onpointercancel={pressEnd} oncontextmenu={(e) => e.preventDefault()}>
        <span class="plus" aria-hidden="true">+</span>
        <span>{p.name}</span>
      </button>
    {/each}
    <button class="other" onclick={openNew} disabled={!boot}>Something else…</button>
  </section>
  {/if}
</main>

{#if form && boot}
  {#key form}
  <EntryForm init={form} options={boot.options} places={boot.places ?? []} presets={livePresets}
    onsave={onFormSave} onclose={() => (form = null)}
    ondelete={form.mode === 'edit' ? () => { const e = entries.find((x) => x.id === form?.id); if (e) void remove(e); } : undefined} />
  {/key}
{/if}

{#if settingsOpen && boot}
  <Settings {boot} {tz} onclose={() => (settingsOpen = false)} onchanged={loadBootstrap} />
{/if}

<style>
  main {
    display: flex; flex-direction: column; height: 100dvh; gap: 10px; max-width: 560px; margin: 0 auto;
    padding: calc(env(safe-area-inset-top) + 8px) calc(env(safe-area-inset-right) + 16px)
      calc(env(safe-area-inset-bottom) + 12px) calc(env(safe-area-inset-left) + 16px);
  }
  header { display: flex; align-items: center; justify-content: space-between; min-height: 40px; }
  .tabs { display: flex; gap: 4px; background: var(--panel); border-radius: 99px; padding: 3px; }
  .tabs button { min-height: 40px; padding: 0 14px; border-radius: 99px; font-weight: 700; font-size: 15px; color: var(--muted); }
  .tabs button.on { background: var(--silver); color: #111; }
  .icon { min-width: 48px; min-height: 48px; font-size: 22px; color: var(--muted); }
  .badge { align-self: flex-start; margin: 6px 0 0; font-size: 13px; color: var(--muted); background: var(--panel); padding: 4px 10px; border-radius: 99px; }
  .banner {
    min-height: 48px; border-radius: 12px; background: var(--panel-2); border: 1px solid var(--line);
    text-align: left; padding: 0 16px; display: flex; justify-content: space-between; align-items: center;
  }
  .failed {
    display: flex; gap: 12px; align-items: center; justify-content: space-between;
    background: #2a1216; border: 1px solid var(--red-deep); border-radius: 12px; padding: 8px 8px 8px 14px; font-size: 14px;
  }
  .failed button { min-height: 48px; padding: 0 14px; font-weight: 600; }
  .strip {
    display: grid; grid-template-columns: 1.4fr 1fr 1fr; gap: 8px; align-items: end;
    background: linear-gradient(160deg, var(--panel-2), var(--panel)); border-radius: var(--radius); padding: 14px 16px;
  }
  .strip div { display: flex; flex-direction: column; }
  .strip strong { font-size: 28px; font-weight: 800; font-variant-numeric: tabular-nums; }
  .strip .big strong { font-size: 52px; line-height: 1; color: var(--red); }
  .strip span { color: var(--muted); font-size: 13px; }
  .list { flex: 1; overflow-y: auto; min-height: 0; }
  .list-head { display: flex; align-items: center; justify-content: space-between; }
  h2 { font-size: 13px; text-transform: uppercase; letter-spacing: 0.08em; color: var(--muted); margin: 8px 0 2px; }
  h2.day { margin-top: 20px; }
  .n { color: var(--line); margin-left: 6px; }
  .pill { min-height: 40px; padding: 0 14px; border-radius: 99px; background: var(--panel-2); border: 1px solid var(--line); font-weight: 700; font-size: 14px; }
  ul { list-style: none; margin: 0; padding: 0; }
  .empty { color: var(--muted); text-align: center; margin: 18px 0; }
  .tiles { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .tile {
    min-height: 84px; border-radius: var(--radius); padding: 12px 14px; text-align: left; font-weight: 700;
    background: linear-gradient(150deg, #2b2b31, #1b1b20); border: 1px solid var(--line);
    display: flex; flex-direction: column; justify-content: space-between; gap: 6px;
    transition: transform 80ms ease; -webkit-touch-callout: none; user-select: none; -webkit-user-select: none;
  }
  .tile:active { transform: scale(0.97); background: linear-gradient(150deg, var(--red), var(--red-deep)); }
  .tile.wide { grid-column: 1 / -1; min-height: 104px; font-size: 18px; }
  .plus { font-size: 24px; line-height: 1; color: var(--red); }
  .tile:active .plus { color: #fff; }
  .other {
    grid-column: 1 / -1; min-height: 52px; border-radius: var(--radius); border: 1px dashed var(--line);
    color: var(--silver); font-weight: 700;
  }
  .toast-slot { min-height: 56px; display: flex; align-items: flex-end; }
  .toast-slot.collapse { min-height: 0; }
  .toast {
    flex: 1; background: var(--silver); color: #111; border-radius: 14px; padding: 4px 4px 4px 14px; font-weight: 600;
    box-shadow: 0 8px 30px rgba(0, 0, 0, 0.5); animation: rise 160ms ease-out; min-width: 0;
  }
  .toast-main { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-height: 48px; }
  .toast-main span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .undo { min-height: 48px; padding: 0 16px; font-weight: 800; color: var(--red-deep); flex-shrink: 0; }
  .quick { display: flex; gap: 6px; overflow-x: auto; padding: 2px 10px 8px 0; scrollbar-width: none; }
  .star { min-width: 40px; min-height: 44px; font-size: 22px; color: #9a9aa0; }
  .star.on { color: var(--red-deep); }
  .chip { min-height: 44px; padding: 0 12px; border-radius: 99px; border: 1px solid #9a9aa0; white-space: nowrap; font-size: 14px; }
  .chip.on { background: #111; color: #fff; border-color: #111; }
  @keyframes rise { from { transform: translateY(20px); opacity: 0; } to { transform: none; opacity: 1; } }
</style>
