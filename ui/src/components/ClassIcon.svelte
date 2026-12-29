<script lang="ts">
  // The round icon of a kind of object, in the colour of its box on the picture.
  // Its size is --ci (23px).
  import Bike from '@lucide/svelte/icons/bike';
  import Bus from '@lucide/svelte/icons/bus';
  import Car from '@lucide/svelte/icons/car';
  import Motorbike from '@lucide/svelte/icons/motorbike';
  import Package from '@lucide/svelte/icons/package';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import Truck from '@lucide/svelte/icons/truck';
  import UserRound from '@lucide/svelte/icons/user-round';

  /** A detector's class, or 'violation'. label: say it, when no words beside it do. */
  let { cls, label = '' }: { cls: string; label?: string } = $props();

  const LOOK: Record<string, [typeof Car, string]> = {
    // The same colours in lib/clip-words.ts.
    person: [UserRound, '#7db8ff'], car: [Car, '#34d399'], vehicle: [Car, '#34d399'], motorcycle: [Motorbike, '#facc15'], motorbike: [Motorbike, '#facc15'],
    truck: [Truck, '#fb923c'], bus: [Bus, '#d8a4ff'], bicycle: [Bike, '#22d3ee'], violation: [TriangleAlert, '#f87171'],
  };
  const look = $derived(LOOK[cls] ?? [Package, '#cbd5e1']);
  const Icon = $derived(look[0]);
</script>

<span class="ci" style:--c={look[1]} role={label ? 'img' : undefined} aria-label={label || undefined} aria-hidden={label ? undefined : 'true'}><Icon /></span>

<style>
  .ci { flex: none; display: inline-flex; align-items: center; justify-content: center; width: var(--ci, 23px); height: var(--ci, 23px); border-radius: 50%; background: var(--c); color: #0b1220; }
  .ci :global(svg) { width: 65%; height: 65%; stroke-width: 2.25; }
</style>
