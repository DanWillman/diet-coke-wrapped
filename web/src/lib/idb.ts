// A very small promise wrapper over IndexedDB. Two stores:
//   outbox: writes waiting to reach the server, in order (autoIncrement seq)
//   kv:     cached data such as the last bootstrap response
import type { OutboxItem } from './types';

const DB_NAME = 'dcw';
const DB_VERSION = 1;

let dbPromise: Promise<IDBDatabase> | null = null;

export function openDB(): Promise<IDBDatabase> {
  if (!dbPromise) {
    dbPromise = new Promise((resolve, reject) => {
      const req = indexedDB.open(DB_NAME, DB_VERSION);
      req.onupgradeneeded = () => {
        const db = req.result;
        if (!db.objectStoreNames.contains('outbox')) db.createObjectStore('outbox', { keyPath: 'seq', autoIncrement: true });
        if (!db.objectStoreNames.contains('kv')) db.createObjectStore('kv');
      };
      req.onsuccess = () => resolve(req.result);
      req.onerror = () => { dbPromise = null; reject(req.error); };
    });
  }
  return dbPromise;
}

/** For tests: forget the open connection. */
export function resetDB() {
  dbPromise = null;
}

function tx<T>(store: string, mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest<T> | void): Promise<T> {
  return openDB().then(
    (db) =>
      new Promise<T>((resolve, reject) => {
        const t = db.transaction(store, mode);
        const req = fn(t.objectStore(store));
        // Resolve on commit, not on request success: the write is durable only then.
        t.oncomplete = () => resolve(req ? req.result : (undefined as T));
        t.onerror = () => reject(t.error);
        t.onabort = () => reject(t.error);
      }),
  );
}

export const outbox = {
  add: (item: OutboxItem) => tx<IDBValidKey>('outbox', 'readwrite', (s) => s.add(item)) as Promise<number>,
  all: () => tx<OutboxItem[]>('outbox', 'readonly', (s) => s.getAll()),
  remove: (seq: number) => tx<undefined>('outbox', 'readwrite', (s) => s.delete(seq)),
  update: (item: OutboxItem) => tx<IDBValidKey>('outbox', 'readwrite', (s) => s.put(item)),
};

export const kv = {
  get: <T>(key: string) => tx<T | undefined>('kv', 'readonly', (s) => s.get(key)),
  set: (key: string, value: unknown) => tx<IDBValidKey>('kv', 'readwrite', (s) => s.put(value, key)),
};
