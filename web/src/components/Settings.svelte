<script lang="ts">
  import Chips from './Chips.svelte';
  import ImportData from './ImportData.svelte';
  import Reminders from './Reminders.svelte';
  import { api } from '../lib/api';
  import type { Bootstrap, Option, Preset, Variety, Vessel } from '../lib/types';
  import { formatMoney, mlToOz, parseMoney } from '../lib/zoned';

  let { boot, tz, onclose, onchanged }: {
    boot: Bootstrap; tz: string; onclose: () => void; onchanged: () => Promise<void>;
  } = $props();

  type Kind = 'presets' | 'vessels' | 'varieties' | 'locations' | 'occasions';
  let tab = $state<'presets' | 'drinks' | 'places' | 'reminders' | 'data'>('presets');
  let message = $state('');
  let busy = $state(false);
  let showArchived = $state(false);

  const o = $derived(boot.options);
  const ML_PER_OZ = 29.5735;

  async function call(kind: Kind, method: 'POST' | 'PUT' | 'DELETE', item?: { id?: number; [k: string]: unknown }, id?: number): Promise<boolean> {
    busy = true;
    message = '';
    const path = method === 'POST' ? `/api/${kind}` : `/api/${kind}/${id ?? item?.id}`;
    const res = await api<{ archived?: boolean }>(path, { method, body: item ? JSON.stringify(item) : undefined });
    busy = false;
    if (res.kind === 'ok') {
      if (method === 'DELETE') message = res.data.archived ? 'Archived: it is used by past drinks, so it stays in history.' : 'Deleted.';
      await onchanged();
      return true;
    }
    message = res.kind === 'rejected' ? res.message : res.kind === 'auth' ? 'Sign in again to change settings.' : "Couldn't reach the server. Settings need a connection.";
    return false;
  }

  // ----- generic editor state -----
  let editing = $state<{ kind: Kind; draft: any } | null>(null);

  function edit(kind: Kind, item: any) {
    editing = { kind, draft: structuredClone($state.snapshot(item)) };
    if (kind === 'varieties') editing.draft._per12 = String(Math.round(item.caffeine_mg_per_100ml * 3.55));
    if (kind === 'presets') editing.draft._cost = formatMoney(item.cost_cents);
    if (kind === 'vessels') editing.draft.sizes = item.sizes.map((s: any) => ({ label: s.label, _oz: mlToOz(s.ml) }));
  }

  function newItem(kind: Kind) {
    const blank: Record<Kind, any> = {
      presets: { name: '', vessel_id: o.vessels[0].id, variety_id: o.varieties[0].id, location_id: o.locations[0].id, place: null,
        volume_ml: o.vessels[0].sizes[0].ml, cost_cents: null, pinned: true, archived: false, sort_order: 0 },
      vessels: { name: '', icon: '', sizes: [{ label: '12 oz', ml: 355 }], default_size: 0, archived: false, sort_order: 0 },
      varieties: { name: '', color: '#c8c8cc', caffeine_mg_per_100ml: 12.96, archived: false, sort_order: 0 },
      locations: { name: '', icon: '', archived: false, sort_order: 0 },
      occasions: { name: '', icon: '', archived: false, sort_order: 0 },
    };
    edit(kind, blank[kind]);
  }

  async function saveEditing() {
    if (!editing) return;
    const { kind } = editing;
    const d = { ...editing.draft };
    if (kind === 'varieties') {
      const per12 = Number(d._per12);
      if (!Number.isFinite(per12) || per12 < 0) { message = 'Caffeine should be a number of mg.'; return; }
      d.caffeine_mg_per_100ml = Math.round((per12 / 3.55) * 100) / 100;
    }
    if (kind === 'presets') {
      const c = parseMoney(d._cost ?? '');
      if (c === undefined) { message = 'Cost should be an amount like 2.49.'; return; }
      d.cost_cents = c;
      if (d.place === '') d.place = null;
    }
    if (kind === 'vessels') {
      const sizes = [];
      for (const s of d.sizes) {
        const oz = Number(s._oz);
        if (!s.label?.trim() || !Number.isFinite(oz) || oz <= 0) { message = 'Each size needs a label and ounces.'; return; }
        sizes.push({ label: s.label.trim(), ml: Math.round(oz * ML_PER_OZ) });
      }
      d.sizes = sizes;
    }
    for (const k of Object.keys(d)) if (k.startsWith('_')) delete d[k];
    if (await call(kind, d.id ? 'PUT' : 'POST', d)) editing = null;
  }

  async function toggleArchive(kind: Kind, item: any, archived: boolean) {
    await call(kind, 'PUT', { ...$state.snapshot(item), archived });
  }

  async function move(kind: Kind, list: any[], i: number, dir: -1 | 1) {
    const j = i + dir;
    if (j < 0 || j >= list.length) return;
    // Renumber the whole list so orders are unique, then save the two that changed.
    const ordered = list.map((x, k) => ({ ...$state.snapshot(x), sort_order: k + 1 }));
    [ordered[i].sort_order, ordered[j].sort_order] = [ordered[j].sort_order, ordered[i].sort_order];
    for (const x of ordered) {
      const before = list.find((y) => y.id === x.id);
      if (before.sort_order !== x.sort_order) await call(kind, 'PUT', x);
    }
  }

  const pinned = $derived(o.presets.filter((p) => p.pinned && !p.archived).sort((a, b) => a.sort_order - b.sort_order));
  const unpinned = $derived(o.presets.filter((p) => !p.pinned && !p.archived));
  const vesselName = (id: number) => o.vessels.find((v) => v.id === id)?.name ?? '?';
  const draftVessel = $derived(editing?.kind === 'presets' ? o.vessels.find((v) => v.id === editing!.draft.vessel_id) : undefined);

  function sortLive<T extends { archived: boolean; sort_order: number }>(xs: T[]) {
    return xs.filter((x) => !x.archived).sort((a, b) => a.sort_order - b.sort_order);
  }
