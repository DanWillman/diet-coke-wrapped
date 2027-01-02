<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import EntryRow from './EntryRow.svelte';
  import { api } from '../lib/api';
  import { fill, ink, monthGrid, MONTHS, WEEKDAYS } from '../lib/chart';
  import { mergeEntries } from '../lib/view';
  import type { Bootstrap, Entry, OutboxItem } from '../lib/types';

  let { boot, today, queue, refreshKey, describe, detail, timeLabel, onedit, ondelete }: {
    boot: Bootstrap; today: string; queue: OutboxItem[]; refreshKey: number;
    describe: (e: Entry) => string; detail: (e: Entry) => string; timeLabel: (e: Entry) => string;
    onedit: (e: Entry) => void; ondelete: (e: Entry) => void;
  } = $props();

  // Calendar
  let year = $state(Number(untrack(() => today).slice(0, 4)));
  let month = $state(Number(untrack(() => today).slice(5, 7)) - 1);
  let perDay = $state<Record<string, number>>({});
  let selected = $state<string | null>(null);

  // Filters
  let vesselId = $state(0), varietyId = $state(0), locationId = $state(0);
  let query = $state('');
  let showFilters = $state(false);

  // List
  let fetched = $state<Entry[]>([]);
  let next = $state('');
  let loading = $state(false);
  let offline = $state(false);

  const o = $derived(boot.options);
  const cells = $derived(monthGrid(year, month));
  const monthMax = $derived(Math.max(0, ...cells.filter(Boolean).map((d) => perDay[d!] ?? 0)));
  const monthTotal = $derived(cells.reduce((n, d) => n + (d ? perDay[d] ?? 0 : 0), 0));
  const filtering = $derived(!!(vesselId || varietyId || locationId || query.trim()));

  function matches(e: Entry) {
    if (selected && e.local_date !== selected) return false;
    if (vesselId && e.vessel_id !== vesselId) return false;
    if (varietyId && e.variety_id !== varietyId) return false;
    if (locationId && e.location_id !== locationId) return false;
    const q = query.trim().toLowerCase();
    if (q && !(e.place ?? '').toLowerCase().includes(q) && !(e.note ?? '').toLowerCase().includes(q)) return false;
    return true;
  }
  // Show unsynced edits immediately, filtered the same way as the server list.
  const shown = $derived(mergeEntries(fetched, queue).filter(matches));
  const groups = $derived.by(() => {
    const gs: { date: string; items: Entry[] }[] = [];
    for (const e of shown) {
      const g = gs[gs.length - 1];
      if (g && g.date === e.local_date) g.items.push(e);
      else gs.push({ date: e.local_date, items: [e] });
    }
    return gs;
  });

  async function loadCalendar() {
    const res = await api<{ stats: { per_day: { date: string; count: number }[] } }>(`/api/stats?year=${year}`);
    if (res.kind === 'ok') perDay = Object.fromEntries(res.data.stats.per_day.map((d) => [d.date, d.count]));
  }

  function params(before = '') {
    const p = new URLSearchParams({ limit: '100' });
    if (selected) { p.set('from', selected); p.set('to', selected); }
    if (vesselId) p.set('vessel_id', String(vesselId));
    if (varietyId) p.set('variety_id', String(varietyId));
    if (locationId) p.set('location_id', String(locationId));
    if (query.trim()) p.set('q', query.trim());
    if (before) p.set('before', before);
    return p.toString();
  }

  let seq = 0;
  async function loadList(more = false) {
    const mine = ++seq;
    loading = true;
    const res = await api<{ entries: Entry[]; next: string }>(`/api/entries?${params(more ? next : '')}`);
    if (mine !== seq) return; // a newer filter won
    loading = false;
    if (res.kind === 'ok') {
      offline = false;
      fetched = more ? [...fetched, ...res.data.entries] : res.data.entries;
      next = res.data.next;
    } else if (!more) {
      offline = true;
      fetched = boot.recent; // fall back to what's cached on the phone
      next = '';
    }
  }

  onMount(() => { void loadCalendar(); });
  // Reload when filters, the selected day or the data change.
  let timer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    void [selected, vesselId, varietyId, locationId, query, refreshKey];
    clearTimeout(timer);
    timer = setTimeout(() => void loadList(), query ? 250 : 0);
  });
  $effect(() => { void [year, refreshKey]; void loadCalendar(); });

  function shift(d: number) {
    month += d;
    if (month < 0) { month = 11; year--; }
    if (month > 11) { month = 0; year++; }
  }

  function dayLabel(d: string) {
    const [y, m, dd] = d.split('-').map(Number);
    return new Date(y, m - 1, dd).toLocaleDateString([], { weekday: 'short', month: 'short', day: 'numeric', year: y === Number(today.slice(0, 4)) ? undefined : 'numeric' });
  }

  function clearFilters() { vesselId = varietyId = locationId = 0; query = ''; }
  const live = <T extends { archived: boolean }>(xs: T[]) => xs.filter((x) => !x.archived);
</script>

