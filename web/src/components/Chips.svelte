<script lang="ts" generics="T extends string | number">
  interface Item { value: T; label: string; color?: string }
  let {
    items,
    selected,
    onselect,
    label,
    allowNone = false,
    wrap = true,
  }: {
    items: Item[];
    selected: T | null | undefined;
    onselect: (v: T | null) => void;
    label: string;
    allowNone?: boolean;
    wrap?: boolean;
  } = $props();
</script>

<div class="chips" class:wrap role="radiogroup" aria-label={label}>
  {#each items as it (it.value)}
    <button
      type="button"
      role="radio"
      aria-checked={selected === it.value}
      class:on={selected === it.value}
      onclick={() => onselect(allowNone && selected === it.value ? null : it.value)}
    >
      {#if it.color}<span class="swatch" style:background={it.color}></span>{/if}
      {it.label}
    </button>
  {/each}
</div>

<style>
  .chips { display: flex; gap: 8px; overflow-x: auto; scrollbar-width: none; padding: 2px; }
  .chips.wrap { flex-wrap: wrap; overflow: visible; }
  button {
    min-height: 48px; padding: 0 16px; border-radius: 999px; white-space: nowrap;
    background: var(--panel-2); border: 1px solid var(--line); font-weight: 600;
    display: inline-flex; align-items: center; gap: 8px;
  }
  button.on { background: var(--silver); color: #111; border-color: var(--silver); }
  .swatch { width: 12px; height: 12px; border-radius: 50%; border: 1px solid rgba(255, 255, 255, 0.3); }
</style>
