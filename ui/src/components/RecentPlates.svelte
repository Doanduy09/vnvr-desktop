<script lang="ts">
  // Plates just read, on the Monitoring page: every vehicle the cameras read
  // live, newest first, without a gate. Rows come in by themselves.
  import { untrack } from 'svelte';
  import { t, currentLanguage } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { keyOf } from '../lib/wall.ts';
  import { mergeNewest } from '../lib/dashboard.ts';
  import { classLabel } from '../lib/event-labels.ts';
  import { confidenceLabel, plateClassName } from '../lib/plates.ts';
  import { errorText } from '../lib/errors.ts';
  import type { PlateHit } from '../core/index.ts';
  import RectangleHorizontal from '@lucide/svelte/icons/rectangle-horizontal';
  import ImageOff from '@lucide/svelte/icons/image-off';
  import Play from '@lucide/svelte/icons/play';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  let { label }: { label: string } = $props();

  const PAGE = 12;
  const MOST = 300;
  const KEY = 'vnvr.monitor.plates.readOnly';
  const saved = () => {
    try {
      return localStorage.getItem(KEY) === '1';
    } catch {
      return false;
    }
  };

  let readOnly = $state(saved());
  let list = $state.raw<PlateHit[]>([]);
  let more = $state(false);
  let loaded = $state(false);
  let older = $state(false);
  let error = $state('');

  let seq = 0;
  /** Reads the newest page again; what was opened below it stays. */
  async function load(afresh = false) {
    const core = app.core;
    if (!core) return;
    const n = ++seq;
    try {
      const r = await core.recentPlates({ limit: PAGE, readOnly });
      if (n !== seq) return;
      const next = mergeNewest(afresh ? [] : list, r.plates, MOST);
      if (next.length === r.plates.length) more = !!r.more;
      list = next;
      error = '';
    } catch (e) {
      if (n === seq) error = errorText(e);
    } finally {
      if (n === seq) loaded = true;
    }
  }

  async function showMore() {
    const core = app.core;
    const last = list.at(-1);
    if (!core || !last || older) return;
    older = true;
    const only = readOnly;
    try {
      const r = await core.recentPlates({ before: last.id, limit: PAGE * 2, readOnly: only });
      if (only !== readOnly || list.at(-1)?.id !== last.id) return;
      list = [...list, ...r.plates];
      more = !!r.more && list.length < MOST;
    } catch (e) {
      error = errorText(e);
    } finally {
      older = false;
    }
  }

  function toggle() {
    readOnly = !readOnly;
    try {
      localStorage.setItem(KEY, readOnly ? '1' : '0');
    } catch {
      // Private window: the choice lasts until the page is left.
    }
    void load(true);
  }

  $effect(() => {
    const core = app.core;
    if (!core) return;
    untrack(() => void load(true));
    // A busy road reads several vehicles a second: at most one reading a second.
    let timer: ReturnType<typeof setTimeout> | undefined;
    const soon = () => {
      timer ??= setTimeout(() => {
        timer = undefined;
        if (!document.hidden) void load();
      }, 1000);
    };
    const off = core.onPlates(soon);
    document.addEventListener('visibilitychange', soon);
    return () => {
      off();
      document.removeEventListener('visibilitychange', soon);
      clearTimeout(timer);
    };
  });

  const today = $derived(new Intl.DateTimeFormat(currentLanguage(), { hour: '2-digit', minute: '2-digit', second: '2-digit' }));
  const other = $derived(new Intl.DateTimeFormat(currentLanguage(), { day: 'numeric', month: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit' }));
  const clock = (iso: string) => {
    const d = new Date(iso);
    return (d.toDateString() === new Date().toDateString() ? today : other).format(d);
  };
  const camera = (h: PlateHit) => app.device(h.deviceId)?.channels.find((c) => c.index === h.channel);
  const img = (b: string) => `data:image/jpeg;base64,${b}`;
</script>

<section class="vn-card rp">
  <div class="vn-section__head">
    <RectangleHorizontal class="vn-ico--lg" />
    <h2>{label}</h2>
    <span class="app-spacer"></span>
    <button class="vn-btn vn-btn--sm {readOnly ? 'vn-btn--soft' : 'vn-btn--ghost'}" aria-pressed={readOnly} onclick={toggle}>{t('Hide unreadable plates')}</button>
  </div>
  {#if error}
    <div class="vn-banner vn-banner--warn" role="alert"><TriangleAlert /><div>{error}</div></div>
  {/if}
  {#if !loaded}
    <div class="rp-note" role="status"><LoaderCircle class="app-spin" />{t('Loading…')}</div>
  {:else if list.length}
    <ul class="rp-list">
      {#each list as h (h.id)}
        {@const cam = camera(h)}
        <li class="rp-item">
          <span class="rp-veh">{#if h.vehicleJpeg}<img data-zoom src={img(h.vehicleJpeg)} alt={t('Vehicle')} />{:else}<ImageOff />{/if}</span>
          <div class="rp-text">
            <span class="rp-row">
              {#if h.plateJpeg}<img data-zoom class="rp-plate" src={img(h.plateJpeg)} alt={t('Plate')} />{/if}
              {#if h.plate}<b class="vn-plate rp-num">{h.display || h.plate}</b>{:else}<b class="rp-none">{t('Unreadable')}</b>{/if}
            </span>
            <span class="rp-row rp-meta">
              {#if h.plate}<span class="rp-sure rp-sure--{h.confidence}">{confidenceLabel(h.confidence)}</span>{/if}
              <span>{h.className ? plateClassName(h.className) : classLabel(h.class === 'motorcycle' ? 'motorbike' : h.class)}</span>
            </span>
            <span class="rp-meta">{clock(h.first)} · {cam?.name ?? t('Removed camera')}</span>
          </div>
          {#if cam}
            <button class="vn-btn vn-btn--ghost vn-btn--icon" title={t('Open this camera in Playback')} aria-label={t('Open this camera in Playback')}
              onclick={() => app.openPlayback(keyOf(h.deviceId, h.channel), Date.parse(h.first) - 5000)}><Play /></button>
          {/if}
        </li>
      {/each}
    </ul>
    {#if more}<button class="vn-btn vn-btn--ghost vn-btn--sm rp-more" disabled={older} onclick={showMore}>{t('Show more')}</button>{/if}
  {:else if !error}
    <p class="rp-note">{readOnly ? t('No plate was read yet.') : t('No vehicle was seen yet. Plates are read on cameras with plate reading turned on in their AI settings.')}</p>
  {/if}
</section>

<style>
  .rp { gap: var(--space-3); min-width: 0; }
  .rp-note { display: flex; align-items: center; gap: var(--space-2); margin: 0; font-size: 13px; color: var(--ink-muted); }
  .rp-list { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(min(330px, 100%), 1fr)); gap: var(--space-2); }
  .rp-item { display: flex; align-items: center; gap: var(--space-3); padding: var(--space-2); border: 1px solid var(--line-100); border-radius: var(--radius-sm, 4px); min-width: 0; }
  .rp-veh { flex: none; display: grid; place-items: center; width: 104px; height: 72px; border-radius: 4px; overflow: hidden; background: var(--bg-200); color: var(--ink-muted); }
  .rp-veh img { width: 100%; height: 100%; object-fit: cover; }
  .rp-text { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 4px; }
  .rp-row { display: flex; align-items: center; flex-wrap: wrap; gap: 4px var(--space-2); }
  .rp-plate { display: block; max-height: 26px; max-width: 84px; border-radius: 3px; }
  .rp-num { font-size: 15px; letter-spacing: .02em; }
  .rp-none { font-size: 13px; font-weight: 500; color: var(--ink-muted); }
  .rp-meta { font-size: 12px; color: var(--ink-muted); font-variant-numeric: tabular-nums; }
  .rp-sure--high { color: var(--ok, #1a7f37); }
  .rp-sure--medium { color: var(--warn); }
  .rp-sure--low { color: var(--danger, #c62828); }
  .rp-more { align-self: flex-start; }
</style>
