import 'fake-indexeddb/auto';
import { beforeEach, describe, expect, it } from 'vitest';
import { IDBFactory } from 'fake-indexeddb';
import { Sync } from './sync';
import { resetDB, outbox } from './idb';
import type { EntryInput } from './types';

const body = (n: number): EntryInput => ({
  consumed_at: '2027-03-14T17:30:00Z', timezone: 'America/Chicago',
  vessel_id: 1, variety_id: 1, location_id: 1, volume_ml: 355, rev: n,
});
const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;

function json(status: number, data: unknown = {}) {
  return new Response(JSON.stringify(data), { status, headers: { 'Content-Type': 'application/json' } });
}

/** A fake server that records what it received and answers via `respond`. */
function server(respond: (url: string, init: RequestInit) => Response | Promise<Response>) {
  const calls: { url: string; init: RequestInit }[] = [];
  const f = (async (url: string, init: RequestInit) => {
    calls.push({ url, init });
    return respond(url, init);
  }) as unknown as typeof fetch;
  return { f, calls };
}

beforeEach(() => {
  globalThis.indexedDB = new IDBFactory();
  resetDB();
});

describe('outbox', () => {
  it('offline writes are kept, then sent exactly once each, in order', async () => {
    let online = false;
    const received: string[] = [];
    const { f } = server((url) => {
      if (!online) throw new TypeError('network down');
      received.push(url);
      return json(201);
    });
    const s = new Sync(f);
    for (let i = 1; i <= 5; i++) await s.enqueue({ kind: 'put', id: id(i), body: body(i) });
    await s.flush();
    expect(s.state.pending).toBe(5);
    online = true;
    await Promise.all([s.flush(), s.flush(), s.flush()]); // concurrent triggers share one run
    await s.flush();
    expect(received).toEqual([1, 2, 3, 4, 5].map((i) => `/api/entries/${id(i)}`));
    expect(s.state.pending).toBe(0);
  });

  it('sends X-Requested-With and never follows redirects', async () => {
    const { f, calls } = server(() => json(201));
    const s = new Sync(f);
    await s.enqueue({ kind: 'put', id: id(1), body: body(1) });
    await s.flush();
    const h = new Headers(calls[0].init.headers);
    expect(h.get('X-Requested-With')).toBe('XMLHttpRequest');
    expect(calls[0].init.redirect).toBe('manual');
  });

  it('an expired session keeps the item and asks for sign-in', async () => {
    let mode: 'expired' | 'html' | 'redirect' | 'ok' = 'expired';
    const { f } = server(() => {
      if (mode === 'expired') return new Response('', { status: 401 });
      if (mode === 'html') return new Response('<html>login</html>', { status: 200, headers: { 'Content-Type': 'text/html' } });
      if (mode === 'redirect') return new Response('', { status: 302, headers: { Location: 'https://team.cloudflareaccess.com/' } });
      return json(201);
    });
    const s = new Sync(f);
    await s.enqueue({ kind: 'put', id: id(1), body: body(1) });
    for (const m of ['expired', 'html', 'redirect'] as const) {
      mode = m;
      s.resetAuth();
      await s.flush();
      expect(s.state.needsSignIn, m).toBe(true);
      expect(s.state.pending, m).toBe(1);
    }
    mode = 'ok';
    s.resetAuth();
    await s.flush();
    expect(s.state.pending).toBe(0);
    expect(s.state.needsSignIn).toBe(false);
  });

  it('server errors keep the item and stop, preserving order', async () => {
    let fail = true;
    const received: string[] = [];
    const { f } = server((url) => {
      if (fail) return json(503, { error: 'busy' });
      received.push(url);
      return json(201);
    });
    const s = new Sync(f);
    await s.enqueue({ kind: 'put', id: id(1), body: body(1) });
    await s.enqueue({ kind: 'delete', id: id(1), rev: 2 });
    await s.flush();
    expect(s.state.pending).toBe(2);
    fail = false;
    await s.flush();
    expect(received).toEqual([`/api/entries/${id(1)}`, `/api/entries/${id(1)}?rev=2`]);
  });

  it('a rejected item is surfaced, not dropped, and does not block the queue', async () => {
    const received: string[] = [];
    const { f } = server((url) => {
      if (url.includes(id(1))) return json(422, { error: 'volume_ml must be between 1 and 5000' });
      received.push(url);
      return json(201);
    });
    const s = new Sync(f);
    await s.enqueue({ kind: 'put', id: id(1), body: body(1) });
    await s.enqueue({ kind: 'put', id: id(2), body: body(2) });
    await s.flush();
    expect(received).toEqual([`/api/entries/${id(2)}`]);
    expect(s.state.failed).toHaveLength(1);
    expect(s.state.failed[0].error).toMatch(/volume_ml/);
    expect(await outbox.all()).toHaveLength(1);
    await s.discard(s.state.failed[0].seq!);
    expect(await outbox.all()).toHaveLength(0);
  });
});
