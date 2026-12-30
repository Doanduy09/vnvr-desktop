<script lang="ts">
  import type { Component } from 'svelte';
  import type { Tone } from '../../lib/flows/blocks.ts';
  interface Props {
    icon: Component<any>;
    tone: Tone;
    small?: boolean;
    round?: boolean;
  }
  let { icon: Icon, tone, small = false, round = false }: Props = $props();
</script>

<span class="fi fi--{tone}" class:fi--sm={small} class:fi--round={round} aria-hidden="true"><Icon /></span>

<style>
  .fi { width: 36px; height: 36px; border-radius: var(--radius-lg); display: inline-flex; align-items: center; justify-content: center; flex: none; color: #fff; }
  .fi :global(svg) { width: 20px; height: 20px; }
  .fi--sm { width: 28px; height: 28px; border-radius: var(--radius-md); }
  .fi--sm :global(svg) { width: 16px; height: 16px; }
  .fi--round { border-radius: 50%; }
  /* A logo keeps its own colours and shape and fills the tile; the fine edge
     keeps a white one visible on a white page. */
  .fi--logo { filter: drop-shadow(0 0 1px var(--line-200)); }
  .fi--logo :global(svg), .fi--logo.fi--sm :global(svg) { width: 100%; height: 100%; }
  .fi--brand { background: var(--brand-gradient); }
  .fi--indigo { background: var(--tone-indigo); }
  .fi--amber { background: var(--tone-amber); color: #1c1400; }
  .fi--violet { background: var(--tone-violet); }
  .fi--green { background: var(--tone-green); }
  .fi--plain { background: var(--bg-300); color: var(--ink); }
</style>