</script>

<div class="sheet" role="dialog" aria-modal="true" aria-labelledby="settings-title" data-busy>
  <header>
    <span></span>
    <h2 id="settings-title">Settings</h2>
    <button class="link strong" onclick={onclose}>Done</button>
  </header>
  <nav>
    <Chips label="Section" wrap={false}
      items={[{ value: 'presets', label: 'Presets' }, { value: 'drinks', label: 'Drinks' }, { value: 'places', label: 'Places' }, { value: 'reminders', label: 'Reminders' }, { value: 'data', label: 'Data' }]}
      selected={tab} onselect={(v) => { if (v) { tab = v as typeof tab; editing = null; message = ''; } }} />
  </nav>

  <div class="body">
    {#if message}<p class="msg" role="status">{message}</p>{/if}

    {#if editing}
      {@const d = editing.draft}
      <section class="card editor">
        <h3>{d.id ? 'Edit' : 'New'} {editing.kind.replace(/s$/, '').replace('varietie', 'variety')}</h3>
        <label>Name <input type="text" bind:value={d.name} maxlength="60" /></label>

        {#if editing.kind === 'presets'}
          <Chips label="Vessel" items={o.vessels.filter((v) => !v.archived || v.id === d.vessel_id).map((v) => ({ value: v.id, label: v.name }))}
            selected={d.vessel_id} onselect={(id) => { if (id != null) { d.vessel_id = id; const v = o.vessels.find((x) => x.id === id)!; d.volume_ml = v.sizes[v.default_size].ml; } }} />
          {#if draftVessel && draftVessel.sizes.length > 1}
            <Chips label="Size" items={draftVessel.sizes.map((s) => ({ value: s.ml, label: s.label }))} selected={d.volume_ml} onselect={(v) => v != null && (d.volume_ml = v)} />
          {/if}
          <Chips label="Variety" items={o.varieties.filter((v) => !v.archived || v.id === d.variety_id).map((v) => ({ value: v.id, label: v.name, color: v.color }))}
            selected={d.variety_id} onselect={(v) => v != null && (d.variety_id = v)} />
          <Chips label="Location" items={o.locations.filter((l) => !l.archived || l.id === d.location_id).map((l) => ({ value: l.id, label: l.name }))}
            selected={d.location_id} onselect={(v) => v != null && (d.location_id = v)} />
          <label>Place <input type="text" bind:value={d.place} placeholder="optional" maxlength="200" /></label>
          <label>Usual cost ($) <input type="text" inputmode="decimal" bind:value={d._cost} placeholder="unknown" /></label>
          <label class="check"><input type="checkbox" bind:checked={d.pinned} /> Pinned to the home screen</label>
        {:else if editing.kind === 'vessels'}
          <h4>Sizes</h4>
          {#each d.sizes as s, i}
            <div class="size">
              <input type="text" bind:value={s.label} placeholder="Label" aria-label="Size label" />
              <input type="text" inputmode="decimal" bind:value={s._oz} aria-label="Ounces" /> <span>oz</span>
              <label class="radio"><input type="radio" name="default" checked={d.default_size === i} onchange={() => (d.default_size = i)} /> default</label>
              {#if d.sizes.length > 1}<button class="x" aria-label="Remove size" onclick={() => { d.sizes.splice(i, 1); if (d.default_size >= d.sizes.length) d.default_size = 0; }}>×</button>{/if}
            </div>
          {/each}
          <button class="add" onclick={() => d.sizes.push({ label: '', _oz: '' })}>+ Add size</button>
        {:else if editing.kind === 'varieties'}
          <label>Caffeine (mg per 12 oz) <input type="text" inputmode="decimal" bind:value={d._per12} /></label>
          <label>Color <input type="color" bind:value={d.color} /></label>
          <p class="hint">Changing caffeine affects new drinks only. Past drinks keep their value.</p>
        {/if}
        <div class="actions">
          <button class="secondary" onclick={() => (editing = null)}>Cancel</button>
          <button class="primary" disabled={busy} onclick={saveEditing}>Save</button>
        </div>
      </section>
    {/if}

    {#if tab === 'presets' && !editing}
      <p class="hint">Pinned presets are the tiles on the home screen, in this order (up to 6). Long-press a tile to adjust it before logging.</p>
      <ul>
        {#each pinned as p, i (p.id)}
          <li>
            <span class="grow">{p.name}<small>{vesselName(p.vessel_id)} · {mlToOz(p.volume_ml)} oz{p.cost_cents != null ? ` · $${formatMoney(p.cost_cents)}` : ''}</small></span>
            <button class="sm" aria-label="Move up" disabled={i === 0 || busy} onclick={() => move('presets', pinned, i, -1)}>↑</button>
            <button class="sm" aria-label="Move down" disabled={i === pinned.length - 1 || busy} onclick={() => move('presets', pinned, i, 1)}>↓</button>
            <button class="sm" onclick={() => edit('presets', p)}>Edit</button>
          </li>
        {/each}
      </ul>
      {#if unpinned.length}
        <h3>Not pinned</h3>
        <ul>
          {#each unpinned as p (p.id)}
            <li>
              <span class="grow">{p.name}</span>
              <button class="sm" onclick={() => call('presets', 'PUT', { ...$state.snapshot(p), pinned: true })}>Pin</button>
              <button class="sm" onclick={() => edit('presets', p)}>Edit</button>
            </li>
          {/each}
        </ul>
      {/if}
      <button class="add" onclick={() => newItem('presets')}>+ New preset</button>
      {@render archivedList('presets', o.presets)}
    {/if}

    {#if tab === 'drinks' && !editing}
      {@render optionList('vessels', 'Vessels', o.vessels, (v: Vessel) => v.sizes.map((s) => s.label).join(', '))}
      {@render optionList('varieties', 'Varieties', o.varieties, (v: Variety) => `${Math.round(v.caffeine_mg_per_100ml * 3.55)} mg per 12 oz`)}
    {/if}

    {#if tab === 'places' && !editing}
      {@render optionList('locations', 'Locations', o.locations, () => '')}
      {@render optionList('occasions', 'Occasions', o.occasions, () => '')}
    {/if}

    {#if tab === 'reminders'}
      <Reminders />
    {/if}

    {#if tab === 'data'}
      <section class="card">
        <h3>Export</h3>
        <p class="hint">Every drink, for a spreadsheet or safekeeping.</p>
        <div class="actions">
          <a class="secondary" href="/api/export?format=csv" download>Download CSV</a>
          <a class="secondary" href="/api/export?format=json" download>Download JSON</a>
        </div>
      </section>
      <ImportData {tz} onimported={onchanged} />
      <p class="hint">Version {boot.version}</p>
    {/if}
  </div>
</div>

{#snippet optionList(kind: Kind, title: string, items: any[], sub: (x: any) => string)}
  {@const list = sortLive(items)}
  <h3>{title}</h3>
  <ul>
    {#each list as it, i (it.id)}
      <li>
        <span class="grow">{it.name}{#if sub(it)}<small>{sub(it)}</small>{/if}</span>
        <button class="sm" aria-label="Move up" disabled={i === 0 || busy} onclick={() => move(kind, list, i, -1)}>↑</button>
        <button class="sm" onclick={() => edit(kind, it)}>Edit</button>
        <button class="sm" aria-label={`Remove ${it.name}`} disabled={busy} onclick={() => call(kind, 'DELETE', undefined, it.id)}>Remove</button>
      </li>
    {/each}
  </ul>
  <button class="add" onclick={() => newItem(kind)}>+ Add</button>
  {@render archivedList(kind, items)}
{/snippet}

{#snippet archivedList(kind: Kind, items: any[])}
  {@const arch = items.filter((x) => x.archived)}
  {#if arch.length}
    <button class="link" onclick={() => (showArchived = !showArchived)}>{showArchived ? 'Hide' : 'Show'} archived ({arch.length})</button>
    {#if showArchived}
      <ul>
        {#each arch as it (it.id)}
          <li class="archived">
            <span class="grow">{it.name}</span>
            <button class="sm" onclick={() => toggleArchive(kind, it, false)}>Restore</button>
          </li>
        {/each}
      </ul>
    {/if}
  {/if}
{/snippet}

<style>
  .sheet { position: fixed; inset: 0; z-index: 20; background: var(--bg); display: flex; flex-direction: column; }
  header {
    display: grid; grid-template-columns: 80px 1fr 80px; align-items: center;
    padding: calc(env(safe-area-inset-top) + 4px) 8px 4px;
  }
  h2 { font-size: 17px; margin: 0; text-align: center; }
  nav { padding: 0 16px 8px; border-bottom: 1px solid var(--line); max-width: 560px; width: 100%; margin: 0 auto; }
  .link { min-height: 48px; padding: 0 12px; color: var(--silver); }
  .link.strong { font-weight: 800; color: var(--red); justify-self: end; }
  .body { flex: 1; overflow-y: auto; padding: 12px 16px calc(env(safe-area-inset-bottom) + 24px); max-width: 560px; width: 100%; margin: 0 auto; }
  h3 { font-size: 13px; text-transform: uppercase; letter-spacing: 0.08em; color: var(--muted); margin: 20px 0 6px; }
  h4 { margin: 8px 0 0; font-size: 14px; color: var(--muted); }
  ul { list-style: none; margin: 0; padding: 0; }
  li { display: flex; align-items: center; gap: 6px; min-height: 56px; border-bottom: 1px solid var(--line); }
  li.archived { color: var(--muted); }
  .grow { flex: 1; display: flex; flex-direction: column; }
  small { color: var(--muted); font-size: 13px; }
  .sm { min-height: 44px; min-width: 44px; padding: 0 10px; border-radius: 10px; background: var(--panel-2); font-size: 14px; font-weight: 600; }
  .sm:disabled { opacity: 0.35; }
  .add { min-height: 48px; color: var(--silver); font-weight: 700; margin-top: 4px; }
  .card { background: var(--panel); border-radius: 16px; padding: 12px 16px 16px; margin: 12px 0; display: flex; flex-direction: column; gap: 12px; }
  .card h3 { margin-top: 4px; }
  label { display: flex; flex-direction: column; gap: 4px; color: var(--muted); font-size: 13px; }
  .check { flex-direction: row; align-items: center; gap: 10px; color: var(--text); font-size: 16px; min-height: 44px; }
  .check input { width: 22px; height: 22px; accent-color: var(--red); }
  input[type='text'] { min-height: 48px; border-radius: 12px; border: 1px solid var(--line); background: var(--bg); color: var(--text); padding: 0 12px; font-size: 16px; width: 100%; }
  input[type='color'] { width: 64px; height: 44px; border: 0; background: none; }
  .size { display: flex; gap: 8px; align-items: center; }
  .size input:first-child { flex: 2; }
  .size input:nth-child(2) { flex: 1; min-width: 60px; }
  .radio { flex-direction: row; align-items: center; gap: 4px; white-space: nowrap; }
  .x { min-width: 44px; min-height: 44px; font-size: 20px; color: var(--muted); }
  .actions { display: flex; gap: 10px; flex-wrap: wrap; }
  .primary, .secondary {
    min-height: 48px; padding: 0 18px; border-radius: 12px; font-weight: 700; display: inline-flex; align-items: center;
    text-decoration: none; color: inherit;
  }
  .primary { background: var(--red); color: #fff; flex: 1; justify-content: center; }
  .secondary { background: var(--panel-2); border: 1px solid var(--line); }
  .hint { color: var(--muted); font-size: 14px; margin: 4px 0; }
  .msg { background: var(--panel-2); border-radius: 12px; padding: 10px 14px; margin: 0 0 8px; }
</style>
