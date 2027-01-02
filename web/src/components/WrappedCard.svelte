<script lang="ts">
  // One Wrapped card, drawn at a fixed 1080×1920. The story scales it to the
  // screen; sharing renders the same component (p = 1) to a PNG.
  import { RAMP, step } from '../lib/chart';
  import {
    clock, COLORS as C, ease, fade, FONT, H, hour12, longDate, money, MONTHS_LONG, num, shortDate, W, WEEKDAYS_LONG, wrap,
    type Card,
  } from '../lib/wrapped';

  let { card, year, final, sample = '', hide = false, p = 1 }: {
    card: Card; year: number; final: boolean; sample?: string; hide?: boolean; p?: number;
  } = $props();

  const d = $derived(card.data ?? {});
  const e = $derived(ease(p));
  const X = 96; // left margin
  const count = (v: number, digits = 0) => num(v * e, digits);
  const MONTH_INITIALS = 'JFMAMJJASOND';
  const WD = ['S', 'M', 'T', 'W', 'T', 'F', 'S'];
  const EMPTY_CELL = '#1f1f25';

  function where(x: { place?: string; location: string }) {
    return !hide && x.place ? x.place : x.location;
  }
  function heatMax(m: number[][]) {
    return Math.max(0, ...m.flat());
  }
  function spanText(s: { days: number; start?: string; end?: string }) {
    if (!s?.days) return '';
    return s.start === s.end ? shortDate(s.start!) : `${shortDate(s.start!)} – ${shortDate(s.end!)}`;
  }
  function caffeine(mg: number) {
    return mg >= 1000 ? { v: mg / 1000, unit: 'g', digits: 1 } : { v: mg, unit: 'mg', digits: 0 };
  }
  function stars(n: number) {
    return '★'.repeat(n) + '☆'.repeat(Math.max(0, 5 - n));
  }
  /** Font size that keeps a one-line text inside the card (bold glyphs ≈ 0.58 em wide). */
  function fit(text: string, base: number, width = 888) {
    return Math.min(base, Math.floor(width / (Math.max(1, text.length) * 0.58)));
  }
  const drinks = (n: number) => `${num(n)} ${n === 1 ? 'drink' : 'drinks'}`;
  const title = $derived(final ? `My ${year} in Diet Coke` : `My ${year} so far in Diet Coke`);
</script>

