<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from './lib/api';
  import { kv } from './lib/idb';
  import { Sync, type SyncState } from './lib/sync';
  import { clockTime, deviceTimezone, localDate, nextRev } from './lib/time';
  import { headline, mergeEntries } from './lib/view';
  import type { Bootstrap, Entry, EntryInput, Preset } from './lib/types';

  const sync = new Sync();
  const tz = deviceTimezone();

  let boot = $state<Bootstrap | null>(null);
  let syncState = $state<SyncState>(sync.state);
  let loaded = $state(false);
  let now = $state(new Date());
  let toast = $state<{ id: string; label: string; timer: ReturnType<typeof setTimeout> } | null>(null);

  const today = $derived(localDate(now, tz));
  const entries = $derived(mergeEntries(boot?.recent ?? [], syncState.queue));
  const todays = $derived(entries.filter((e) => e.local_date === today));
  const counts = $derived(headline(boot, entries, today));
  // Tile order is fixed when the screen opens so tiles never move under a thumb.
  let tiles = $state<Preset[]>([]);

  async function loadBootstrap() {
    const res = await api<Bootstrap>(`/api/bootstrap?tz=${encodeURIComponent(tz)}`);
    if (res.kind === 'ok') {
      boot = res.data;
      await kv.set('bootstrap', res.data);
      if (!tiles.length) tiles = res.data.options.presets.filter((p) => !p.archived);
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
        tiles = cached.options.presets.filter((p) => !p.archived);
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
    // Retry quietly while anything is waiting.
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

  const lastTap = new Map<number, number>();

  async function logPreset(p: Preset) {
    // Ignore an accidental double tap on the same tile; a deliberate second drink still works.
    const t = Date.now();
    if (t - (lastTap.get(p.id) ?? 0) < 1000) return;
    lastTap.set(p.id, t);

    const id = crypto.randomUUID();
    const body: EntryInput = {
      consumed_at: new Date().toISOString(),
      timezone: tz,
      vessel_id: p.vessel_id,
      variety_id: p.variety_id,
      location_id: p.location_id,
      preset_id: p.id,
      place: p.place,
      volume_ml: p.volume_ml,
      cost_cents: p.cost_cents,
      rev: nextRev(),
    };
    navigator.vibrate?.(15);
    await sync.enqueue({ kind: 'put', id, body });
    showToast(id, p.name);
  }

  function showToast(id: string, label: string) {
    if (toast) clearTimeout(toast.timer);
    toast = { id, label, timer: setTimeout(() => (toast = null), 6000) };
  }

  async function undo() {
    if (!toast) return;
    const id = toast.id;
    clearTimeout(toast.timer);
    toast = null;
    await sync.enqueue({ kind: 'delete', id, rev: nextRev() });
  }

  function describe(e: Entry): string {
    const o = boot?.options;
    if (!o) return 'Diet Coke';
    const preset = e.preset_id ? o.presets.find((p) => p.id === e.preset_id) : undefined;
    if (preset) return preset.name;
    const v = o.vessels.find((x) => x.id === e.vessel_id)?.name ?? '?';
    const k = o.varieties.find((x) => x.id === e.variety_id)?.name ?? '?';
    const l = o.locations.find((x) => x.id === e.location_id)?.name ?? '?';
    return `${v} · ${k} · ${l}`;
  }

  function signIn() {
    // A full navigation so Cloudflare can show its login; the service worker never serves /reauth.
    location.href = '/reauth';
  }
</script>

<main data-busy={toast ? '' : undefined}>
  <header>
    <span class="year">{today.slice(0, 4)}</span>
    {#if syncState.pending > 0}
      <span class="badge" role="status">{syncState.pending} waiting to sync</span>
    {/if}
  </header>

  {#if syncState.needsSignIn}
    <button class="banner" onclick={signIn}>Sign in to sync <span aria-hidden="true">→</span></button>
  {/if}

  {#each syncState.failed as f (f.seq)}
    <div class="failed" role="alert">
      <span>An entry couldn't be saved: {f.error}</span>
      <button onclick={() => sync.discard(f.seq!)}>Discard</button>
    </div>
  {/each}

  <section class="strip" aria-label="Summary">
    <div class="big"><strong>{counts.today}</strong><span>today</span></div>
    <div><strong>{counts.year}</strong><span>this year</span></div>
    <div><strong>{counts.streak}</strong><span>day streak</span></div>
  </section>

  <section class="list" aria-label="Today's drinks">
    {#if todays.length === 0}
      <p class="empty">{loaded ? 'Nothing yet today.' : ''}</p>
    {:else}
      <ul>
        {#each todays as e (e.id)}
          <li>
            <span class="time">{clockTime(e.consumed_at, e.timezone)}</span>
            <span class="what">{describe(e)}</span>
            {#if e.pending}<span class="dot" title="Waiting to sync" aria-label="Waiting to sync"></span>{/if}
          </li>
        {/each}
      </ul>
    {/if}
  </section>

  <!-- In the flow above the tiles (not floating over them), so a deliberate
       second tap is never blocked and tiles never move. -->
  <div class="toast-slot">
    {#if toast}
      <div class="toast" role="status">
        <span>Logged {toast.label}</span>
        <button onclick={undo}>Undo</button>
      </div>
    {/if}
  </div>

  <section class="tiles" aria-label="Log a drink">
    {#if tiles.length === 0 && loaded}
      <p class="empty">Connect once to finish setting up.</p>
    {/if}
    {#each tiles as p (p.id)}
      <button class="tile" onclick={() => logPreset(p)}>
        <span class="plus" aria-hidden="true">+</span>
        <span>{p.name}</span>
      </button>
    {/each}
  </section>

</main>

<style>
  main {
    display: flex;
    flex-direction: column;
    height: 100dvh;
    padding: calc(env(safe-area-inset-top) + 8px) calc(env(safe-area-inset-right) + 16px)
      calc(env(safe-area-inset-bottom) + 16px) calc(env(safe-area-inset-left) + 16px);
    gap: 12px;
    max-width: 560px;
    margin: 0 auto;
  }
  header { display: flex; align-items: center; justify-content: space-between; min-height: 32px; }
  .year { font-weight: 800; letter-spacing: 0.08em; color: var(--silver); }
  .badge { font-size: 13px; color: var(--muted); background: var(--panel); padding: 4px 10px; border-radius: 99px; }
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
    background: linear-gradient(160deg, var(--panel-2), var(--panel)); border-radius: var(--radius); padding: 16px;
  }
  .strip div { display: flex; flex-direction: column; }
  .strip strong { font-size: 28px; font-weight: 800; font-variant-numeric: tabular-nums; }
  .strip .big strong { font-size: 56px; line-height: 1; color: var(--red); }
  .strip span { color: var(--muted); font-size: 13px; }
  .list { flex: 1; overflow-y: auto; min-height: 0; }
  ul { list-style: none; margin: 0; padding: 0; }
  li { display: flex; gap: 12px; align-items: center; min-height: 48px; border-bottom: 1px solid var(--line); }
  .time { color: var(--muted); font-variant-numeric: tabular-nums; min-width: 72px; }
  .what { flex: 1; }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--muted); }
  .empty { color: var(--muted); text-align: center; margin-top: 24px; }
  .tiles { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; }
  .tile {
    min-height: 88px; border-radius: var(--radius); padding: 14px; text-align: left; font-weight: 700;
    background: linear-gradient(150deg, #2b2b31, #1b1b20); border: 1px solid var(--line);
    display: flex; flex-direction: column; justify-content: space-between; gap: 8px;
    transition: transform 80ms ease;
  }
  .tile:active { transform: scale(0.97); background: linear-gradient(150deg, var(--red), var(--red-deep)); }
  .tile:only-child { grid-column: 1 / -1; min-height: 112px; font-size: 18px; }
  .plus { font-size: 26px; line-height: 1; color: var(--red); }
  .tile:active .plus { color: #fff; }
  .toast-slot { min-height: 60px; display: flex; align-items: flex-end; }
  .toast {
    flex: 1; background: var(--silver); color: #111; border-radius: 14px;
    display: flex; align-items: center; justify-content: space-between; padding: 6px 6px 6px 16px;
    font-weight: 600; box-shadow: 0 8px 30px rgba(0, 0, 0, 0.5); animation: rise 160ms ease-out;
  }
  .toast button { min-height: 48px; padding: 0 18px; font-weight: 800; color: var(--red-deep); }
  @keyframes rise { from { transform: translateY(20px); opacity: 0; } to { transform: none; opacity: 1; } }
</style>
