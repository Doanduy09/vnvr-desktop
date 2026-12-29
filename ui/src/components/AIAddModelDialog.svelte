<script lang="ts" module>
  export type AddFrom = 'market' | 'local' | 'link' | 'service';
</script>

<script lang="ts">
  // Everything that can look at a camera is added here: a model of the market,
  // the user's own from this computer or a link, or an AI provider.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { classLabel } from '../lib/event-labels.ts';
  import type { AICloud, AIDetector } from '../core/index.ts';
  import Dialog from './Dialog.svelte';
  import AIMarket from './AIMarket.svelte';
  import AIPackForm from './AIPackForm.svelte';
  import AIPluginForm from './AIPluginForm.svelte';
  import AIServiceForm from './AIServiceForm.svelte';
  import ArrowLeft from '@lucide/svelte/icons/arrow-left';
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import Cloud from '@lucide/svelte/icons/cloud';
  import HardDrive from '@lucide/svelte/icons/hard-drive';
  import Link from '@lucide/svelte/icons/link';
  import Store from '@lucide/svelte/icons/store';

  interface Props {
    open: boolean;
    from?: AddFrom;
    /** Open this model of the market at once. */
    model?: string;
    /** Added for this camera: it is used there without asking where. */
    camera?: string;
    onclose: () => void;
    onadded: (d: AIDetector, use: boolean) => void;
    onservice?: (c: AICloud) => void;
  }
  let { open, from = 'market', model, camera, onclose, onadded, onservice }: Props = $props();

  let tab = $state<AddFrom>('market');
  let lan = $state(false);
  let busy = $state(false);
  let done = $state<{ d: AIDetector; ms?: number; error?: string } | null>(null);
  let service = $state('');
  let tabsEl = $state<HTMLElement>();

  $effect(() => {
    if (!open) return;
    tab = from;
    lan = false;
    busy = false;
    done = null;
    service = '';
  });

  const TABS: { id: AddFrom; icon: typeof Store; label: () => string }[] = [
    { id: 'market', icon: Store, label: () => t('Model market') },
    { id: 'local', icon: HardDrive, label: () => t('From this computer') },
    { id: 'link', icon: Link, label: () => t('From a link') },
    { id: 'service', icon: Cloud, label: () => t('AI provider') },
  ];

  function select(id: AddFrom) {
    if (busy) return;
    tab = id;
    lan = false;
  }
  function onKey(e: KeyboardEvent) {
    const step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
    if (!step || busy) return;
    e.preventDefault();
    select(TABS[(TABS.findIndex((x) => x.id === tab) + step + TABS.length) % TABS.length]!.id);
    requestAnimationFrame(() => tabsEl?.querySelector<HTMLElement>('[aria-selected="true"]')?.focus());
  }

  function close() {
    // Closing stops a download: nothing goes on unseen.
    if (busy) void app.core?.aiAddCancel().catch(() => {});
    if (done) onadded(done.d, false);
    else onclose();
  }
</script>

<Dialog {open} size="lg" title={camera ? t('Add a model for {name}', { name: camera }) : t('Add a model')} onclose={close}>
  {#snippet tabs()}
    {#if !done && !service}
      <div class="vn-tabs" role="tablist" aria-label={t('Where the model comes from')} bind:this={tabsEl}>
        {#each TABS as x (x.id)}
          <button type="button" role="tab" id="addm-{x.id}" aria-controls="addm-panel" aria-selected={tab === x.id} tabindex={tab === x.id ? 0 : -1} disabled={busy && tab !== x.id} onclick={() => select(x.id)} onkeydown={onKey}><x.icon />{x.label()}</button>
        {/each}
      </div>
    {/if}
  {/snippet}
  {#if done}
    <div class="app-ai-result" role="status">
      <CircleCheck />
      <div>
        <b>{done.d.name}{done.d.version ? ` ${done.d.version}` : ''}</b>
        <span class="app-ai-result__meta">{done.ms !== undefined ? t('Added. It answered the test picture in {ms} ms.', { ms: Math.round(done.ms) }) : t('Added and ready to use.')}</span>
        <div class="app-ai-chips">{#each done.d.classes as c (c)}<span class="app-ai-chip">{classLabel(c)}</span>{/each}</div>
        {#if done.d.license}<span class="app-ai-result__meta">{t('License: {license}', { license: done.d.license })}</span>{/if}
      </div>
    </div>
    {#if done.error}<div class="vn-banner vn-banner--warn" role="alert"><div><b>{t('Added, but a test picture failed:')}</b> <span class="vn-mono">{done.error}</span></div></div>{/if}
    <p>{camera ? t('It is added to this camera when you save the camera’s AI settings.') : t('To use it, open the AI settings of a camera and add it there. Or make it the default for every camera without a model of its own.')}</p>
  {:else if service}
    <div class="app-ai-result" role="status">
      <CircleCheck />
      <div><b>{service}</b><span class="app-ai-result__meta">{t('Added and ready to use.')}</span></div>
    </div>
    <p>{t('No picture is sent yet. Open the AI settings of a camera, click “Detect something else” and add a question.')}</p>
  {:else}
    <div id="addm-panel" class="addm" role="tabpanel" aria-labelledby="addm-{tab}">
      {#key tab}
        {#if tab === 'market'}
          <AIMarket start={model} bind:busy onadded={(d) => (done = { d })} />
        {:else if tab === 'service' && lan}
          <div class="addm-back"><button type="button" class="vn-btn vn-btn--ghost" disabled={busy} onclick={() => (lan = false)}><ArrowLeft />{t('All providers')}</button></div>
          <AIPluginForm bind:busy onadded={(d, n) => (done = { d, ...n })} />
        {:else if tab === 'service'}
          <AIServiceForm bind:busy onlan={() => (lan = true)} onsaved={(c, name) => { onservice?.(c); service = name; }} />
        {:else}
          <AIPackForm from={tab} bind:busy onadded={(d) => (done = { d })} />
        {/if}
      {/key}
    </div>
  {/if}
  {#snippet footer()}
    {#if done}
      {#if !camera}<button class="vn-btn" onclick={() => onadded(done!.d, true)}>{t('Make it the default')}</button>{/if}
      <button class="vn-btn vn-btn--primary" onclick={() => onadded(done!.d, false)}>{camera ? t('Add to this camera') : t('Done')}</button>
    {:else if service}
      <button class="vn-btn vn-btn--primary" onclick={onclose}>{t('Done')}</button>
    {:else}
      <button class="vn-btn" onclick={close}>{busy ? t('Stop and close') : t('Close')}</button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .vn-tabs button { display: inline-flex; align-items: center; gap: var(--space-2); }
  .vn-tabs button :global(svg) { width: 17px; height: 17px; }
  .addm-back { margin-left: calc(-1 * var(--space-4)); }
  .addm { display: flex; flex-direction: column; gap: var(--space-4); min-height: 420px; }
</style>
