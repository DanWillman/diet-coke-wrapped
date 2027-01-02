<script lang="ts">
  import { api } from '../lib/api';

  let { tz, onimported }: { tz: string; onimported: () => Promise<void> } = $props();

  interface Row { line: number; status: 'new' | 'duplicate' | 'error'; error?: string; date?: string; time?: string; summary?: string; note?: string }
  interface Result { dry_run: boolean; new: number; duplicates: number; errors: number; imported: number; rows: Row[] }

  const EXAMPLE = 'date,time,vessel,variety,location,place,note\n2027-01-01,12:30,12 oz can,Regular,Home,,first of the year\n';
  let text = $state('');
  let preview = $state<Result | null>(null);
  let done = $state<Result | null>(null);
  let error = $state('');
  let busy = $state(false);

  async function readFile(e: Event) {
    const f = (e.currentTarget as HTMLInputElement).files?.[0];
    if (!f) return;
    if (f.size > 5 * 1024 * 1024) { error = 'That file is over 5 MB.'; return; }
    text = await f.text();
    preview = done = null;
  }

  async function send(dry: boolean) {
    error = '';
    busy = true;
    const res = await api<Result>(`/api/import?dry_run=${dry ? 1 : 0}&tz=${encodeURIComponent(tz)}`, {
      method: 'POST', body: text, headers: { 'Content-Type': 'text/csv' },
    });
    busy = false;
    if (res.kind === 'ok') {
      if (dry) preview = res.data;
      else { done = res.data; preview = null; await onimported(); }
    } else {
      error = res.kind === 'rejected' ? res.message : res.kind === 'auth' ? 'Sign in again to import.' : "Couldn't reach the server. Importing needs a connection.";
    }
  }
</script>

<section class="card">
  <h3>Import</h3>
  <p class="hint">
    Paste your notes or choose a CSV. The first line names the columns. <b>date</b>, <b>vessel</b> and <b>variety</b> are required;
    time, location, place, note, size, occasion, rating, cost and refill are optional. A blank time is saved as "time unknown".
    Times are read as {tz}. Importing the same lines twice adds nothing new.
  </p>
  <textarea rows="6" bind:value={text} placeholder={EXAMPLE} oninput={() => (preview = done = null)} spellcheck="false" autocapitalize="off"></textarea>
  <div class="actions">
    <label class="secondary file">Choose file<input type="file" accept=".csv,text/csv,text/plain" onchange={readFile} /></label>
    <button class="primary" disabled={!text.trim() || busy} onclick={() => send(true)}>Preview</button>
  </div>
  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if preview}
    <p class="summary">
      <b>{preview.new}</b> new · {preview.duplicates} already imported ·
      <span class:bad={preview.errors > 0}>{preview.errors} with problems</span>
    </p>
    {#if preview.errors}
      <ul class="rows">
        {#each preview.rows.filter((r) => r.status === 'error') as r (r.line)}
          <li class="bad">Line {r.line}: {r.error}</li>
        {/each}
      </ul>
      <p class="hint">Lines with problems are skipped. Fix them and import again any time; the good lines won't be duplicated.</p>
    {/if}
    {#if preview.new}
      <ul class="rows">
        {#each preview.rows.filter((r) => r.status === 'new').slice(0, 50) as r (r.line)}
          <li>{r.date} {r.time || '(time unknown)'} · {r.summary}{r.note ? ` · “${r.note}”` : ''}</li>
        {/each}
        {#if preview.new > 50}<li class="hint">…and {preview.new - 50} more</li>{/if}
      </ul>
      <button class="primary" disabled={busy} onclick={() => send(false)}>Import {preview.new} drink{preview.new === 1 ? '' : 's'}</button>
    {/if}
  {/if}
  {#if done}
    <p class="summary" role="status">Imported {done.imported}. {done.duplicates ? `${done.duplicates} were already there. ` : ''}{done.errors ? `${done.errors} skipped.` : ''}</p>
  {/if}
</section>

<style>
  .card { background: var(--panel); border-radius: 16px; padding: 12px 16px 16px; margin: 12px 0; display: flex; flex-direction: column; gap: 12px; }
  h3 { font-size: 13px; text-transform: uppercase; letter-spacing: 0.08em; color: var(--muted); margin: 4px 0 0; }
  .hint { color: var(--muted); font-size: 14px; margin: 0; }
  textarea {
    border-radius: 12px; border: 1px solid var(--line); background: var(--bg); color: var(--text); padding: 12px;
    font: 14px/1.4 ui-monospace, Menlo, monospace; font-size: 16px; resize: vertical; width: 100%;
  }
  .actions { display: flex; gap: 10px; }
  .primary, .secondary { min-height: 48px; padding: 0 18px; border-radius: 12px; font-weight: 700; display: inline-flex; align-items: center; justify-content: center; }
  .primary { background: var(--red); color: #fff; flex: 1; }
  .primary:disabled { opacity: 0.4; }
  .secondary { background: var(--panel-2); border: 1px solid var(--line); }
  .file input { display: none; }
  .summary { margin: 0; }
  .rows { list-style: none; margin: 0; padding: 0; max-height: 260px; overflow-y: auto; font-size: 14px; }
  .rows li { padding: 6px 0; border-bottom: 1px solid var(--line); }
  .bad { color: #ff8a9a; }
  .error { color: #ff8a9a; margin: 0; }
</style>
