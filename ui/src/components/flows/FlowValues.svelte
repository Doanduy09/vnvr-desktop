<script lang="ts">
  // The values of the last answer (or call) before a block, to use one of them.
  import type { FlowNode } from '../../core/index.ts';
  import { t } from '../../lib/i18n.svelte.ts';
  import { flows } from '../../lib/flows/flows.svelte.ts';
  import { tokenLabel } from '../../lib/flows/blocks.ts';
  import JsonTree from './JsonTree.svelte';

  interface Props {
    node: FlowNode;
    kind: 'reply' | 'data';
    picked?: string;
    onpick: (path: string) => void;
  }
  let { node, kind, picked, onpick }: Props = $props();
  const got = $derived(flows.sampleFor(node.id, kind));
</script>

{#if got.source}
  <details open={picked !== undefined}>
    <summary>{t('Choose a value in “{name}”', { name: tokenLabel(kind) })}</summary>
    {#if got.text}<JsonTree text={got.text} label={tokenLabel(kind)} {picked} {onpick} />
    {:else}
      <p>{kind === 'reply' ? t('No answer seen yet. Open the block that calls the API and send it once, then its values appear here.') : t('Nothing received yet. Open the block that receives the webhook to get or paste a sample, then its values appear here.')}</p>
      <button type="button" class="vn-btn vn-btn--soft" onclick={() => flows.select(got.source!)}>{t('Open that block')}</button>
    {/if}
  </details>
{/if}

<style>
  details { font-size: 13px; line-height: 18px; }
  summary { cursor: pointer; font-weight: 600; color: var(--brand); }
  details[open] summary { margin-bottom: 8px; }
  p { margin: 0 0 8px; color: var(--ink-muted); }
</style>
