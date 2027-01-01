// Service worker. The version and precache list are filled in at build time
// by the dcw-service-worker plugin in vite.config.ts.
//
// Rules (see brief section 7):
// - Precache the versioned app shell; serve it cache-first so the app opens offline.
// - Never cache /api/*, /reauth or /healthz, and never store a Cloudflare login
//   page as the shell.
// - A new version waits; the page activates it at the next launch, never mid-entry.
const VERSION = '__VERSION__';
const PRECACHE = __PRECACHE__;
const CACHE = 'dcw-shell-' + VERSION;
const SHELL_MARKER = 'name="dcw-shell"';

const NEVER_CACHE = [/^\/api\//, /^\/reauth(\/|$)/, /^\/healthz$/, /^\/sw\.js$/];

async function fetchForCache(url) {
  const res = await fetch(url, { cache: 'reload', credentials: 'same-origin', redirect: 'manual' });
  // A redirect here is almost certainly Cloudflare sending us to log in.
  if (res.type !== 'basic' || !res.ok || res.redirected) {
    throw new Error(`precache ${url}: status ${res.status} type ${res.type}`);
  }
  if (url === '/') {
    const text = await res.clone().text();
    if (!text.includes(SHELL_MARKER)) throw new Error('precache /: response is not the app shell');
  }
  return res;
}

self.addEventListener('install', (event) => {
  event.waitUntil(
    (async () => {
      const cache = await caches.open(CACHE);
      // All or nothing: if any file fails, install fails and is retried later,
      // leaving the previous version in charge.
      const responses = await Promise.all(PRECACHE.map(fetchForCache));
      await Promise.all(responses.map((res, i) => cache.put(PRECACHE[i], res)));
    })(),
  );
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    (async () => {
      for (const key of await caches.keys()) {
        if (key.startsWith('dcw-shell-') && key !== CACHE) await caches.delete(key);
      }
      await self.clients.claim();
    })(),
  );
});

self.addEventListener('message', (event) => {
  if (event.data === 'skipWaiting') self.skipWaiting();
  if (event.data === 'version' && event.ports[0]) event.ports[0].postMessage(VERSION);
});

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET') return;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin) return;
  if (NEVER_CACHE.some((re) => re.test(url.pathname))) return; // straight to the network

  if (req.mode === 'navigate') {
    event.respondWith(
      (async () => {
        const cached = await caches.match('/', { cacheName: CACHE });
        return cached || fetch(req);
      })(),
    );
    return;
  }
  event.respondWith(
    (async () => {
      const cached = await caches.match(url.pathname, { cacheName: CACHE });
      return cached || fetch(req);
    })(),
  );
});
