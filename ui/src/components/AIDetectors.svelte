<script lang="ts">
  // AI › Models: the built-in model, model packs and HTTP plugins. One is
  // the default; a camera can use others (AIModelsEditor).
  import { t, currentLanguage } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { aiErrorText, detectorKindLabel, modelName } from '../lib/ai-text.ts';
  import { classLabel } from '../lib/event-labels.ts';
  import { formatBytes } from '../lib/ai.ts';
  import { openExternal, type AIDetector, type AIMarketModel, type AIStatus } from '../core/index.ts';
  import { isTauri } from '../core/tauri.ts';
  import { MARKET_URL } from '../lib/ai-cloud.ts';
  import Dialog from './Dialog.svelte';
  import AIAddModelDialog, { type AddFrom } from './AIAddModelDialog.svelte';
  import AICloudServices from './AICloudServices.svelte';
  import Boxes from '@lucide/svelte/icons/boxes';
  import Cpu from '@lucide/svelte/icons/cpu';
  import Package from '@lucide/svelte/icons/package';
  import Plug from '@lucide/svelte/icons/plug';
  import Plus from '@lucide/svelte/icons/plus';
  import Trash from '@lucide/svelte/icons/trash';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';

  interface Props {
    /** The models on this computer, or the AI providers. */
    part?: 'models' | 'online';
    /** The detector in use (from ai.status). */
    active: string | undefined;
    /** The built-in model file that runs (from ai.status). */
    model?: string;
    /** Cameras with AI on per model. */
    cameras?: Record<string, number>;
    /** A new status after switching detector. */
    onstatus: (s: AIStatus) => void;
  }
  let { part = 'models', active, model, cameras = {}, onstatus }: Props = $props();

  let list = $state<AIDetector[]>([]);
  let listActive = $state('');
  let loadError = $state('');
  let busy = $state<string | null>(null);
  let actionError = $state('');
  let tests = $state<Record<string, { busy: boolean; ok?: boolean; text?: string }>>({});
  let removing = $state<AIDetector | null>(null);
  let adding = $state<{ from: AddFrom; model?: string } | null>(null);
  let services = $state(0);
  /** Newer versions in the library, by id. */
  let updates = $state<Record<string, AIMarketModel>>({});

  const inUse = $derived(active ?? listActive);

  async function load() {
    if (!app.core) return;
    try {
      const r = await app.core.aiDetectors();
      list = r.detectors ?? [];
      listActive = r.active;
      loadError = '';
      void findUpdates();
    } catch (e) {
      loadError = aiErrorText(e);
    }
  }

  async function findUpdates() {
    if (!list.some((d) => d.market)) return;
    const m = await app.core?.aiMarket().catch(() => null);
    updates = Object.fromEntries((m?.models ?? []).filter((x) => x.state === 'update' && !x.tooNew).map((x) => [x.id, x]));
  }

  $effect(() => {
    if (app.core) void load();
  });

  async function use(d: AIDetector) {
    if (!app.core) return;
    busy = d.id;
    actionError = '';
    try {
      onstatus(await app.core.aiSelectDetector(d.id));
      listActive = d.id;
    } catch (e) {
      actionError = aiErrorText(e);
    } finally {
      busy = null;
    }
  }

  async function test(d: AIDetector) {
    if (!app.core) return;
    tests[d.id] = { busy: true };
    try {
      const r = await app.core.aiTestDetector(d.id);
      // The sidecar's own English words: shown as they are.
      tests[d.id] = r.ok
        ? { busy: false, ok: true, text: r.ms !== undefined ? t('Works · {ms} ms per picture', { ms: Math.round(r.ms) }) : t('Works') }
        : { busy: false, ok: false, text: r.error ?? t('Did not work') };
    } catch (e) {
      tests[d.id] = { busy: false, ok: false, text: aiErrorText(e) };
    }
  }

  async function remove() {
    const d = removing;
    if (!app.core || !d) return;
    busy = d.id;
    actionError = '';
    try {
      await app.core.aiRemoveDetector(d.id);
      removing = null;
      await load();
    } catch (e) {
      actionError = aiErrorText(e);
      removing = null;
    } finally {
      busy = null;
    }
  }

  async function added(d: AIDetector, useNow: boolean) {
    adding = null;
    await load();
    if (useNow) await use(d);
  }

  // A model saved as a pack can be added on another computer, or shared.
  const desktop = isTauri();
  let exporting = $state<AIDetector | null>(null);
  let folder = $state('');
  let saved = $state('');
  let exportError = $state('');
  let saving = $state(false);
  function startExport(d: AIDetector) {
    exporting = d;
    saved = exportError = '';
  }
  async function pickFolder() {
    const { invoke } = await import('@tauri-apps/api/core');
    const p = await invoke<string | null>('pick_folder', { title: t('Choose where to save the pack') }).catch(() => null);
    if (p) await save(p);
  }
  async function save(to: string) {
    if (!app.core || !exporting) return;
    saving = true;
    exportError = '';
    try {
      saved = await app.core.aiModelExport(exporting.id, to);
    } catch (e) {
      exportError = aiErrorText(e);
    } finally {
      saving = false;
    }
  }

  const kindIcon = (k: AIDetector['kind']) => (k === 'builtin' ? Cpu : k === 'pack' ? Package : Plug);
  const origin = (d: AIDetector) => {
    if (d.kind === 'http') return d.url ?? '';
    return (d.source ?? '').replace(/^https?:\/\//, '');
  };
</script>

{#if part === 'models'}
<section class="vn-section">
  <div class="vn-section__head">
    <Boxes class="vn-ico--lg" />
    <h2>{t('Models on this computer')}</h2>
    <span class="app-spacer"></span>
    <button class="vn-btn vn-btn--primary" onclick={() => (adding = { from: 'market' })}><Plus />{t('Add a model')}</button>
  </div>
  <div class="vn-card app-ai-card">
    {#if loadError}
      <div class="vn-banner vn-banner--danger" role="alert"><div>{loadError}</div></div>
    {/if}
    {#each list as d (d.id)}
      {@const Icon = kindIcon(d.kind)}
      {@const res = tests[d.id]}
      <div class="vn-row app-ai-det">
        <span class="app-ai-det__icon"><Icon /></span>
        <div class="vn-row__main">
          <div class="app-ai-det__title">
            <b>{d.kind === 'builtin' ? modelName(d, model) : d.name}</b>
            {#if d.version}<span class="vn-mono app-ai-muted">{d.version}</span>{/if}
            <span class="vn-badge">{d.market ? t('Library') : detectorKindLabel(d.kind)}</span>
            {#if d.id === inUse}<span class="vn-badge vn-badge--ok"><span class="vn-badge__dot"></span>{t('Default')}</span>{/if}
            {#if d.id === 'builtin-nano'}<span class="vn-badge">{t('Light model')}</span>{/if}
            {#if cameras[d.id]}<span class="vn-badge">{t('{count, plural, one {# camera} other {# cameras}}', { count: cameras[d.id] })}</span>{/if}
          </div>
          <div class="app-ai-chips">{#each d.classes as c (c)}<span class="app-ai-chip">{classLabel(c)}</span>{/each}</div>
          <span class="app-ai-det__meta">
            {#if d.license}{t('License: {license}', { license: d.license })}{/if}
            {#if d.license && origin(d)} · {/if}
            {#if origin(d)}<span class="vn-mono" title={d.source ?? d.url}>{origin(d)}</span>{/if}
            {#if d.bytes} · {formatBytes(d.bytes)}{/if}
          </span>
          {#if d.error}<span class="app-ai-err">{t(d.error)}</span>{/if}
          {#if res && !res.busy}<span class={res.ok ? 'app-ai-ok' : 'app-ai-err'}>{res.text}</span>{/if}
        </div>
        <div class="app-ai-det__actions">
          {#if updates[d.id]}<button class="vn-btn vn-btn--primary" disabled={busy !== null} onclick={() => (adding = { from: 'market', model: d.id })}>{t('Update to {version}', { version: updates[d.id]!.version })}</button>{/if}
          {#if d.id !== inUse}
            <button class="vn-btn vn-btn--soft" disabled={busy !== null || !!d.error} onclick={() => void use(d)}>
              {#if busy === d.id}<LoaderCircle class="app-spin" />{/if}{t('Use by default')}
            </button>
          {/if}
          <button class="vn-btn vn-btn--ghost" disabled={res?.busy} onclick={() => void test(d)}>
            {#if res?.busy}<LoaderCircle class="app-spin" />{/if}{t('Test')}
          </button>
          {#if d.kind === 'pack'}<button class="vn-btn vn-btn--ghost" onclick={() => startExport(d)}>{t('Save as a pack')}</button>{/if}
          {#if d.kind !== 'builtin'}
            <button class="vn-btn vn-btn--ghost vn-btn--icon" disabled={d.id === inUse || !!cameras[d.id] || busy !== null} aria-label={t('Remove {name}', { name: d.name })}
              title={d.id === inUse || cameras[d.id] ? t('In use: choose another model first.') : t('Remove {name}', { name: d.name })} onclick={() => (removing = d)}><Trash /></button>
          {/if}
        </div>
      </div>
    {/each}
    {#if actionError}<div class="vn-banner vn-banner--danger" role="alert"><div>{actionError}</div></div>{/if}
    <p class="app-ai-small">{t('The default model works on every camera that has no model of its own. Choose models for one camera, or one zone, in that camera’s AI settings.')}</p>
    <p class="app-ai-small">{t('These models look at the video on this computer or your local network; it is not sent to the internet.')}</p>
  </div>
</section>
{:else}
<AICloudServices version={services} onadd={() => (adding = { from: 'service' })} />
{/if}
<AIAddModelDialog open={!!adding} from={adding?.from} model={adding?.model} onclose={() => (adding = null)} onadded={(d, u) => void added(d, u)} onservice={() => services++} />

<Dialog open={!!removing} size="sm" title={t('Remove {name}?', { name: removing?.name ?? '' })} onclose={() => (removing = null)}>
  <p>{removing?.kind === 'pack' ? t('The model files are deleted from VNVR. Past detections and their pictures are kept.') : t('VNVR stops using this plugin. Past detections and their pictures are kept.')}</p>
  {#snippet footer()}
    <button class="vn-btn" onclick={() => (removing = null)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--danger" disabled={busy !== null} onclick={() => void remove()}>{t('Remove')}</button>
  {/snippet}
</Dialog>

<Dialog open={!!exporting} title={t('Save {name} as a pack', { name: exporting?.name ?? '' })} onclose={() => !saving && (exporting = null)}>
  {#if saved}
    <p>{t('Saved: {path}', { path: saved })}</p>
    <p>{t('To contribute it to the library, open the .zip, fill in the licence and the source in vnvr-model.json, then follow the library’s guide. A maintainer reads every model before it is listed.')}</p>
  {:else}
    <p>{t('The pack is a .zip with the model and its description. Add it to VNVR on another computer, or contribute it to the model library.')}</p>
    <p>{t('Anyone who has the file can use the model. Check that its licence and training data let you pass it on.')}</p>
    {#if !desktop}
      <div class="vn-field"><label for="ai-export-dir">{t('Folder on the computer VNVR runs on')}</label>
        <input id="ai-export-dir" class="vn-input vn-input--mono" bind:value={folder} spellcheck="false" autocomplete="off" disabled={saving} /></div>
    {/if}
  {/if}
  {#if exportError}<div class="vn-banner vn-banner--danger" role="alert"><div>{exportError}</div></div>{/if}
  {#snippet footer()}
    {#if saved}
      <button class="vn-btn" onclick={() => void openExternal(`${MARKET_URL}blob/main/README${currentLanguage().startsWith('vi') ? '.vi' : ''}.md`)}>{t('How to contribute')}</button>
      <button class="vn-btn vn-btn--primary" onclick={() => (exporting = null)}>{t('Done')}</button>
    {:else}
      <button class="vn-btn" disabled={saving} onclick={() => (exporting = null)}>{t('Cancel')}</button>
      <button class="vn-btn vn-btn--primary" disabled={saving || (!desktop && !folder.trim())} onclick={() => void (desktop ? pickFolder() : save(folder.trim()))}>{#if saving}<LoaderCircle class="app-spin" />{/if}{desktop ? t('Choose a folder and save') : t('Save')}</button>
    {/if}
  {/snippet}
</Dialog>
