<script lang="ts">
  // The frame of a violation with the object outlined; the picture is unaltered.
  import ImageOff from '@lucide/svelte/icons/image-off';
  import type { AIViolation } from '../core/index.ts';
  import { app } from '../lib/app.svelte.ts';
  import { boxStyle } from '../lib/ai-rules.ts';
  import { violationPicture } from '../lib/event-pictures.ts';

  let { violation, box = false }: { violation: AIViolation; box?: boolean } = $props();
  let url = $state<string | null>(null);
  const outline = $derived(box ? boxStyle(violation) : null);

  $effect(() => {
    const id = violation.id;
    url = null;
    if (!app.core || !(violation.pictures & 1)) return;
    let live = true;
    void violationPicture(app.core, id).then((u) => { if (live) url = u; });
    return () => { live = false; };
  });
</script>

{#if url}
  <span class="vp"><img data-zoom={box ? '' : undefined} src={url} alt="" />{#if outline}<span class="vp-box" style={outline} aria-hidden="true"></span>{/if}</span>
{:else if !(violation.pictures & 1)}<ImageOff />{/if}

<style>
  .vp { position: relative; display: block; width: 100%; height: 100%; }
  .vp img { display: block; width: 100%; height: 100%; }
  .vp-box { position: absolute; box-sizing: border-box; border: 2px solid var(--danger); border-radius: 3px; pointer-events: none; }
</style>
