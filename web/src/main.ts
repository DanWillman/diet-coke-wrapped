import { mount } from 'svelte';
import App from './App.svelte';
import './app.css';

mount(App, { target: document.getElementById('app')! });

// Service worker updates apply at the next launch, never in the middle of an
// entry: a waiting worker is activated only before the owner has interacted.
let interacted = false;
for (const ev of ['pointerdown', 'keydown']) addEventListener(ev, () => (interacted = true), { once: true, capture: true });

export function applyUpdateIfIdle(reg: ServiceWorkerRegistration, idle: boolean) {
  if (reg.waiting && navigator.serviceWorker.controller && idle) {
    navigator.serviceWorker.addEventListener('controllerchange', () => location.reload(), { once: true });
    reg.waiting.postMessage('skipWaiting');
  }
}

if ('serviceWorker' in navigator && import.meta.env.PROD) {
  navigator.serviceWorker
    .register('/sw.js', { scope: '/', updateViaCache: 'none' })
    .then((reg) => {
      applyUpdateIfIdle(reg, !interacted);
      reg.update().catch(() => {});
      // Returning to the installed app after a while counts as a launch.
      let hiddenAt = 0;
      document.addEventListener('visibilitychange', () => {
        if (document.visibilityState === 'hidden') hiddenAt = Date.now();
        else if (hiddenAt && Date.now() - hiddenAt > 5 * 60_000) {
          applyUpdateIfIdle(reg, !document.querySelector('[data-busy]'));
          reg.update().catch(() => {});
        }
      });
    })
    .catch((e) => console.warn('service worker registration failed', e));
}
