<script lang="ts">
  // AI: the models on this computer, the library to get more from, the AI
  // providers, and what of all this is kept encrypted.
  import { untrack, type Component } from 'svelte';
  import { t } from '../lib/i18n.svelte.ts';
  import { app, type ModelsTab } from '../lib/app.svelte.ts';
  import { toast } from '../lib/toast.svelte.ts';
  import { keepScroll } from '../lib/keep-scroll.ts';
  import { aiErrorText } from '../lib/ai-text.ts';
  import { enabledCount, formatBytes } from '../lib/ai.ts';
  import { camerasPerModel } from '../lib/ai-models.ts';
  import type { AIDetector, AIStatus } from '../core/index.ts';
  import Dialog from './Dialog.svelte';
  import AIDetectors from './AIDetectors.svelte';
  import AIMarket from './AIMarket.svelte';
  import Cloud from '@lucide/svelte/icons/cloud';
  import Library from '@lucide/svelte/icons/library-big';
  import Trash from '@lucide/svelte/icons/trash';
  import Lock from '@lucide/svelte/icons/lock';
  import LockOpen from '@lucide/svelte/icons/lock-open';
  import KeyRound from '@lucide/svelte/icons/key-round';
  import ScanFace from '@lucide/svelte/icons/scan-face';
  import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal';
  import Workflow from '@lucide/svelte/icons/workflow';
  import Boxes from '@lucide/svelte/icons/boxes';
  import ShieldCheck from '@lucide/svelte/icons/shield-check';

  const part = $derived(app.modelsTab);
  /** A model of the library is being installed. */
  let installing = $state(false);
  let status = $state<AIStatus | null>(null);
  let sealed = $state<boolean | null>(null);
  let error = $state('');
  let removeOpen = $state(false);
  let busy = $state(false);

  $effect(() => {
    const core = app.core;
    if (!core) return;
    core.aiStatus().then((s) => (status = s), (e) => (error = aiErrorText(e)));
    core.flows().then((r) => (sealed = r.sealed), () => {});
    return core.onAIStatus((s) => (status = s));
  });
  const on = $derived(enabledCount(status));
  const hasFiles = $derived(!!status && status.state !== 'missing' && status.state !== 'downloading' && status.detector.kind === 'builtin');

  async function removeFiles() {
    if (!app.core) return;
    busy = true;
    error = '';
    try {
      status = await app.core.aiRemoveFiles();
    } catch (e) {
      error = aiErrorText(e);
    } finally {
      busy = false;
      removeOpen = false;
    }
  }

  const PARTS: { id: ModelsTab; icon: Component<any>; label: () => string }[] = [
    { id: 'models', icon: Boxes, label: () => t('Models on this computer') },
    { id: 'library', icon: Library, label: () => t('Model library') },
    { id: 'providers', icon: Cloud, label: () => t('AI providers') },
    { id: 'vault', icon: ShieldCheck, label: () => t('Encrypted store') },
  ];
  function onTabKey(e: KeyboardEvent) {
    const step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
    if (!step || installing) return;
    e.preventDefault();
    app.modelsTab = PARTS[(PARTS.findIndex((p) => p.id === part) + step + PARTS.length) % PARTS.length]!.id;
    document.getElementById(`models-tab-${app.modelsTab}`)?.focus();
  }
  // Leaving the page stops a download: nothing goes on unseen.
  $effect(() => () => {
    if (untrack(() => installing)) void app.core?.aiAddCancel().catch(() => {});
  });
  function installed(d: AIDetector) {
    toast(t('{name} is added. Choose it in the AI settings of a camera, or make it the default here.', { name: d.name }));
    installing = false;
    app.modelsTab = 'models';
  }
  interface Kept {
    icon: Component<any>;
    name: string;
    text: string;
    ok: boolean;
  }
  const kept = $derived.by((): Kept[] => [
    { icon: KeyRound, name: t('API keys of AI providers and bots'), text: t('In the key store of this computer’s operating system. VNVR never shows them again.'), ok: true },
    { icon: SlidersHorizontal, name: t('AI settings of the cameras, and what AI providers are asked'), text: t('Encrypted on the disk; the key is in the key store. A copy of the disk cannot be read on another computer.'), ok: sealed !== false },
    { icon: Workflow, name: t('Scenarios, their addresses and what they did'), text: t('Encrypted the same way.'), ok: sealed !== false },
    { icon: ScanFace, name: t('Faces of the people you added'), text: t('Encrypted on the disk; the key is in the key store.'), ok: true },
    { icon: Boxes, name: t('Model files'), text: t('Not encrypted: anybody with access to this computer’s disk can copy them.'), ok: false },
  ]);
</script>

