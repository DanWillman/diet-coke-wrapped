<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '../lib/api';
  import { deviceTimezone } from '../lib/time';
  import {
    DAY_LETTERS, DAY_NAMES, daysText, deviceLabel, deviceState, EVERY_DAY, minuteToTime, subscribe, timeToMinute,
    unsubscribe, WEEKDAYS, WEEKENDS, type DeviceState,
  } from '../lib/notify';

  interface Reminder {
    id: number; name: string; message: string; minute: number; days: number; timezone: string;
    condition: 'always' | 'none_today' | 'below'; threshold: number; enabled: boolean; last_fired_date: string | null;
  }
  interface Device { id: number; endpoint: string; label: string; created_at: string; last_ok_at: string | null; last_error: string | null; failures: number }

  let reminders = $state<Reminder[]>([]);
  let devices = $state<Device[]>([]);
  let publicKey = $state('');
  let device = $state<DeviceState>({ kind: 'unsupported' });
  let loaded = $state(false);
  let message = $state('');
  let busy = $state(false);
  let draft = $state<(Omit<Reminder, 'id' | 'last_fired_date'> & { id: number; time: string }) | null>(null);

  const here = deviceTimezone();
  const myEndpoint = $derived(device.kind === 'on' ? device.endpoint : '');
  const others = $derived(devices.filter((d) => d.endpoint !== myEndpoint));
  const mine = $derived(myEndpoint ? devices.find((d) => d.endpoint === myEndpoint) : undefined);

  async function load() {
    const res = await api<{ reminders: Reminder[]; devices: Device[]; public_key: string }>('/api/reminders');
    if (res.kind === 'ok') {
      reminders = res.data.reminders;
      devices = res.data.devices;
      publicKey = res.data.public_key;
    } else {
      message = res.kind === 'auth' ? 'Sign in to manage reminders.' : 'Reminders need a connection.';
    }
    device = await deviceState();
    // On, but the server doesn't know this device (e.g. it was removed there): offer to turn on again.
    if (device.kind === 'on' && res.kind === 'ok' && !devices.some((d) => d.endpoint === (device as { endpoint: string }).endpoint)) {
      device = { kind: 'off' };
    }
    loaded = true;
  }
  onMount(load);

  async function turnOn() {
    message = '';
    busy = true;
    try {
      const sub = await subscribe(publicKey); // the permission prompt needs this tap
      const res = await api('/api/push/subscribe', { method: 'POST', body: JSON.stringify({ ...sub, label: deviceLabel() }) });
      if (res.kind !== 'ok') throw new Error(res.kind === 'rejected' ? res.message : 'Could not reach the server.');
      await load();
      message = 'Notifications are on for this device.';
    } catch (e) {
      const m = (e as Error).message;
      message = m === 'denied' ? 'Notifications are blocked. Turn them on in Settings → Notifications → Diet Coke.'
        : m === 'dismissed' ? 'Notifications were not turned on.' : `Couldn't turn on notifications: ${m}`;
      device = await deviceState();
    } finally {
      busy = false;
    }
  }

  async function turnOff() {
    busy = true;
    const endpoint = await unsubscribe();
    if (endpoint) await api('/api/push/unsubscribe', { method: 'POST', body: JSON.stringify({ endpoint }) });
    await load();
    busy = false;
    message = 'Notifications are off for this device.';
  }

  async function removeDevice(d: Device) {
    await api('/api/push/unsubscribe', { method: 'POST', body: JSON.stringify({ endpoint: d.endpoint }) });
    await load();
  }

  async function test() {
    busy = true;
    const res = await api<{ sent: number; failed: number; removed: number }>('/api/push/test', {
      method: 'POST', body: JSON.stringify({ endpoint: device.kind === 'on' ? device.endpoint : '' }),
    });
    busy = false;
    message = res.kind !== 'ok' ? 'Could not reach the server.'
      : res.data.sent ? 'Test sent. It should appear in a few seconds.'
      : res.data.removed ? 'This device is no longer subscribed. Turn notifications on again.'
      : 'The push service refused the test. See the device list below.';
    await load();
  }

  function newReminder() {
    message = '';
    draft = { id: 0, name: 'Diet Coke o’clock', message: '', minute: 15 * 60, time: '15:00', days: EVERY_DAY, timezone: here,
      condition: 'always', threshold: 1, enabled: true };
  }
  function edit(r: Reminder) {
    message = '';
    draft = { ...r, time: minuteToTime(r.minute) };
  }

  async function save() {
    if (!draft) return;
    const minute = timeToMinute(draft.time);
    if (minute === null) { message = 'Pick a time.'; return; }
    if (!draft.days) { message = 'Pick at least one day.'; return; }
    busy = true;
    const { time: _t, ...rest } = draft;
    const body = JSON.stringify({ ...rest, minute });
    const res = draft.id
      ? await api(`/api/reminders/${draft.id}`, { method: 'PUT', body })
      : await api('/api/reminders', { method: 'POST', body });
    busy = false;
    if (res.kind === 'ok') { draft = null; await load(); }
    else message = res.kind === 'rejected' ? res.message : 'Could not save. Check your connection.';
  }

  async function remove() {
    if (!draft?.id) return;
    busy = true;
    const res = await api(`/api/reminders/${draft.id}`, { method: 'DELETE' });
    busy = false;
    if (res.kind === 'ok') { draft = null; await load(); }
    else message = 'Could not delete. Check your connection.';
  }

  async function toggle(r: Reminder) {
    const res = await api<Reminder>(`/api/reminders/${r.id}`, { method: 'PUT', body: JSON.stringify({ ...r, enabled: !r.enabled }) });
    if (res.kind === 'ok') await load();
    else message = 'Could not update. Check your connection.';
  }

  function clock(minute: number) {
    const h = Math.floor(minute / 60), m = minute % 60;
    return `${h % 12 === 0 ? 12 : h % 12}:${String(m).padStart(2, '0')} ${h < 12 ? 'AM' : 'PM'}`;
  }
  function when(r: Pick<Reminder, 'condition' | 'threshold'>) {
    if (r.condition === 'none_today') return 'only if nothing logged yet';
    if (r.condition === 'below') return `only if fewer than ${r.threshold} logged`;
    return '';
  }
  function toggleDay(i: number) {
    if (draft) draft.days ^= 1 << i;
  }
  const shortDate = (iso: string) => new Date(iso).toLocaleDateString([], { month: 'short', day: 'numeric' });
