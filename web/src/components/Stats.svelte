<script lang="ts">
  import { untrack } from 'svelte';
  import { api } from '../lib/api';
  import { kv } from '../lib/idb';
  import { BAR, fill, hourLabel, MONTHS, oz, RAMP, WEEKDAYS } from '../lib/chart';
  import { SAMPLES, type Wrapped as Story } from '../lib/wrapped';
  import Wrapped from './Wrapped.svelte';

  interface Span { days: number; start?: string; end?: string }
  interface Slice { id?: number; name: string; count: number; volume_ml: number; share: number }
  interface DayCount { date: string; count: number }
  interface S {
    year: number; from: string; to: string; today: string; elapsed_days: number; final: boolean;
    drinks: number; days_with_drink: number; avg_per_day: number; avg_per_drink_day: number; volume_ml: number;
    caffeine_mg: number; cost_cents: number; cost_known: number; refills: number; timed_drinks: number;
    current_streak: Span; longest_streak: Span; longest_dry: Span; biggest_day: DayCount | null; busiest_month: DayCount | null;
    per_day: DayCount[]; per_month: number[]; per_week: DayCount[]; heatmap: number[][]; peak_hour: { hour: number; count: number } | null;
    vessels: Slice[]; varieties: Slice[]; locations: Slice[]; places: Slice[]; occasions: Slice[];
    home: number; out: number; ratings: number; avg_rating: number | null;
  }

  let { today, refreshKey }: { today: string; refreshKey: number } = $props();

  let year = $state(Number(untrack(() => today).slice(0, 4)));
  let years = $state<number[]>([]);
  let s = $state<S | null>(null);
  let asOf = $state<string | null>(null); // set when showing a cached copy
  let error = $state('');
  let period = $state<'week' | 'month'>('week');
  let tip = $state<string | null>(null);
  let tables = $state(false);

  // Wrapped: the real story for the selected year, or a sample built from generated data.
  let story = $state<Story | null>(null);
  let opening = $state('');
  let storyError = $state('');
  async function play(sample = '') {
    opening = sample || 'real';
    storyError = '';
    const key = `wrapped-${year}`;
    const res = await api<Story>(`/api/wrapped/${year}${sample ? `?sample=${sample}` : ''}`);
    if (res.kind === 'ok') {
      story = res.data;
      if (!sample) await kv.set(key, res.data);
    } else if (!sample && (await kv.get<Story>(key))) {
      story = (await kv.get<Story>(key))!; // offline: the last copy
    } else {
      storyError = res.kind === 'auth' ? 'Sign in to play Wrapped.' : 'Wrapped needs a connection.';
    }
    opening = '';
  }

  async function load() {
    const key = `stats-${year}`;
    const res = await api<{ stats: S; years: number[] }>(`/api/stats?year=${year}`);
    if (res.kind === 'ok') {
      // Cache the plain server data (not the reactive copies) for offline use.
      // Always offer this year and the one being viewed, even before they have drinks.
      const ys = [...new Set([Number(today.slice(0, 4)), year, ...res.data.years])].sort((a, b) => b - a);
      await kv.set(key, { at: new Date().toISOString(), stats: res.data.stats, years: ys });
      s = res.data.stats;
      years = ys;
      asOf = null;
      error = '';
    } else {
      const cached = await kv.get<{ at: string; stats: S; years: number[] }>(key);
      if (cached) {
        s = cached.stats;
        years = cached.years;
        asOf = new Date(cached.at).toLocaleString([], { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });
      } else {
        error = res.kind === 'auth' ? 'Sign in to see stats.' : 'Stats need a connection the first time.';
      }
    }
  }
  $effect(() => { void [year, refreshKey]; void load(); });

  const fmt = (n: number) => n.toLocaleString();
  const money = (c: number) => (c / 100).toLocaleString([], { style: 'currency', currency: 'USD' });
  function date(d?: string) {
    if (!d) return '';
    const [y, m, dd] = d.split('-').map(Number);
    return new Date(y, m - 1, dd).toLocaleDateString([], { month: 'short', day: 'numeric' });
  }
  const spanText = (sp: Span) => (sp.days ? (sp.start === sp.end ? date(sp.start) : `${date(sp.start)} – ${date(sp.end)}`) : '');

  // Bars for the selected period.
  const bars = $derived.by(() => {
    if (!s) return [] as { label: string; long: string; n: number }[];
    if (period === 'month') {
      const lastMonth = s.final ? 11 : Number(s.to.slice(5, 7)) - 1;
      return s.per_month.slice(0, lastMonth + 1).map((n, i) => ({ label: MONTHS[i][0], long: `${MONTHS[i]} ${s!.year}`, n }));
    }
    return s.per_week.map((w) => ({ label: '', long: `Week of ${date(w.date)}`, n: w.count }));
  });
  const barMax = $derived(Math.max(1, ...bars.map((b) => b.n)));
  const heatMax = $derived(s ? Math.max(0, ...s.heatmap.flat()) : 0);

  // Bar chart geometry (SVG user units = CSS px at this width).
  const W = 340, H = 140, PAD_B = 18;
  const bw = $derived(bars.length ? W / bars.length : W);
