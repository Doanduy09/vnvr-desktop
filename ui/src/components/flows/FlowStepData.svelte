<script lang="ts">
  // What a block took in and passed on in the run on the drawing.
  import type { FlowNode, FlowStep } from '../../core/index.ts';
  import { t } from '../../lib/i18n.svelte.ts';
  import { app } from '../../lib/app.svelte.ts';
  import { flows } from '../../lib/flows/flows.svelte.ts';
  import { isFirst, nodeOf, portsOf } from '../../lib/flows/graph.ts';
  import { dataRows, portText, titleOf } from '../../lib/flows/blocks.ts';

  import JsonTree from './JsonTree.svelte';

  interface Props {
    node: FlowNode;
    step: FlowStep;
  }
  let { node, step }: Props = $props();
  const f = $derived(flows.flow!);
  const before = $derived(step.from ? flows.steps?.find((s) => s.node === step.from) : undefined);
  const beforeNode = $derived(before && nodeOf(f, before.node));
  const run = $derived(flows.runId ?? flows.live?.run ?? 0);

  /** By block; '' when no longer kept. */
  let pictures = $state<Record<string, string>>({});
  $effect(() => {
    const core = app.core, id = run;
    let gone = false;
    pictures = {};
    if (core && id) for (const s of [before, step]) if (s?.picture) core.flowPicture(id, s.node).catch(() => '').then((b) => gone || (pictures[s.node] = b));
    return () => (gone = true);
  });
</script>

{#snippet part(title: string, s: FlowStep | undefined, from = '')}
  <section>
    <h4>{title}</h4>
    {#if from}<p>{from}</p>{/if}
    {#if s}
      {@const rows = dataRows(s.data, !!nodeOf(f, s.node)?.cfg.pick)}
      {#if rows.length}<dl>{#each rows as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>{/if}
      {#if s.data?.body}<p>{nodeOf(f, s.node)?.type === 'call' ? t('Data received') : nodeOf(f, s.node)?.type === 'python' ? 'Return' : 'Response'}</p><JsonTree text={s.data.body} label={title} />{/if}
      {#if s.picture}
        {#if s === step && before && pictures[s.node] && pictures[s.node] === pictures[before.node]}<p>{t('The same picture.')}</p>
        {:else if pictures[s.node]}<img src="data:image/jpeg;base64,{pictures[s.node]}" alt={t('Picture in this run')} />
        {:else if pictures[s.node] === ''}<p>{t('The picture is no longer kept. Only those of the last runs are, until VNVR is closed.')}</p>{/if}
      {/if}
      {#if !rows.length && !s.picture && !s.data?.body}<p>{t('No data was kept for this run.')}</p>{/if}
    {/if}
  </section>
{/snippet}

<div class="data" role="group" aria-label={t('Data in this run')}>
  {@render part(t('Took in'), before, beforeNode ? t('From: {name}', { name: titleOf(beforeNode, isFirst(f, beforeNode.id), flows.data) }) : t('The event itself: this block started the run.'))}
  {@render part(t('Passed on'), step)}
  {#if step.port && !step.skip && portsOf(f, node).length > 1}<p class="way">{t('Went on as “{port}”', { port: portText(node, step.port) })}</p>{/if}
  {#if step.error}<p class="bad" role="alert">{t(step.error)}</p>{/if}
</div>

<style>
  .data { display: flex; flex-direction: column; gap: var(--space-3); padding: 12px; border: 1px solid var(--line-100); border-radius: var(--radius-lg); background: var(--bg-200); font-size: 13px; line-height: 18px; }
  section { display: flex; flex-direction: column; gap: 6px; }
  section + section { padding-top: var(--space-3); border-top: 1px solid var(--line-100); }
  h4 { margin: 0; font-size: 13px; line-height: 18px; font-weight: 600; }
  p { margin: 0; color: var(--ink-muted); overflow-wrap: anywhere; }
  dl { display: grid; grid-template-columns: max-content 1fr; gap: 4px 12px; margin: 0; }
  dt { color: var(--ink-muted); }
  dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
  img { display: block; width: 100%; border-radius: var(--radius-md); }
  .way { color: var(--ink); font-weight: 600; }
  .bad { color: var(--danger); }
</style>
