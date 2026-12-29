<script lang="ts">
  // "What should this camera detect?" Things models know, on this computer or
  // in the library, and situations an AI provider can be asked about.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { modelName } from '../lib/ai-text.ts';
  import { formatBytes } from '../lib/ai.ts';
  import { classLabel } from '../lib/event-labels.ts';
  import { things, type Chosen, type Thing } from '../lib/ai-detect.ts';
  import { MAX_CHECKS, presets, type Preset } from '../lib/ai-cloud.ts';
  import type { AIDetector, AIMarketModel, Zone } from '../core/index.ts';
  import Dialog from './Dialog.svelte';
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import CloudIcon from '@lucide/svelte/icons/cloud';
  import MessageCircleQuestion from '@lucide/svelte/icons/message-circle-question-mark';
  import PackagePlus from '@lucide/svelte/icons/package-plus';
  import RectangleEllipsis from '@lucide/svelte/icons/rectangle-ellipsis';
  import Search from '@lucide/svelte/icons/search';

  interface Props {
    open: boolean;
    camera: string;
    chosen: Chosen;
    zones: Zone[];
    detectors: AIDetector[];
    active: string;
    model?: string;
    plates: boolean;
    /** How many questions the camera has. */
    asked: number;
    /** The core knows AI providers. */
    online: boolean;
    full: boolean;
    onclose: () => void;
    onthing: (x: Thing) => void;
    onplates: () => void;
    onask: (p: Preset | null) => void;
    onown: () => void;
  }
  let { open, camera, chosen, zones, detectors, active, model, plates, asked, online, full, onclose, onthing, onplates, onask, onown }: Props = $props();

  let query = $state('');
  let market = $state<AIMarketModel[]>([]);
  $effect(() => {
    if (!open) return;
    query = '';
    app.core?.aiMarket().then((m) => (market = m.models), () => {}); // offline: what is here still works
  });

  const plain = (s: string) => s.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/đ/g, 'd');
  const q = $derived(plain(query.trim()));
  const hit = (...s: string[]) => !q || plain(s.join(' ')).includes(q);
  const used = $derived(chosen.models.length ? chosen.models.map((m) => m.id) : [active]);
  const list = $derived(things(chosen, active, zones, detectors, market).filter((x) => hit(classLabel(x.cls), x.cls, x.detector?.name ?? '', ...Object.values(x.market?.description ?? {}))));
  const asks = $derived(online ? presets(undefined).filter((p) => hit(p.name, p.question)) : []);
  const showPlates = $derived(hit(t('Licence plates')));
  /** A model more than the camera may have. */
  const blocked = (x: Thing) => !x.on && full && !(x.detector && used.includes(x.detector.id));
</script>

<Dialog {open} size="lg" title={t('What should {name} detect?', { name: camera })} {onclose}>
  <div class="pi">
    <label class="pi-find"><Search /><input class="vn-input" type="search" bind:value={query} placeholder={t('Search: phone, dog, asleep…')} aria-label={t('What to detect')} /></label>
    {#if list.length || showPlates}
      <section><h3>{t('Things')}</h3><span class="pi-note">{t('Watched all the time, on this computer.')}</span>
        <div class="pi-grid">
          {#each list as x (x.cls)}
            <button type="button" class="pi-item" disabled={x.on || blocked(x)} onclick={() => onthing(x)}>
              <b>{classLabel(x.cls)}</b>{#if x.on}<CircleCheck />{/if}
              <span>{x.on ? t('On', { context: 'state' }) : x.detector ? modelName(x.detector, model) : t('From the library, {size}', { size: formatBytes(x.market!.bytes) })}</span>
            </button>
          {/each}
          {#if showPlates}<button type="button" class="pi-item" disabled={plates} onclick={onplates}><b>{t('Licence plates')}</b>{#if plates}<CircleCheck />{:else}<RectangleEllipsis />{/if}<span>{plates ? t('On', { context: 'state' }) : t('For a camera close to the road')}</span></button>{/if}
        </div>
        {#if full}<span class="pi-note">{t('This camera has the most models it can use. Remove one to add another.')}</span>{/if}
      </section>
    {/if}
    {#if online}
      <section><h3>{t('Situations')}</h3><span class="pi-note">{asked >= MAX_CHECKS ? t('A camera can have up to {max} questions.', { max: MAX_CHECKS }) : t('A model of an AI provider, such as Claude or Gemini, looks at a still picture from time to time. You need an API key of that provider.')}</span>
        <div class="pi-grid">
          {#each asks as p (p.id)}<button type="button" class="pi-item" disabled={asked >= MAX_CHECKS} onclick={() => onask(p)}><b>{p.name}</b><CloudIcon /><span>{p.question}</span></button>{/each}
          <button type="button" class="pi-item" disabled={asked >= MAX_CHECKS} onclick={() => onask(q ? { id: 'own', name: query.trim().slice(0, 40), question: '' } : null)}>
            <b>{q ? t('Ask about “{text}”', { text: query.trim() }) : t('Your own question')}</b><MessageCircleQuestion /><span>{t('Anything one picture can show')}</span></button>
        </div>
      </section>
    {/if}
    <div class="pi-own"><PackagePlus /><span>{t('Have a model of your own, or a detector on your network?')}</span><button type="button" class="vn-btn vn-btn--soft" disabled={full} onclick={onown}>{t('Add a model')}</button></div>
  </div>
  {#snippet footer()}<button class="vn-btn" onclick={onclose}>{t('Close')}</button>{/snippet}
</Dialog>

<style>
  .pi, .pi section { display: flex; flex-direction: column; gap: var(--space-2); }
  .pi { gap: var(--space-5); min-height: 420px; }
  .pi h3 { margin: 0; font-size: 15px; font-weight: 600; }
  .pi-note { font-size: 13px; color: var(--ink-muted); }
  .pi-find { position: relative; display: flex; }
  .pi-find :global(svg) { position: absolute; left: 12px; top: 50%; width: 16px; height: 16px; transform: translateY(-50%); color: var(--ink-subtle); pointer-events: none; }
  .pi-find input { flex: 1; min-width: 0; padding-left: 36px; }
  .pi-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(210px, 1fr)); gap: var(--space-2); margin-top: var(--space-1); }
  .pi-item { display: grid; grid-template-columns: minmax(0, 1fr) 18px; align-content: start; align-items: center; gap: 2px var(--space-2); padding: var(--space-3); border: 1px solid var(--line-100); border-radius: var(--radius-md); background: var(--bg-100); color: var(--ink); font: inherit; font-size: 14px; text-align: left; cursor: pointer; transition: border-color .15s ease, background .15s ease; }
  .pi-item:hover:not(:disabled) { border-color: var(--brand); background: var(--bg-200); }
  .pi-item:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .pi-item:disabled { cursor: default; background: var(--bg-200); }
  .pi-item b { font-weight: 500; overflow-wrap: anywhere; }
  .pi-item span { grid-column: 1 / -1; font-size: 12px; line-height: 17px; color: var(--ink-muted); }
  .pi-item :global(svg) { width: 18px; height: 18px; color: var(--ink-subtle); }
  .pi-item:disabled :global(svg) { color: var(--ok); }
  .pi-own { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); padding-top: var(--space-3); border-top: 1px solid var(--line-100); font-size: 13px; color: var(--ink-muted); }
  .pi-own > :global(svg) { width: 18px; height: 18px; }
</style>