<svg viewBox={`0 0 ${W} ${H}`} font-family={FONT} role="img" aria-label={card.kind}>
  <defs>
    <linearGradient id="can" x1="0" x2="1">
      <stop offset="0" stop-color="#8e8e96" /><stop offset="0.35" stop-color="#f2f2f5" /><stop offset="0.7" stop-color="#b9b9c0" /><stop offset="1" stop-color="#6e6e76" />
    </linearGradient>
  </defs>
  <rect width={W} height={H} fill={C.bg} />
  <!-- Original red-and-silver ribbon, top right. -->
  <polygon points={`${W - 430},0 ${W - 300},0 ${W},300 ${W},430`} fill={C.red} />
  <polygon points={`${W - 250},0 ${W - 222},0 ${W},222 ${W},250`} fill={C.silver} opacity="0.8" />

  {#if sample}
    <rect x={X} y="150" width="330" height="70" rx="35" fill={C.red} />
    <text x={X + 165} y="197" text-anchor="middle" font-size="34" font-weight="800" fill={C.white} letter-spacing="3">SAMPLE DATA</text>
  {/if}

  {#snippet eyebrow(text: string, y = 380)}
    <text x={X} {y} font-size="44" font-weight="700" fill={C.muted} letter-spacing="6">{text.toUpperCase()}</text>
  {/snippet}
  {#snippet lines(text: string, max: number, y: number, size: number, fill: string, weight = 600, lh = 1.25)}
    {#each wrap(text, max) as line, i}
      <text x={X} y={y + i * size * lh} font-size={size} font-weight={weight} {fill}>{line}</text>
    {/each}
  {/snippet}
  {#snippet can(x: number, y: number, s: number, rot: number)}
    <g transform={`translate(${x} ${y}) rotate(${rot}) scale(${s})`}>
      <rect x="-150" y="-280" width="300" height="560" rx="46" fill="url(#can)" />
      <ellipse cx="0" cy="-272" rx="128" ry="22" fill="#5d5d65" />
      <polygon points="-150,-40 150,-110 150,40 -150,110" fill={C.red} />
      <polygon points="-150,130 150,60 150,74 -150,144" fill={C.silver} opacity="0.9" />
    </g>
  {/snippet}

  {#if card.kind === 'opening'}
    {@render can(780, 1400, 0.95 * (0.85 + 0.15 * e), -14)}
    <text x={X} y="620" font-size="120" font-weight="800" fill={C.white} opacity={fade(p, 0)}>Your</text>
    <text x={X - 8} y="900" font-size="300" font-weight="900" fill={C.red} opacity={fade(p, 0.1)}>{year}</text>
    <text x={X} y="1040" font-size="100" font-weight="800" fill={C.white} opacity={fade(p, 0.25)}>in Diet Coke</text>
    {#if !final}
      <text x={X} y="1150" font-size="60" font-weight="600" fill={C.silver} opacity={fade(p, 0.4)}>…so far</text>
    {/if}
    <text x={X} y="1640" font-size="44" fill={C.muted} opacity={fade(p, 0.5)}>Tap to begin</text>
  {:else if card.kind === 'empty'}
    {@render eyebrow(`${year}`)}
    {@render lines('No drinks logged yet.', 14, 700, 120, C.white, 800)}
    {@render lines('Log one and your story starts here.', 26, 1060, 60, C.silver, 500)}
  {:else if card.kind === 'total'}
    {@render eyebrow('You drank')}
    <text x={X - 10} y="760" font-size={fit(num(d.drinks), 330)} font-weight="900" fill={C.red}>{count(d.drinks)}</text>
    <text x={X} y="890" font-size="100" font-weight="800" fill={C.white}>{d.drinks === 1 ? 'Diet Coke' : 'Diet Cokes'}</text>
    <g opacity={fade(p, 0.5)}>
      {@render lines(`That's ${num(d.avg_per_day, 2)} a day, with at least one on ${d.days_with_drink} of ${d.elapsed_days} days.`, 28, 1100, 60, C.silver, 500)}
    </g>
  {:else if card.kind === 'volume'}
    {@render eyebrow('All together')}
    <text x={X - 6} y="700" font-size={fit(num(d.oz), 250)} font-weight="900" fill={C.red}>{count(d.oz)}</text>
    <text x={X} y="820" font-size="90" font-weight="800" fill={C.white}>fluid ounces</text>
    <text x={X} y="920" font-size="56" fill={C.silver}>≈ {num(d.cans)} twelve-ounce cans</text>
    <g opacity={fade(p, 0.4)}>
      {@render lines(`Enough to fill ${num(d.compare_count, d.compare_count < 10 ? 1 : 0)} ${d.compare_unit}.`, 24, 1130, 72, C.white, 700)}
      {@render lines(`Stacked up, those cans would stand ${num(d.stack_feet, 1)} feet tall.`, 30, 1400, 54, C.silver, 500)}
    </g>
  {:else if card.kind === 'first'}
    {@render eyebrow(`Your first of ${year}`)}
    <text x={X} y="700" font-size={fit(longDate(d.date), 170)} font-weight="900" fill={C.red}>{longDate(d.date)}</text>
    {#if d.minute !== null && d.minute !== undefined}
      <text x={X} y="830" font-size="80" font-weight="700" fill={C.white} opacity={fade(p, 0.2)}>at {clock(d.minute)}</text>
    {/if}
    <g opacity={fade(p, 0.4)}>
      {@render lines(`${d.vessel} · ${d.variety}`, 26, 1040, 70, C.white, 700)}
      {@render lines(where(d), 28, 1240, 64, C.silver, 500)}
    </g>
  {:else if card.kind === 'vessel'}
    {@render eyebrow('Your vessel of choice')}
    {@render lines(d.top.name, 11, 700, 140, C.red, 900, 1.1)}
    <g opacity={fade(p, 0.3)}>
      <text x={X} y="1120" font-size="72" font-weight="700" fill={C.white}>{drinks(d.top.count)} · {Math.round(d.top.share * 100)}%</text>
      <rect x={X} y="1180" width="888" height="36" rx="18" fill={EMPTY_CELL} />
      <rect x={X} y="1180" width={Math.max(36, 888 * d.top.share * e)} height="36" rx="18" fill={C.red} />
      {#if d.runner_up}
        {@render lines(`Runner-up: ${d.runner_up.name}, ${drinks(d.runner_up.count)}.`, 30, 1380, 54, C.silver, 500)}
      {/if}
      <text x={X} y="1600" font-size="48" fill={C.muted}>{d.kinds} {d.kinds === 1 ? 'vessel' : 'different vessels'} this year</text>
    </g>
  {:else if card.kind === 'flavors'}
    {@render eyebrow('Flavor split')}
    {#each d.varieties.slice(0, 5) as v, i}
      <g opacity={fade(p, 0.08 * i)}>
        <text x={X} y={560 + i * 170} font-size="58" font-weight="700" fill={C.white}>{v.name}</text>
        <text x={W - X} y={560 + i * 170} font-size="58" font-weight="700" fill={C.silver} text-anchor="end">{Math.round(v.share * 100)}%</text>
        <rect x={X} y={590 + i * 170} width="888" height="30" rx="15" fill={EMPTY_CELL} />
        <rect x={X} y={590 + i * 170} width={Math.max(30, 888 * v.share * e)} height="30" rx="15" fill={v.color || C.silver} />
      </g>
    {/each}
    {#if d.rarest}
      <g opacity={fade(p, 0.5)}>
        {@render lines(`Rarest pick: ${d.rarest.name}, just ${d.rarest.count === 1 ? 'once' : `${d.rarest.count} times`}.`, 28, 1560, 60, C.white, 700)}
      </g>
    {/if}
  {:else if card.kind === 'places'}
    {@render eyebrow('Home vs. out')}
    <text x={X} y="640" font-size="170" font-weight="900" fill={C.silver}>{Math.round(d.home_share * 100 * e)}%</text>
    <text x={X} y="720" font-size="56" fill={C.muted}>at home · {num(d.home)}</text>
    <text x={W - X} y="640" font-size="170" font-weight="900" fill={C.red} text-anchor="end">{Math.round((1 - d.home_share) * 100 * e)}%</text>
    <text x={W - X} y="720" font-size="56" fill={C.muted} text-anchor="end">out · {num(d.out)}</text>
    <rect x={X} y="780" width={Math.max(0, 888 * d.home_share - 4)} height="60" rx="30" fill={C.silver} />
    <rect x={X + 888 * d.home_share + 4} y="780" width={Math.max(0, 888 * (1 - d.home_share) - 4)} height="60" rx="30" fill={C.red} />
    {#if d.top_places?.length}
      <g opacity={fade(p, 0.35)}>
        <text x={X} y="1040" font-size="44" font-weight="700" fill={C.muted} letter-spacing="6">TOP SPOTS</text>
        {#if hide}
          <text x={X} y="1160" font-size="60" fill={C.silver}>Hidden for sharing</text>
        {:else}
          {#each d.top_places as pl, i}
            <text x={X} y={1170 + i * 140} font-size="66" font-weight="800" fill={C.red}>{i + 1}</text>
            <text x={X + 80} y={1170 + i * 140} font-size="66" font-weight="700" fill={C.white}>{pl.name.length > 20 ? pl.name.slice(0, 19) + '…' : pl.name}</text>
            <text x={W - X} y={1170 + i * 140} font-size="52" fill={C.muted} text-anchor="end">{pl.count}</text>
          {/each}
        {/if}
      </g>
    {/if}
  {:else if card.kind === 'peak'}
    {@render eyebrow('Peak hour')}
    <text x={X - 6} y="640" font-size="230" font-weight="900" fill={C.red}>{hour12(d.hour)}</text>
    <text x={X} y="740" font-size="60" fill={C.white}>{drinks(d.count)} landed in that hour</text>
    <g opacity={fade(p, 0.25)}>
      {#each d.heatmap as row, wd}
        <text x={X} y={930 + wd * 64 + 40} font-size="34" fill={C.muted}>{WD[wd]}</text>
        {#each row as n, h}
          <rect x={150 + h * 35.5} y={930 + wd * 64} width="31.5" height="58" rx="6"
            fill={step(n, heatMax(d.heatmap)) < 0 ? EMPTY_CELL : RAMP[step(n, heatMax(d.heatmap))]} />
        {/each}
      {/each}
      {#each [0, 6, 12, 18] as h}
        <text x={150 + h * 35.5} y="1410" font-size="32" fill={C.muted}>{hour12(h)}</text>
      {/each}
      <text x={X} y="1480" font-size="32" fill={C.muted}>Each square is one hour of the week; brighter means more drinks.</text>
    </g>
    <g opacity={fade(p, 0.5)}>
      {@render lines(`${WEEKDAYS_LONG[d.weekday]}s were your biggest day of the week.`, 28, 1620, 58, C.white, 700)}
    </g>
  {:else if card.kind === 'records'}
    {@render eyebrow('Biggest day')}
    <text x={X - 6} y="620" font-size="220" font-weight="900" fill={C.red}>{count(d.biggest_day.count)}</text>
    <text x={X} y="720" font-size="66" fill={C.white}>{d.biggest_day.count === 1 ? 'drink' : 'drinks'} on {longDate(d.biggest_day.date)}</text>
    {#if d.busiest_month}
      <g opacity={fade(p, 0.3)}>
        {@render eyebrow('Busiest month', 960)}
        <text x={X} y="1090" font-size="110" font-weight="900" fill={C.white}>{MONTHS_LONG[Number(d.busiest_month.date.slice(5, 7)) - 1]}</text>
        <text x={X} y="1170" font-size="56" fill={C.silver}>{drinks(d.busiest_month.count)}</text>
        {#each d.per_month as m, i}
          {@const mx = Math.max(1, ...d.per_month)}
          {@const h = (300 * m * e) / mx}
          <rect x={X + i * 74} y={1560 - h} width="60" height={Math.max(h, 2)} rx="6"
            fill={i === Number(d.busiest_month.date.slice(5, 7)) - 1 ? C.red : '#3a3a42'} />
          <text x={X + i * 74 + 30} y="1620" font-size="34" fill={C.muted} text-anchor="middle">{MONTH_INITIALS[i]}</text>
        {/each}
      </g>
    {/if}
  {:else if card.kind === 'streaks'}
    {@render eyebrow('Longest streak')}
    <text x={X - 6} y="620" font-size="230" font-weight="900" fill={C.red}>{count(d.longest.days)}</text>
    <text x={X} y="720" font-size="70" font-weight="700" fill={C.white}>days in a row</text>
    <text x={X} y="800" font-size="52" fill={C.muted}>{spanText(d.longest)}</text>
    <g opacity={fade(p, 0.35)}>
      {@render eyebrow('Longest dry spell', 1000)}
      <text x={X} y="1140" font-size="130" font-weight="900" fill={C.silver}>{d.dry.days} {d.dry.days === 1 ? 'day' : 'days'}</text>
      <text x={X} y="1220" font-size="52" fill={C.muted}>{d.dry.days ? spanText(d.dry) : 'Not a single day off'}</text>
    </g>
    {#if d.current}
      <g opacity={fade(p, 0.55)}>
        <text x={X} y="1460" font-size="60" font-weight="700" fill={C.white}>Current streak: {d.current.days} {d.current.days === 1 ? 'day' : 'days'} and counting</text>
      </g>
    {/if}
  {:else if card.kind === 'caffeine'}
    {@const cf = caffeine(d.mg)}
    {@render eyebrow('Caffeine')}
    <text x={X - 6} y="700" font-size={fit(num(cf.v, cf.digits) + 'mg', 260)} font-weight="900" fill={C.red}>{count(cf.v, cf.digits)}<tspan font-size="120" dx="20">{cf.unit}</tspan></text>
    <text x={X} y="820" font-size="70" font-weight="700" fill={C.white}>of caffeine, all told</text>
    <g opacity={fade(p, 0.4)}>
      {@render lines(`About what's in ${num(d.coffee_cups)} cups of coffee (at ${d.mg_per_cup} mg per 8 oz cup).`, 28, 1060, 60, C.silver, 500)}
      {#if d.caffeine_free}
        {@render lines(d.caffeine_free === 1 ? 'One of your drinks was caffeine free.' : `${d.caffeine_free} of your drinks were caffeine free.`, 30, 1400, 54, C.muted, 500)}
      {/if}
    </g>
  {:else if card.kind === 'money'}
    {@render eyebrow('Money')}
    {#if hide}
      <text x={X} y="680" font-size="110" font-weight="900" fill={C.silver}>Spending hidden</text>
    {:else}
      <text x={X - 6} y="680" font-size={fit(money(d.cost_cents), 220)} font-weight="900" fill={C.red}>{money(d.cost_cents * e)}</text>
      <g opacity={fade(p, 0.3)}>
        {@render lines(`Across the ${d.cost_known} of ${d.drinks} drinks that had a price: about ${money(d.avg_cents)} each.`, 28, 820, 58, C.silver, 500)}
      </g>
    {/if}
    <g opacity={fade(p, 0.5)}>
      {@render eyebrow('Refills claimed', 1240)}
      <text x={X} y="1420" font-size="180" font-weight="900" fill={C.white}>{d.refills}</text>
      <text x={X} y="1510" font-size="54" fill={C.muted}>{d.refills ? 'free top-ups, well earned' : 'no refills this time'}</text>
    </g>
  {:else if card.kind === 'occasions'}
    {@render eyebrow('Your drink had a job')}
    {@render lines(d.top.name, 13, 680, 120, C.red, 900, 1.1)}
    <text x={X} y="1000" font-size="58" fill={C.white}>{Math.round(d.top.share * 100)}% of the {d.tagged} drinks you tagged</text>
    <g opacity={fade(p, 0.35)}>
      {#each d.occasions.slice(1) as o, i}
        <text x={X} y={1200 + i * 120} font-size="60" font-weight="700" fill={C.silver}>{o.name}</text>
        <text x={W - X} y={1200 + i * 120} font-size="60" fill={C.muted} text-anchor="end">{Math.round(o.share * 100)}%</text>
      {/each}
    </g>
  {:else if card.kind === 'best'}
    {@render eyebrow('Best of the year')}
    <text x={X} y="600" font-size="120" fill={C.red} letter-spacing="10">{stars(d.best.rating)}</text>
    {#if d.best.note}
      {@render lines(`“${d.best.note}”`, 20, 800, 90, C.white, 800, 1.2)}
    {:else}
      {@render lines('Rated top marks.', 20, 800, 90, C.white, 800)}
    {/if}
    <g opacity={fade(p, 0.35)}>
      {@render lines(`${longDate(d.best.date)} · ${d.best.vessel} · ${where(d.best)}`, 30, 1300, 54, C.silver, 500)}
      {#if d.avg_rating}
        <text x={X} y="1560" font-size="52" fill={C.muted}>Average rating {num(d.avg_rating, 1)} from {d.ratings} ratings</text>
      {/if}
    </g>
  {:else if card.kind === 'persona'}
    {@render eyebrow('Your Diet Coke persona')}
    {@render lines(card.data.name, 11, 700, 140, C.red, 900, 1.1)}
    <g opacity={fade(p, 0.35)}>
      {@render lines(card.data.reason, 28, 1120, 62, C.white, 600)}
      {#if card.data.runners_up?.length}
        {@render lines(`Also in the running: ${card.data.runners_up.join(', ')}.`, 32, 1520, 48, C.muted, 500)}
      {/if}
    </g>
  {:else if card.kind === 'summary'}
    {@render can(880, 520, 0.55, 12)}
    <text x={X} y="330" font-size="48" font-weight="700" fill={C.muted} letter-spacing="6">{title.toUpperCase()}</text>
    <text x={X - 8} y="600" font-size={fit(num(d.drinks), 280, 700)} font-weight="900" fill={C.red}>{count(d.drinks)}</text>
    <text x={X} y="700" font-size="80" font-weight="800" fill={C.white}>{d.drinks === 1 ? 'Diet Coke' : 'Diet Cokes'}</text>
    {@const tiles = [
      ['Fluid ounces', num(d.oz)],
      ['Longest streak', `${d.longest_streak} ${d.longest_streak === 1 ? 'day' : 'days'}`],
      ['Go-to vessel', d.vessel],
      ['Top flavor', d.variety],
      ...(d.peak_hour !== undefined ? [['Peak hour', hour12(d.peak_hour)]] : []),
      ...(d.place && !hide ? [['Top spot', d.place]] : []),
    ].filter((t) => t[1])}
    {#each tiles as t, i}
      <g opacity={fade(p, 0.15 + i * 0.06)}>
        <rect x={X + (i % 2) * 456} y={800 + Math.floor(i / 2) * 250} width="432" height="226" rx="32" fill={C.panel} />
        <text x={X + (i % 2) * 456 + 36} y={870 + Math.floor(i / 2) * 250} font-size="36" fill={C.muted}>{t[0]}</text>
        {#each wrap(String(t[1]), 14).slice(0, 2) as line, j}
          <text x={X + (i % 2) * 456 + 36} y={946 + Math.floor(i / 2) * 250 + j * 60} font-size="54" font-weight="800" fill={C.white}>{line}</text>
        {/each}
      </g>
    {/each}
    {#if d.persona}
      <g opacity={fade(p, 0.5)}>
        <text x={X} y={800 + Math.ceil(tiles.length / 2) * 250 + 80} font-size="44" fill={C.muted}>Persona</text>
        <text x={X} y={800 + Math.ceil(tiles.length / 2) * 250 + 160} font-size="76" font-weight="900" fill={C.red}>{d.persona}</text>
      </g>
    {/if}
  {/if}

  {#if card.kind !== 'summary' && card.kind !== 'opening'}
    <text x={X} y="1840" font-size="34" font-weight="600" fill={C.muted} letter-spacing="3">{title.toUpperCase()}</text>
  {/if}
</svg>

<style>
  svg { display: block; width: 100%; height: 100%; }
</style>
