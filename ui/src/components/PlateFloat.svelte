<script lang="ts">
  // Plates just read, floating up at the bottom left of a live picture; the
  // oldest fade out at the top.
  import { flip } from 'svelte/animate';
  import { fade, fly } from 'svelte/transition';
  import { prefersReducedMotion } from 'svelte/motion';
  import { classLabel } from '../lib/event-labels.ts';
  import { displayPlate } from '../lib/plates.ts';
  import ClassIcon from './ClassIcon.svelte';
  import type { PlateLine } from '../lib/plate-feed.ts';

  let { lines, grid = false, raised = false }: { lines: PlateLine[]; grid?: boolean; /** Above the stream's label. */ raised?: boolean } = $props();

  /** Only vehicles have plates. */
  const ICON = (c: string) => (['motorcycle', 'motorbike', 'truck', 'bus', 'bicycle'].includes(c) ? c : 'car');
  const two = (cls: string) => cls === 'motorcycle' || cls === 'motorbike';
  const ms = (n: number) => (prefersReducedMotion.current ? 0 : n);
</script>

<div class="pf" class:pf--grid={grid} class:pf--raised={raised} data-theme="dark">
  {#each lines as l (l.id)}
    <div class="pf-line" animate:flip={{ duration: ms(320) }} in:fly={{ y: 18, duration: ms(320) }} out:fade={{ duration: ms(500) }}>
      <ClassIcon cls={ICON(l.class)} label={classLabel(l.class)} />
      <span class="vn-plate">{displayPlate(l.plate, two(l.class))}</span>
    </div>
  {/each}
</div>

<style>
  .pf { position: absolute; left: var(--space-2); bottom: var(--space-2); height: 184px; max-height: 60%; padding-right: 8px; display: flex; flex-direction: column; justify-content: flex-end; align-items: flex-start; gap: 6px; overflow: hidden; pointer-events: none; -webkit-mask-image: linear-gradient(to top, #000 45%, transparent); mask-image: linear-gradient(to top, #000 45%, transparent); }
  .pf--raised { bottom: 38px; }
  .pf-line { flex: none; display: inline-flex; align-items: center; gap: 7px; height: 30px; padding: 0 12px 0 4px; border-radius: 999px; background: rgb(0 0 0 / .5); color: #fff; font-size: 15px; font-weight: 600; line-height: 1; white-space: nowrap; }
  /* Never up to the count at the top. */
  .pf--grid { height: 72px; max-height: calc(100% - 44px); gap: 3px; }
  .pf--grid.pf--raised { bottom: 32px; max-height: calc(100% - 92px); }
  .pf--grid .pf-line { --ci: 15px; height: 20px; gap: 5px; padding: 0 8px 0 3px; font-size: 11px; }
</style>