</script>

{#if message}<p class="msg" role="status">{message}</p>{/if}

{#if draft}
  <section class="card editor" aria-label={draft.id ? 'Edit reminder' : 'New reminder'}>
    <h3>{draft.id ? 'Edit reminder' : 'New reminder'}</h3>
    <label>Title <input bind:value={draft.name} maxlength="60" /></label>
    <label>Message <input bind:value={draft.message} maxlength="200" placeholder="Tap to log a Diet Coke." /></label>
    <label>Time <input type="time" bind:value={draft.time} /></label>

    <div class="field">
      <span class="lbl">Days</span>
      <div class="days" role="group" aria-label="Days">
        {#each DAY_LETTERS as d, i}
          <button class="day" class:on={draft.days & (1 << i)} aria-pressed={!!(draft.days & (1 << i))} aria-label={DAY_NAMES[i]}
            onclick={() => toggleDay(i)}>{d}</button>
        {/each}
      </div>
      <div class="quick">
        <button class="sm" onclick={() => draft && (draft.days = EVERY_DAY)}>Every day</button>
        <button class="sm" onclick={() => draft && (draft.days = WEEKDAYS)}>Weekdays</button>
        <button class="sm" onclick={() => draft && (draft.days = WEEKENDS)}>Weekends</button>
      </div>
    </div>

    <div class="field" role="radiogroup" aria-label="Send">
      <span class="lbl">Send</span>
      <label class="radio"><input type="radio" bind:group={draft.condition} value="always" /> Every time</label>
      <label class="radio"><input type="radio" bind:group={draft.condition} value="none_today" /> Only if I haven't logged one today</label>
      <label class="radio"><input type="radio" bind:group={draft.condition} value="below" /> Only if I've logged fewer than</label>
      {#if draft.condition === 'below'}
        <div class="stepper">
          <button class="sm" aria-label="Fewer" onclick={() => draft && (draft.threshold = Math.max(1, draft.threshold - 1))}>−</button>
          <span aria-live="polite">{draft.threshold} today</span>
          <button class="sm" aria-label="More" onclick={() => draft && (draft.threshold = Math.min(50, draft.threshold + 1))}>+</button>
        </div>
      {/if}
    </div>

    <label class="check"><input type="checkbox" bind:checked={draft.enabled} /> On</label>
    <p class="hint">
      Time zone: {draft.timezone}
      {#if draft.timezone !== here}<button class="linkish" onclick={() => draft && (draft.timezone = here)}>Use this device's ({here})</button>{/if}
    </p>
    <div class="actions">
      {#if draft.id}<button class="secondary" onclick={remove} disabled={busy}>Delete</button>{/if}
      <button class="secondary" onclick={() => (draft = null)}>Cancel</button>
      <button class="primary" onclick={save} disabled={busy}>Save</button>
    </div>
  </section>
{:else if loaded}
  <section class="card" aria-label="This device">
    <h3>This device</h3>
    {#if device.kind === 'needs-install'}
      <p class="hint">On iPhone, reminders work from the Home Screen app: in Safari tap Share → Add to Home Screen, then open
        Diet Coke from there and come back here. (iOS 16.4 or later.)</p>
    {:else if device.kind === 'unsupported'}
      <p class="hint">This browser can't receive push notifications.</p>
    {:else if device.kind === 'denied'}
      <p class="hint">Notifications are blocked for this app. On iPhone: Settings → Notifications → Diet Coke → Allow Notifications.</p>
    {:else if device.kind === 'off'}
      <p class="hint">Reminders arrive as notifications, even when the app is closed.</p>
      <button class="primary" onclick={turnOn} disabled={busy || !publicKey}>Turn on notifications</button>
    {:else}
      <p class="ok">Notifications are on{mine?.last_ok_at ? `, last delivered ${shortDate(mine.last_ok_at)}` : ''}.</p>
      {#if mine?.last_error}<p class="warn">Last attempt failed: {mine.last_error}</p>{/if}
      <div class="actions">
        <button class="secondary" onclick={test} disabled={busy}>Send a test</button>
        <button class="secondary" onclick={turnOff} disabled={busy}>Turn off here</button>
      </div>
    {/if}
    {#if others.length}
      <h3>Other devices</h3>
      <ul class="devices">
        {#each others as d (d.id)}
          <li>
            <span class="grow">{d.label || 'Device'} <small>added {shortDate(d.created_at)}{d.last_error ? ' · failing' : ''}</small></span>
            <button class="x" aria-label={`Remove ${d.label}`} onclick={() => removeDevice(d)}>✕</button>
          </li>
        {/each}
      </ul>
    {/if}
  </section>

  <h3>Reminders</h3>
  {#if reminders.length === 0}
    <p class="hint">No reminders yet. Add as many as you like, each with its own time, days and message.</p>
  {/if}
  <ul class="list" aria-label="Reminders">
    {#each reminders as r (r.id)}
      <li class:off={!r.enabled}>
        <button class="row" onclick={() => edit(r)} aria-label={`Edit ${r.name} at ${clock(r.minute)}`}>
          <span class="time">{clock(r.minute)}</span>
          <span class="what">
            <strong>{r.name}</strong>
            <small>{daysText(r.days)}{when(r) ? ` · ${when(r)}` : ''}{r.timezone !== here ? ` · ${r.timezone}` : ''}</small>
          </span>
        </button>
        <label class="switch">
          <input type="checkbox" role="switch" checked={r.enabled} onchange={() => toggle(r)} aria-label={`${r.name} on`} />
          <span></span>
        </label>
      </li>
    {/each}
  </ul>
  <button class="add" onclick={newReminder}>+ Add reminder</button>
  {#if reminders.length && device.kind !== 'on'}
    <p class="hint">Reminders only reach devices with notifications turned on.</p>
  {/if}
{/if}

<style>
  h3 { font-size: 13px; text-transform: uppercase; letter-spacing: 0.08em; color: var(--muted); margin: 20px 0 6px; }
  .card { background: var(--panel); border-radius: 16px; padding: 12px 16px 16px; margin: 12px 0; display: flex; flex-direction: column; gap: 12px; }
  .card h3 { margin-top: 4px; }
  label { display: flex; flex-direction: column; gap: 6px; font-size: 14px; color: var(--muted); }
  input:not([type='checkbox']):not([type='radio']) {
    min-height: 48px; border-radius: 12px; border: 1px solid var(--line); background: var(--bg); color: var(--text); padding: 0 12px; font-size: 17px;
  }
  .field { display: flex; flex-direction: column; gap: 8px; }
  .lbl { font-size: 14px; color: var(--muted); }
  .days { display: flex; gap: 6px; }
  .day { flex: 1; min-height: 44px; border-radius: 12px; background: var(--panel-2); border: 1px solid var(--line); font-weight: 700; }
  .day.on { background: var(--silver); color: #111; border-color: var(--silver); }
  .quick { display: flex; gap: 6px; flex-wrap: wrap; }
  .sm { min-height: 40px; min-width: 44px; padding: 0 12px; border-radius: 10px; background: var(--panel-2); font-size: 14px; font-weight: 600; }
  .radio { flex-direction: row; align-items: center; gap: 10px; color: var(--text); font-size: 16px; min-height: 40px; }
  .radio input, .check input { width: 22px; height: 22px; accent-color: var(--red); }
  .check { flex-direction: row; align-items: center; gap: 10px; color: var(--text); font-size: 16px; min-height: 44px; }
  .stepper { display: flex; align-items: center; gap: 12px; padding-left: 32px; font-variant-numeric: tabular-nums; }
  .actions { display: flex; gap: 10px; flex-wrap: wrap; }
  .primary, .secondary { min-height: 48px; padding: 0 18px; border-radius: 12px; font-weight: 700; display: inline-flex; align-items: center; justify-content: center; }
  .primary { background: var(--red); color: #fff; flex: 1; }
  .secondary { background: var(--panel-2); border: 1px solid var(--line); }
  .primary:disabled, .secondary:disabled { opacity: 0.5; }
  .hint { color: var(--muted); font-size: 14px; margin: 4px 0; }
  .ok { margin: 0; }
  .warn { margin: 0; color: #f18a59; font-size: 14px; }
  .linkish { color: var(--silver); text-decoration: underline; font-size: 14px; padding: 0 4px; }
  .msg { background: var(--panel-2); border-radius: 12px; padding: 10px 14px; margin: 0 0 8px; }
  ul { list-style: none; margin: 0; padding: 0; }
  .devices li { display: flex; align-items: center; min-height: 44px; }
  .devices small { color: var(--muted); }
  .grow { flex: 1; }
  .x { min-width: 44px; min-height: 44px; font-size: 18px; color: var(--muted); }
  .list li { display: flex; align-items: center; border-bottom: 1px solid var(--line); }
  .list li.off .row { opacity: 0.45; }
  .row { flex: 1; display: flex; align-items: center; gap: 14px; min-height: 64px; text-align: left; }
  .time { font-size: 22px; font-weight: 800; font-variant-numeric: tabular-nums; min-width: 96px; }
  .what { display: flex; flex-direction: column; }
  .what small { color: var(--muted); font-size: 13px; }
  .switch { position: relative; width: 52px; height: 32px; flex: none; }
  .switch input { position: absolute; inset: 0; opacity: 0; margin: 0; cursor: pointer; z-index: 1; }
  .switch span { position: absolute; inset: 0; border-radius: 99px; background: var(--panel-2); border: 1px solid var(--line); transition: background 0.15s; }
  .switch span::after { content: ''; position: absolute; top: 3px; left: 3px; width: 24px; height: 24px; border-radius: 50%; background: var(--silver); transition: transform 0.15s; }
  .switch input:checked + span { background: var(--red); border-color: var(--red); }
  .switch input:checked + span::after { transform: translateX(20px); background: #fff; }
  .add { min-height: 48px; color: var(--silver); font-weight: 700; margin-top: 4px; }
</style>