<div class="history">
  <section class="cal" aria-label="Calendar">
    <div class="cal-head">
      <button class="nav" aria-label="Previous month" onclick={() => shift(-1)}>‹</button>
      <h2>{MONTHS[month]} {year} <span class="muted">· {monthTotal} drink{monthTotal === 1 ? '' : 's'}</span></h2>
      <button class="nav" aria-label="Next month" onclick={() => shift(1)} disabled={year * 12 + month >= Number(today.slice(0, 4)) * 12 + Number(today.slice(5, 7)) - 1}>›</button>
    </div>
    <div class="grid" role="grid">
      {#each WEEKDAYS as w}<span class="wd" aria-hidden="true">{w[0]}</span>{/each}
      {#each cells as d, i (d ?? `blank-${i}`)}
        {#if d}
          {@const n = perDay[d] ?? 0}
          <button class="day" class:sel={selected === d} class:today={d === today} class:future={d > today}
            style:background={fill(n, monthMax)} style:color={ink(n, monthMax)} disabled={d > today}
            aria-label={`${dayLabel(d)}: ${n} drink${n === 1 ? '' : 's'}`} aria-pressed={selected === d}
            onclick={() => (selected = selected === d ? null : d)}>
            <span class="num">{Number(d.slice(8))}</span>
            {#if n}<span class="cnt">{n}</span>{/if}
          </button>
        {:else}
          <span></span>
        {/if}
      {/each}
    </div>
  </section>

  <div class="bar">
    {#if selected}
      <button class="pill on" onclick={() => (selected = null)}>{dayLabel(selected)} ✕</button>
    {/if}
    <button class="pill" class:on={filtering} aria-expanded={showFilters} onclick={() => (showFilters = !showFilters)}>
      Filter{filtering ? ' •' : ''}
    </button>
    {#if filtering}<button class="pill" onclick={clearFilters}>Clear</button>{/if}
  </div>

  {#if showFilters}
    <section class="filters" aria-label="Filters">
      <input type="search" placeholder="Search places and notes" bind:value={query} />
      <label>Vessel
        <select bind:value={vesselId}><option value={0}>Any</option>{#each live(o.vessels) as v (v.id)}<option value={v.id}>{v.name}</option>{/each}</select>
      </label>
      <label>Variety
        <select bind:value={varietyId}><option value={0}>Any</option>{#each live(o.varieties) as v (v.id)}<option value={v.id}>{v.name}</option>{/each}</select>
      </label>
      <label>Location
        <select bind:value={locationId}><option value={0}>Any</option>{#each live(o.locations) as v (v.id)}<option value={v.id}>{v.name}</option>{/each}</select>
      </label>
    </section>
  {/if}

  {#if offline}<p class="note">Offline: showing recent drinks saved on this phone.</p>{/if}

  {#if groups.length === 0 && !loading}
    <p class="empty">{selected ? 'No drinks that day.' : filtering ? 'Nothing matches.' : 'No drinks yet.'}</p>
  {/if}
  {#each groups as g (g.date)}
    <h3>{dayLabel(g.date)} <span class="n">{g.items.length}</span></h3>
    <ul>
      {#each g.items as e (e.id)}
        <EntryRow entry={e} time={timeLabel(e)} label={describe(e)} detail={detail(e)} onedit={() => onedit(e)} ondelete={() => ondelete(e)} />
      {/each}
    </ul>
  {/each}
  {#if next}
    <button class="more" disabled={loading} onclick={() => loadList(true)}>{loading ? 'Loading…' : 'Show more'}</button>
  {/if}
</div>

<style>
  .history { flex: 1; overflow-y: auto; min-height: 0; padding-bottom: 16px; }
  .cal { background: var(--panel); border-radius: var(--radius); padding: 8px 10px 12px; }
  .cal-head { display: flex; align-items: center; justify-content: space-between; }
  h2 { font-size: 16px; margin: 0; }
  .muted { color: var(--muted); font-weight: 400; font-size: 14px; }
  .nav { min-width: 48px; min-height: 44px; font-size: 26px; color: var(--silver); }
  .nav:disabled { opacity: 0.25; }
  .grid { display: grid; grid-template-columns: repeat(7, 1fr); gap: 4px; }
  .wd { text-align: center; font-size: 12px; color: var(--muted); padding: 2px 0; }
  .day {
    aspect-ratio: 1; min-height: 40px; border-radius: 8px; position: relative; display: flex; align-items: center;
    justify-content: center; font-variant-numeric: tabular-nums; border: 2px solid transparent;
  }
  .day.today { border-color: var(--silver); }
  .day.sel { border-color: #fff; box-shadow: 0 0 0 2px var(--bg); }
  .day.future { opacity: 0.3; }
  .num { font-size: 14px; font-weight: 600; }
  .cnt { position: absolute; bottom: 2px; right: 4px; font-size: 10px; font-weight: 700; opacity: 0.9; }
  .bar { display: flex; gap: 8px; margin: 12px 0 4px; flex-wrap: wrap; }
  .pill { min-height: 40px; padding: 0 14px; border-radius: 99px; background: var(--panel-2); border: 1px solid var(--line); font-weight: 600; font-size: 14px; }
  .pill.on { background: var(--silver); color: #111; border-color: var(--silver); }
  .filters { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 8px; margin: 8px 0; }
  .filters input { grid-column: 1 / -1; }
  .filters label { display: flex; flex-direction: column; gap: 4px; font-size: 12px; color: var(--muted); }
  input, select {
    min-height: 44px; border-radius: 10px; border: 1px solid var(--line); background: var(--panel); color: var(--text);
    padding: 0 10px; font-size: 16px; width: 100%;
  }
  h3 { font-size: 13px; text-transform: uppercase; letter-spacing: 0.08em; color: var(--muted); margin: 18px 0 2px; }
  .n { color: var(--line); margin-left: 6px; }
  ul { list-style: none; margin: 0; padding: 0; }
  .empty, .note { color: var(--muted); text-align: center; margin: 18px 0; }
  .note { font-size: 14px; margin: 8px 0; }
  .more { width: 100%; min-height: 48px; margin-top: 12px; color: var(--silver); font-weight: 700; }
</style>