<div class="app-scroll" use:keepScroll>
<div class="app-page app-page--form">
<h1 class="vn-text-title-lg app-page__title">{t('AI')}</h1>
<div class="vn-tabs" role="tablist" aria-label={t('AI')}>
  {#each PARTS as p (p.id)}<button id="models-tab-{p.id}" role="tab" aria-selected={part === p.id} aria-controls="models-panel" tabindex={part === p.id ? 0 : -1} disabled={installing && part !== p.id} onclick={() => (app.modelsTab = p.id)} onkeydown={onTabKey}><p.icon />{p.label()}</button>{/each}
</div>
<div id="models-panel" class="vn-col ais-panel" role="tabpanel" aria-labelledby="models-tab-{part}">
{#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}

{#if part === 'vault'}
  <section class="vn-section">
    <div class="vn-section__head"><ShieldCheck class="vn-ico--lg" /><h2>{t('Encrypted store')}</h2></div>
    {#if sealed === false}
      <div class="vn-banner vn-banner--danger" role="alert"><LockOpen /><div><b>{t('The key of the encrypted settings cannot be read.')}</b> {t('AI settings and scenarios saved before stay locked. Unlock the key store of this computer, then restart VNVR; or restore a backup.')}</div></div>
    {/if}
    <ul class="vn-card ais-list">
      {#each kept as k (k.name)}
        <li><k.icon /><div><b>{k.name}</b><span>{k.text}</span></div>
          <span class="ais-lock" class:ais-lock--ok={k.ok}>{#if k.ok}<Lock />{t('Encrypted')}{:else}<LockOpen />{t('Not encrypted')}{/if}</span></li>
      {/each}
    </ul>
    <p class="vn-card ais-note">{t('A VNVR backup carries the key, protected by the backup passphrase, so the settings open again after a restore.')}</p>
  </section>
{:else if part === 'library'}
  <section class="vn-section">
    <AIMarket page bind:busy={installing} onadded={installed} />
  </section>
{:else}
  <AIDetectors part={part === 'providers' ? 'online' : 'models'} active={status?.detector.id} model={status?.model} cameras={camerasPerModel(status?.channels ?? [])} onstatus={(s) => (status = s)} />
  {#if part === 'models' && hasFiles}
    <section class="vn-card ais-files">
      <div><b>{t('AI files on this computer')}</b>
        <p class="app-ai-small">{on > 0 ? t('Turn AI off on every camera to remove the AI files.') : t('They are downloaded again the next time AI is turned on.')}</p></div>
      <button class="vn-btn vn-btn--ghost" disabled={on > 0} onclick={() => (removeOpen = true)}><Trash />{t('Remove AI files')}</button>
    </section>
  {/if}
{/if}
</div>
</div>
</div>

<Dialog open={removeOpen} size="sm" title={t('Remove the AI files?')} onclose={() => (removeOpen = false)}>
  <p>{status?.detector.bytes ? t('This frees about {size}. They are downloaded again the next time AI is turned on.', { size: formatBytes(status.detector.bytes) }) : t('They are downloaded again the next time AI is turned on.')}</p>
  {#snippet footer()}
    <button class="vn-btn" onclick={() => (removeOpen = false)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--danger" disabled={busy} onclick={() => void removeFiles()}>{t('Remove')}</button>
  {/snippet}
</Dialog>

<style>
  .ais-panel { gap: var(--space-6); }
  .vn-tabs button { display: inline-flex; align-items: center; gap: var(--space-2); }
  .vn-tabs button :global(svg) { width: 17px; height: 17px; }
  .ais-files { flex-direction: row; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: var(--space-4); }
  .ais-files p { margin: 4px 0 0; }
  .ais-list { list-style: none; margin: 0; padding: var(--space-2) var(--space-5); gap: 0; }
  .ais-list li { display: flex; align-items: center; gap: var(--space-4); padding: var(--space-3) 0; }
  .ais-list li + li { border-top: 1px solid var(--line-100); }
  .ais-list li > :global(svg) { width: 20px; height: 20px; flex: none; color: var(--ink-muted); }
  .ais-list li > div { flex: 1; min-width: 0; }
  .ais-list b { display: block; font-size: 14px; font-weight: 600; }
  .ais-list div > span { font-size: 13px; line-height: 18px; color: var(--ink-muted); }
  .ais-note { margin: 0; padding: var(--space-3) var(--space-5); font-size: 13px; line-height: 19px; color: var(--ink-muted); }
  .ais-lock { display: inline-flex; align-items: center; gap: 6px; font-size: 13px; font-weight: 600; white-space: nowrap; color: var(--ink-muted); }
  .ais-lock :global(svg) { width: 16px; height: 16px; }
  .ais-lock--ok { color: var(--ok); }
</style>
