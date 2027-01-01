// The outbox: every write lands in IndexedDB first, then is sent to the server
// in order. An item is removed only after the server confirms it.
import { api, type Fetch } from './api';
import { outbox } from './idb';
import type { OutboxItem } from './types';

export interface SyncState {
  /** Everything in the outbox, in order, for overlaying on the last server view. */
  queue: OutboxItem[];
  /** Items still to send (excluding failed ones). */
  pending: number;
  /** Items the server permanently rejected; shown to the owner, never dropped silently. */
  failed: OutboxItem[];
  /** The Access session has expired; a full-page sign-in is needed to sync. */
  needsSignIn: boolean;
  /** Last temporary problem (offline, 5xx), for display. */
  lastProblem: string | null;
}

type Listener = (s: SyncState) => void;

export class Sync {
  state: SyncState = { queue: [], pending: 0, failed: [], needsSignIn: false, lastProblem: null };
  private listeners = new Set<Listener>();
  private running: Promise<boolean> | null = null;
  private again = false;
  /** Called after a flush that sent at least one item. */
  onSent: (() => void) | null = null;

  constructor(private f: Fetch = (...a) => fetch(...a)) {}

  subscribe(fn: Listener): () => void {
    this.listeners.add(fn);
    fn(this.state);
    return () => this.listeners.delete(fn);
  }

  private set(patch: Partial<SyncState>) {
    this.state = { ...this.state, ...patch };
    for (const l of this.listeners) l(this.state);
  }

  async refresh(): Promise<OutboxItem[]> {
    const items = await outbox.all();
    this.set({ queue: items, pending: items.filter((i) => !i.error).length, failed: items.filter((i) => i.error) });
    return items;
  }

  /** Save a write durably, then try to send it. Resolves once it is in IndexedDB. */
  async enqueue(item: OutboxItem): Promise<void> {
    await outbox.add(item);
    await this.refresh();
    void this.flush();
  }

  /** Discard a permanently rejected item, at the owner's request. */
  async discard(seq: number): Promise<void> {
    await outbox.remove(seq);
    await this.refresh();
  }

  /** Record that an API call found the session expired. */
  markSignInNeeded() {
    this.set({ needsSignIn: true });
  }

  /** Forget that sign-in is needed (e.g. after returning from /reauth) and retry. */
  resetAuth() {
    this.set({ needsSignIn: false });
  }

  /** Send queued items in order. Concurrent calls share one run. Returns true if anything was sent. */
  flush(): Promise<boolean> {
    if (this.running) {
      this.again = true;
      return this.running;
    }
    this.running = (async () => {
      let sentAny = false;
      try {
        do {
          this.again = false;
          sentAny = (await this.flushOnce()) || sentAny;
        } while (this.again && !this.state.needsSignIn);
      } finally {
        this.running = null;
      }
      if (sentAny) this.onSent?.();
      return sentAny;
    })();
    return this.running;
  }

  private async flushOnce(): Promise<boolean> {
    const items = await this.refresh();
    let sent = false;
    for (const item of items) {
      if (item.error) continue; // a rejected item must not block the rest of the queue
      const res =
        item.kind === 'put'
          ? await api(`/api/entries/${item.id}`, { method: 'PUT', body: JSON.stringify(item.body) }, this.f)
          : await api(`/api/entries/${item.id}?rev=${item.rev}`, { method: 'DELETE' }, this.f);
      if (res.kind === 'ok') {
        await outbox.remove(item.seq!);
        sent = true;
        this.set({ needsSignIn: false, lastProblem: null });
        continue;
      }
      if (res.kind === 'auth') {
        this.set({ needsSignIn: true });
        break; // keep everything; logging still works offline
      }
      if (res.kind === 'retry') {
        this.set({ lastProblem: res.reason });
        break; // keep order: stop and try again later
      }
      await outbox.update({ ...item, error: res.message });
    }
    await this.refresh();
    return sent;
  }
}
