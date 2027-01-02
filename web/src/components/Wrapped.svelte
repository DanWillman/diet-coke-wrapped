<script lang="ts">
  import { onDestroy, onMount, untrack } from 'svelte';
  import WrappedCard from './WrappedCard.svelte';
  import { prefersReducedMotion, renderPNG, shareFile, type Wrapped } from '../lib/wrapped';

  let { story, onclose }: { story: Wrapped; onclose: () => void } = $props();

  let index = $state(0);
  const reduced = prefersReducedMotion();
  let p = $state(reduced ? 1 : 0); // this card's animation progress, 0–1
  let hide = $state(false);
  let prepared = $state<{ key: string; file: File } | null>(null);
  let preparing = $state(false);
  let shareNote = $state('');

  const cards = $derived(story.cards);
  const card = $derived(cards[index]);
  const key = $derived(`${index}:${hide}`);

  // Animate each card in (or show it finished when reduced motion is on).
  let raf = 0;
  function animate() {
    cancelAnimationFrame(raf);
    if (reduced) { p = 1; return; }
    p = 0;
    const start = performance.now();
    const tick = (t: number) => {
      p = Math.min(1, (t - start) / 1100);
      if (p < 1) raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
  }
  $effect(() => { void index; untrack(animate); });

  // Prepare the PNG as soon as a card shows, so Share can open the share sheet
  // straight from the tap (browsers require that).
  let seq = 0;
  $effect(() => {
    const k = key, c = card, h = hide;
    const mine = ++seq;
    untrack(() => { preparing = true; shareNote = ''; });
    const t = setTimeout(async () => {
      try {
        const blob = await renderPNG(WrappedCard, { card: c, year: story.year, final: story.final, sample: story.sample ?? '', hide: h, p: 1 });
        if (mine !== seq) return;
        const name = `diet-coke-${story.year}${story.sample ? '-sample' : ''}-${String(index + 1).padStart(2, '0')}-${c.kind}.png`;
        prepared = { key: k, file: new File([blob], name, { type: 'image/png' }) };
      } catch {
        if (mine === seq) shareNote = 'Could not prepare the image.';
      } finally {
        if (mine === seq) preparing = false;
      }
    }, 150);
    return () => clearTimeout(t);
  });
  const ready = $derived(prepared?.key === key ? prepared.file : null);

  async function share() {
    if (!ready) return;
    const r = await shareFile(ready, `My ${story.year} in Diet Coke`);
    shareNote = r === 'downloaded' ? 'Image saved.' : '';
  }

  function go(d: number) {
    const n = index + d;
    if (n >= 0 && n < cards.length) index = n;
  }

  // Tap left third: back. Elsewhere: forward. Swipe sideways to move, down to close.
  let sx = 0, sy = 0, tracking = false;
  function down(e: PointerEvent) { sx = e.clientX; sy = e.clientY; tracking = true; }
  function up(e: PointerEvent) {
    if (!tracking) return;
    tracking = false;
    const dx = e.clientX - sx, dy = e.clientY - sy;
    if (Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy)) return go(dx < 0 ? 1 : -1);
    if (dy > 120 && Math.abs(dy) > Math.abs(dx)) return onclose();
    if (Math.abs(dx) < 10 && Math.abs(dy) < 10) {
      const r = (e.currentTarget as HTMLElement).getBoundingClientRect();
      go(e.clientX - r.left < r.width / 3 ? -1 : 1);
    }
  }
  function key_(e: KeyboardEvent) {
    if (e.key === 'ArrowRight' || e.key === ' ') { e.preventDefault(); go(1); }
    else if (e.key === 'ArrowLeft') go(-1);
    else if (e.key === 'Escape') onclose();
  }

  let root: HTMLElement;
  onMount(() => { document.body.style.overflow = 'hidden'; root.focus(); });
  onDestroy(() => { document.body.style.overflow = ''; cancelAnimationFrame(raf); });
</script>

<svelte:window onkeydown={key_} />

<div class="wrapped" role="dialog" aria-modal="true" aria-label={`${story.year} Wrapped`} tabindex="-1" bind:this={root} data-busy>
  <div class="top">
    <div class="bars" aria-hidden="true">
      {#each cards as _, i}
        <span class="bar"><span class="fill" style:width={i < index ? '100%' : i === index ? `${Math.round(p * 100)}%` : '0%'}></span></span>
      {/each}
    </div>
    <div class="row">
      <span class="count" aria-live="polite">{index + 1} / {cards.length}</span>
      <button class="close" aria-label="Close" onclick={onclose}>✕</button>
    </div>
  </div>

  <div class="stage" role="button" tabindex="0" aria-label="Next card (tap the left side to go back)"
    onpointerdown={down} onpointerup={up} onpointercancel={() => (tracking = false)}>
    <div class="card" data-kind={card.kind}>
      <WrappedCard {card} year={story.year} final={story.final} sample={story.sample ?? ''} {hide} {p} />
    </div>
  </div>

  <div class="bottom">
    <label class="toggle">
      <input type="checkbox" bind:checked={hide} />
      <span>Hide places &amp; cost</span>
    </label>
    <button class="share" onclick={share} disabled={!ready}>{ready ? 'Share' : preparing ? 'Preparing…' : 'Share'}</button>
  </div>
  {#if shareNote}<p class="note" role="status">{shareNote}</p>{/if}
</div>

<style>
  .wrapped {
    position: fixed; inset: 0; z-index: 50; background: #000; color: #fff; display: flex; flex-direction: column;
    padding: env(safe-area-inset-top) 0 env(safe-area-inset-bottom); outline: none;
  }
  .top { padding: 10px 12px 4px; }
  .bars { display: flex; gap: 4px; }
  .bar { flex: 1; height: 3px; border-radius: 2px; background: rgba(255, 255, 255, 0.25); overflow: hidden; }
  .fill { display: block; height: 100%; background: #fff; }
  .row { display: flex; justify-content: space-between; align-items: center; }
  .count { font-size: 13px; color: #aaa; font-variant-numeric: tabular-nums; }
  .close { min-width: 44px; min-height: 44px; font-size: 22px; color: #ddd; }
  .stage { flex: 1; min-height: 0; display: flex; align-items: center; justify-content: center; touch-action: none; user-select: none; -webkit-user-select: none; }
  .card { height: 100%; max-width: 100%; aspect-ratio: 9 / 16; border-radius: 14px; overflow: hidden; }
  .bottom { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 8px 16px 10px; }
  .toggle { display: flex; align-items: center; gap: 8px; font-size: 14px; color: #ccc; min-height: 44px; }
  .toggle input { width: 22px; height: 22px; accent-color: #e0203a; }
  .share { min-height: 48px; min-width: 120px; padding: 0 22px; border-radius: 99px; background: #e0203a; color: #fff; font-weight: 800; font-size: 17px; }
  .share:disabled { opacity: 0.5; }
  .note { text-align: center; font-size: 13px; color: #aaa; margin: 0 0 6px; }
</style>