</script>

<div class="stats">
  {#if years.length > 1}
    <div class="years" role="radiogroup" aria-label="Year">
      {#each years as y}<button role="radio" aria-checked={y === year} class:on={y === year} onclick={() => (year = y)}>{y}</button>{/each}
    </div>
  {/if}

  <section class="wrapped-entry" aria-label="Wrapped">
    <button class="play" onclick={() => play()} disabled={!!opening}>
      <span class="tri" aria-hidden="true">▶</span>
      {opening === 'real' ? 'Loading…' : `Play ${year}${s && !s.final ? ' so far' : ''} Wrapped`}
    </button>
    <div class="samples">
      <span>Try a sample:</span>
      {#each SAMPLES as x}
        <button onclick={() => play(x.kind)} disabled={!!opening}>{opening === x.kind ? '…' : x.label}</button>
      {/each}
    </div>
    {#if storyError}<p class="note">{storyError}</p>{/if}
  </section>

  {#if error}<p class="empty">{error}</p>{/if}
  {#if asOf}<p class="note">Offline: stats as of {asOf}.</p>{/if}

  {#if s}
    <h2 class="title">{s.final ? `Your ${s.year}` : `${s.year} so far`}</h2>
    {#if s.drinks === 0}
      <p class="empty">No drinks logged for {s.year} yet.</p>
    {:else}
      <section class="tiles" aria-label="Totals">
        <div class="tile hero"><strong>{fmt(s.drinks)}</strong><span>drinks · {s.avg_per_day} a day</span></div>
        <div class="tile"><strong>{fmt(oz(s.volume_ml))} oz</strong><span>≈ {fmt(Math.round(s.volume_ml / 355))} cans</span></div>
        <div class="tile"><strong>{s.caffeine_mg >= 1000 ? `${(s.caffeine_mg / 1000).toFixed(1)} g` : `${Math.round(s.caffeine_mg)} mg`}</strong><span>caffeine</span></div>
        <div class="tile">
          <strong>{money(s.cost_cents)}</strong>
          <span>spent · {s.cost_known} of {s.drinks} had a cost</span>
        </div>
        <div class="tile"><strong>{fmt(s.refills)}</strong><span>refill{s.refills === 1 ? '' : 's'} claimed</span></div>
        <div class="tile"><strong>{s.days_with_drink}</strong><span>of {s.elapsed_days} days with a Diet Coke</span></div>
      </section>

      <section class="cards" aria-label="Streaks and records">
        {#if !s.final}
          <div class="card"><span>Current streak</span><strong>{s.current_streak.days} day{s.current_streak.days === 1 ? '' : 's'}</strong><small>{spanText(s.current_streak)}</small></div>
        {/if}
        <div class="card"><span>Longest streak</span><strong>{s.longest_streak.days} day{s.longest_streak.days === 1 ? '' : 's'}</strong><small>{spanText(s.longest_streak)}</small></div>
        <div class="card"><span>Longest dry spell</span><strong>{s.longest_dry.days} day{s.longest_dry.days === 1 ? '' : 's'}</strong><small>{spanText(s.longest_dry)}</small></div>
        {#if s.biggest_day}<div class="card"><span>Biggest day</span><strong>{s.biggest_day.count} drinks</strong><small>{date(s.biggest_day.date)}</small></div>{/if}
        {#if s.peak_hour}<div class="card"><span>Peak hour</span><strong>{hourLabel(s.peak_hour.hour)}</strong><small>{s.peak_hour.count} drinks</small></div>{/if}
        {#if s.avg_rating}<div class="card"><span>Average rating</span><strong>{s.avg_rating} ★</strong><small>{s.ratings} rated</small></div>{/if}
      </section>

      <section class="chart" aria-labelledby="per-title">
        <div class="chart-head">
          <h3 id="per-title">Drinks per {period}</h3>
          <div class="seg" role="radiogroup" aria-label="Period">
            <button role="radio" aria-checked={period === 'week'} class:on={period === 'week'} onclick={() => { period = 'week'; tip = null; }}>Week</button>
            <button role="radio" aria-checked={period === 'month'} class:on={period === 'month'} onclick={() => { period = 'month'; tip = null; }}>Month</button>
          </div>
        </div>
        <p class="tip" aria-live="polite">{tip ?? 'Tap a bar for its count.'}</p>
        <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={`Drinks per ${period}, highest ${barMax}`}>
          <line x1="0" x2={W} y1={H - PAD_B} y2={H - PAD_B} stroke="var(--line)" />
          {#each bars as b, i}
            {@const h = ((H - PAD_B - 14) * b.n) / barMax}
            {@const x = i * bw}
            <!-- 2px surface gap between bars; ends rounded; anchored to the baseline -->
            <rect x={x + 1} y={H - PAD_B - h} width={Math.max(1, bw - 2)} height={h} rx={Math.min(4, (bw - 2) / 2)} fill={BAR}
              opacity={tip && !tip.startsWith(b.long) ? 0.55 : 1} />
            <rect class="hit" x={x} y="0" width={bw} height={H} fill="transparent"
              role="button" tabindex="0" aria-label={`${b.long}: ${b.n}`}
              onclick={() => (tip = `${b.long}: ${b.n} drink${b.n === 1 ? '' : 's'}`)}
              onkeydown={(e) => e.key === 'Enter' && (tip = `${b.long}: ${b.n}`)} />
            {#if b.label}<text x={x + bw / 2} y={H - 4} text-anchor="middle" class="axis">{b.label}</text>{/if}
          {/each}
          <text x={W} y="10" text-anchor="end" class="axis">{barMax}</text>
        </svg>
      </section>

      {#if s.peak_hour}
        <section class="chart" aria-labelledby="heat-title">
          <h3 id="heat-title">When you drink</h3>
          <p class="tip" aria-live="polite">{tip?.includes('·') ? tip : 'Tap a square. Drinks with an unknown time are left out.'}</p>
          <div class="heat" role="grid" aria-label="Drinks by weekday and hour">
            <span></span>
            {#each Array(24) as _, h}<span class="hh" aria-hidden="true">{h % 6 === 0 ? hourLabel(h).replace(' ', '') : ''}</span>{/each}
            {#each s.heatmap as row, wd}
              <span class="wdl">{WEEKDAYS[wd][0]}</span>
              {#each row as n, h}
                <button class="cell" style:background={fill(n, heatMax)} aria-label={`${WEEKDAYS[wd]} ${hourLabel(h)}: ${n}`}
                  onclick={() => (tip = `${WEEKDAYS[wd]} · ${hourLabel(h)}: ${n} drink${n === 1 ? '' : 's'}`)}></button>
              {/each}
            {/each}
          </div>
          <div class="legend" aria-hidden="true">
            <span>fewer</span>{#each RAMP as c}<i style:background={c}></i>{/each}<span>more</span>
          </div>
        </section>
      {/if}

      {@render split('Vessels', s.vessels)}
      {@render split('Varieties', s.varieties)}
      {@render split('Where', s.locations, `${s.home} at home · ${s.out} out`)}
      {#if s.places.length}{@render split('Top places', s.places)}{/if}
      {#if s.occasions.length}{@render split('Occasions', s.occasions)}{/if}

      <button class="link" aria-expanded={tables} onclick={() => (tables = !tables)}>{tables ? 'Hide' : 'Show'} numbers as tables</button>
      {#if tables}
        <table>
          <caption>Drinks per month</caption>
          <thead><tr><th>Month</th><th>Drinks</th></tr></thead>
          <tbody>{#each s.per_month as n, i}<tr><td>{MONTHS[i]}</td><td>{n}</td></tr>{/each}</tbody>
        </table>
        <table>
          <caption>Drinks by hour</caption>
          <thead><tr><th>Hour</th>{#each WEEKDAYS as w}<th>{w}</th>{/each}</tr></thead>
          <tbody>
            {#each Array(24) as _, h}
              <tr><td>{hourLabel(h)}</td>{#each WEEKDAYS as _w, wd}<td>{s.heatmap[wd][h]}</td>{/each}</tr>
            {/each}
          </tbody>
        </table>
      {/if}
      <p class="foot">Counted {date(s.from)} – {date(s.to)}. Averages use only days that have passed since tracking started.</p>
    {/if}
  {/if}
</div>

{#if story}
  <Wrapped {story} onclose={() => (story = null)} />
{/if}

{#snippet split(title: string, items: Slice[], sub?: string)}
  {@const max = Math.max(1, ...items.map((x) => x.count))}
  <section class="chart" aria-label={title}>
    <h3>{title}{#if sub}<span class="sub">&nbsp;· {sub}</span>{/if}</h3>
    <ul class="split">
      {#each items.slice(0, 8) as it (it.name)}
        <li>
          <span class="lbl">{it.name}</span>
          <span class="track"><span class="fillbar" style:width={`${(it.count / max) * 100}%`}></span></span>
          <span class="val">{it.count}<small>&nbsp;· {Math.round(it.share * 100)}%</small></span>
        </li>
      {/each}
    </ul>
  </section>
{/snippet}

<style>
  .stats { flex: 1; overflow-y: auto; min-height: 0; padding-bottom: 24px; }
  .title { font-size: 22px; margin: 4px 0 12px; }
  .wrapped-entry { margin: 4px 0 16px; }
  .play {
    width: 100%; min-height: 60px; border-radius: 16px; background: var(--red); color: #fff; font-size: 19px; font-weight: 800;
    display: flex; align-items: center; justify-content: center; gap: 10px;
  }
  .play:disabled { opacity: 0.6; }
  .tri { font-size: 16px; }
  .samples { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-top: 8px; font-size: 13px; color: var(--muted); }
  .samples button { min-height: 36px; padding: 0 12px; border-radius: 99px; background: var(--panel-2); border: 1px solid var(--line); font-size: 13px; font-weight: 600; color: var(--text); }
  .years { display: flex; gap: 8px; margin-bottom: 8px; }
  .years button, .seg button { min-height: 40px; padding: 0 14px; border-radius: 99px; background: var(--panel-2); font-weight: 600; font-size: 14px; }
  .years button.on, .seg button.on { background: var(--silver); color: #111; }
  .tiles { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
  .tile { background: var(--panel); border-radius: 14px; padding: 12px 14px; display: flex; flex-direction: column; gap: 2px; }
  .tile strong { font-size: 24px; font-weight: 800; font-variant-numeric: tabular-nums; }
  .tile.hero { grid-column: 1 / -1; }
  .tile.hero strong { font-size: 48px; color: var(--red); line-height: 1.05; }
  .tile span { color: var(--muted); font-size: 13px; }
  .cards { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; margin-top: 8px; }
  .card { border: 1px solid var(--line); border-radius: 14px; padding: 10px 12px; display: flex; flex-direction: column; }
  .card span { color: var(--muted); font-size: 12px; text-transform: uppercase; letter-spacing: 0.06em; }
  .card strong { font-size: 20px; margin-top: 2px; }
  .card small { color: var(--muted); font-size: 13px; min-height: 1em; }
  .chart { margin-top: 22px; }
  .chart-head { display: flex; justify-content: space-between; align-items: center; }
  .seg { display: flex; gap: 6px; }
  h3 { font-size: 13px; text-transform: uppercase; letter-spacing: 0.08em; color: var(--muted); margin: 0 0 6px; }
  .sub { text-transform: none; letter-spacing: 0; }
  .tip { color: var(--text); font-size: 14px; margin: 4px 0 8px; min-height: 1.3em; }
  svg { width: 100%; height: auto; display: block; overflow: visible; }
  .axis { fill: var(--muted); font-size: 10px; }
  .hit { cursor: pointer; outline: none; }
  .heat { display: grid; grid-template-columns: 16px repeat(24, minmax(0, 1fr)); gap: 2px; align-items: center; }
  .hh { font-size: 9px; color: var(--muted); white-space: nowrap; overflow: visible; width: 0; }
  .wdl { font-size: 11px; color: var(--muted); }
  .cell { aspect-ratio: 0.8; border-radius: 3px; min-width: 0; padding: 0; }
  .legend { display: flex; align-items: center; gap: 3px; margin-top: 8px; font-size: 12px; color: var(--muted); }
  .legend i { width: 18px; height: 10px; border-radius: 2px; }
  .legend span { margin: 0 4px; }
  .split { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 6px; }
  .split li { display: grid; grid-template-columns: 38% 1fr 76px; gap: 8px; align-items: center; min-height: 28px; }
  .lbl { font-size: 14px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .track { height: 10px; background: var(--panel); border-radius: 4px; overflow: hidden; }
  .fillbar { display: block; height: 100%; background: var(--red); border-radius: 0 4px 4px 0; }
  .val { font-size: 14px; font-variant-numeric: tabular-nums; text-align: right; white-space: nowrap; }
  .val small { color: var(--muted); }
  .link { min-height: 48px; color: var(--silver); font-weight: 600; margin-top: 16px; }
  table { width: 100%; border-collapse: collapse; margin: 8px 0 16px; font-size: 13px; font-variant-numeric: tabular-nums; }
  caption { text-align: left; color: var(--muted); padding: 4px 0; }
  th, td { border-bottom: 1px solid var(--line); padding: 4px; text-align: right; }
  th:first-child, td:first-child { text-align: left; }
  .empty, .note { color: var(--muted); text-align: center; margin: 18px 0; }
  .note { font-size: 14px; margin: 4px 0; }
  .foot { color: var(--muted); font-size: 12px; margin-top: 16px; }
</style>
