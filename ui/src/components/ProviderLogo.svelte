<script lang="ts">
  // The logo of an AI provider; a server of the user's own has a plain icon.
  import Server from '@lucide/svelte/icons/server';
  import { PROVIDER_LOGOS } from '../lib/provider-logos.ts';
  import type { AICloudKind } from '../core/index.ts';

  interface Props {
    kind: AICloudKind;
    size?: number;
  }
  let { kind, size = 20 }: Props = $props();
  const logo = $derived(PROVIDER_LOGOS[kind]);
</script>

{#if logo}<svg class="plogo" viewBox="0 0 24 24" width={size} height={size} style:color={logo.color} aria-hidden="true"><path d={logo.d} /></svg>
{:else}<Server {size} />{/if}

<style>
  .plogo { flex: none; fill: currentColor; stroke: none; }
</style>
