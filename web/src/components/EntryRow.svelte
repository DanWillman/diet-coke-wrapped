<script lang="ts">
  import type { Entry } from '../lib/types';

  let { entry, time, label, detail, onedit, ondelete }: {
    entry: Entry; time: string; label: string; detail: string;
    onedit: () => void; ondelete: () => void;
  } = $props();

  // Swipe left to delete. Vertical scrolling stays native (touch-action: pan-y).
  let dx = $state(0);
  let startX = 0, startY = 0, swiped = false;
  let tracking = $state(false);
  const THRESHOLD = 96;

  function down(e: PointerEvent) {
    if (e.pointerType === 'mouse' && e.button !== 0) return;
    startX = e.clientX; startY = e.clientY; tracking = true; swiped = false;
  }
  function move(e: PointerEvent) {
    if (!tracking) return;
    const x = e.clientX - startX, y = e.clientY - startY;
    if (!swiped && Math.abs(y) > Math.abs(x)) { tracking = false; dx = 0; return; }
    if (Math.abs(x) > 8) { swiped = true; (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId); }
    dx = Math.min(0, x);
  }
  function up() {
    if (!tracking) return;
    tracking = false;
    if (dx < -THRESHOLD) ondelete();
    dx = 0;
  }
  function click() {
    if (swiped) { swiped = false; return; }
    onedit();
  }
</script>

<li class="row">
  <div class="behind" aria-hidden="true" style:opacity={Math.min(1, -dx / THRESHOLD)}>Delete</div>
  <button
    type="button"
    class="front"
    style:transform={dx ? `translateX(${dx}px)` : undefined}
    class:settle={!tracking}
    onpointerdown={down}
    onpointermove={move}
    onpointerup={up}
    onpointercancel={up}
    onclick={click}
    aria-label={`${time}, ${label}. Tap to edit.`}
  >
    <span class="time">{time}</span>
    <span class="what">
      <span>{label}</span>
      {#if detail}<span class="detail">{detail}</span>{/if}
    </span>
    {#if entry.pending}<span class="dot" title="Waiting to sync"></span>{/if}
  </button>
</li>

<style>
  .row { position: relative; border-bottom: 1px solid var(--line); overflow: hidden; }
  .behind {
    position: absolute; inset: 0; background: var(--red-deep); color: #fff; font-weight: 700;
    display: flex; align-items: center; justify-content: flex-end; padding-right: 20px;
  }
  .front {
    position: relative; width: 100%; min-height: 56px; display: flex; align-items: center; gap: 12px;
    background: var(--bg); text-align: left; touch-action: pan-y; padding: 6px 0;
  }
  .front.settle { transition: transform 160ms ease; }
  .time { color: var(--muted); font-variant-numeric: tabular-nums; min-width: 76px; }
  .what { flex: 1; display: flex; flex-direction: column; }
  .detail { color: var(--muted); font-size: 13px; }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--muted); margin-right: 6px; }
</style>
