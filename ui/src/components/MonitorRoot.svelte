<script lang="ts">
  // The second-screen window: only a grid or one camera, to drag to another
  // display and fill it. It follows the view as it is edited in the main
  // window and changes nothing itself.
  import { onMount, tick } from 'svelte';
  import { setLucideProps } from '@lucide/svelte/context';
  import CameraTile from './CameraTile.svelte';
  import Toaster from './Toaster.svelte';
  import { app } from '../lib/app.svelte.ts';
  import { t } from '../lib/i18n.svelte.ts';
  import { monitorGrid, monitorStream, parseMonitor, type MonitorTarget } from '../lib/monitor.ts';
  import { fitCells, tileAt, type ChannelKey } from '../lib/wall.ts';
  import { isTauri, setFullscreen } from '../core/tauri.ts';
  import ChevronLeft from '@lucide/svelte/icons/chevron-left';
  import ChevronRight from '@lucide/svelte/icons/chevron-right';
  import Expand from '@lucide/svelte/icons/expand';
  import Shrink from '@lucide/svelte/icons/shrink';
  import LayoutGrid from '@lucide/svelte/icons/layout-grid';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';

  let { initial }: { initial: MonitorTarget } = $props();

  const GAP = 4;
  const IDLE_MS = 3000;

  // svelte-ignore state_referenced_locally
  let target = $state<MonitorTarget>(initial);
  let page = $state(0);
  /** A grid tile opened on its own (double click). */
  let zoomed = $state<ChannelKey | null>(null);
  let views = $state.raw(app.storedViews());
  let width = $state(0);
  let height = $state(0);
  let fullscreen = $state(false);
  let idle = $state(false);
  /** The window is closing: take the tiles down, so their streams are closed. */
  let closing = $state(false);

  function show(next: MonitorTarget) {
    target = next;
    page = next.kind === 'wall' ? next.page : 0;
    zoomed = null;
    views = app.storedViews();
  }
  // svelte-ignore state_referenced_locally
  show(initial);

  setLucideProps({ size: 16, strokeWidth: 1.75, class: 'vn-ico' });

  const view = $derived(target.kind === 'wall' ? (views.find((v) => v.id === (target as { view: string }).view) ?? views[0]) : undefined);
  const unit = $derived(target.kind === 'wall' && target.unit !== null ? app.wallUnit(target.unit) : undefined);
  const grid = $derived(target.kind === 'wall' ? monitorGrid(view, target.unit === null ? null : (unit?.keys ?? []), target.layout, app.devices, page) : null);
  const solo = $derived(target.kind === 'camera' ? target.key : zoomed && grid?.slots.includes(zoomed) ? zoomed : null);
  const slots = $derived(grid ? grid.slots : [solo]);
  const cells = $derived(grid ? fitCells(width, height, grid.cols, grid.rows, GAP) : null);
  const big = $derived(fitCells(width, height, 1, 1, 0));
  const title = $derived(solo ? (app.lookup(solo).channel?.name ?? '') : (unit?.name ?? view?.name ?? ''));
  const nothing = $derived(grid ? !grid.slots.some(Boolean) && grid.pages < 2 : !app.lookup(solo).channel);

  // Auto-tour, as on the main wall; not while one camera is shown.
  $effect(() => {
    if (!app.tourSeconds || solo || !grid || grid.pages < 2) return;
    const id = setInterval(() => (page = (grid?.page ?? 0) + 1), app.tourSeconds * 1000);
    return () => clearInterval(id);
  });

  async function syncFullscreen() {
    if (!isTauri()) {
      fullscreen = !!document.fullscreenElement;
      return;
    }
    const { getCurrentWindow } = await import('@tauri-apps/api/window');
    fullscreen = await getCurrentWindow().isFullscreen();
  }

  async function toggleFullscreen() {
    await setFullscreen(!fullscreen);
    await syncFullscreen();
  }

  // The bar and the pointer go away while nobody moves the mouse.
  let idleTimer: ReturnType<typeof setTimeout> | undefined;
  function stir() {
    idle = false;
    clearTimeout(idleTimer);
    idleTimer = setTimeout(() => (idle = true), IDLE_MS);
  }

  function onKey(e: KeyboardEvent) {
    stir();
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === 'f' || e.key === 'F') void toggleFullscreen();
    else if (e.key === 'Escape') {
      if (fullscreen) void toggleFullscreen();
      else zoomed = null;
    } else if ((e.key === 'ArrowRight' || e.key === 'PageDown') && grid) page = grid.page + 1;
    else if ((e.key === 'ArrowLeft' || e.key === 'PageUp') && grid) page = grid.page - 1;
  }

  onMount(() => {
    void app.init();
    stir();
    // Edits made in the main window reach this one through the shared storage.
    let last = JSON.stringify(views);
    const follow = () => {
      const next = app.storedViews();
      const text = JSON.stringify(next);
      if (text !== last) {
        last = text;
        views = next;
      }
    };
    window.addEventListener('storage', follow);
    const poll = setInterval(follow, 2000);
    const off: Promise<() => void>[] = [];
    if (isTauri()) {
      off.push(
        import('@tauri-apps/api/event').then(({ listen }) =>
          listen<string>('monitor://show', (e) => {
            const next = parseMonitor(`?${e.payload}`);
            if (next) show(next);
          }),
        ),
      );
      off.push(
        import('@tauri-apps/api/window').then(({ getCurrentWindow }) =>
          getCurrentWindow().onCloseRequested(async () => {
            closing = true;
            await tick();
            // Let the live.close calls leave before the webview goes.
            await new Promise((r) => setTimeout(r, 150));
          }),
        ),
      );
    }
    return () => {
      window.removeEventListener('storage', follow);
      clearInterval(poll);
      clearTimeout(idleTimer);
      for (const p of off) void p.then((f) => f());
    };
  });
</script>

<svelte:window onkeydown={onKey} onpointermove={stir} onpointerdown={stir} onresize={() => void syncFullscreen()} />
<svelte:document onfullscreenchange={() => void syncFullscreen()} />

<main class="app-monitor" class:app-monitor--idle={idle} data-theme="dark">
  <div class="app-monitor__stage" bind:clientWidth={width} bind:clientHeight={height}>
    {#if !app.ready}
      <div class="app-monitor__note" role="status"><LoaderCircle class="app-spin" /> {t('Connecting…')}</div>
    {:else if closing}
      <!-- Nothing: the window is going. -->
    {:else if app.coreError && !app.devices.length}
      <div class="app-monitor__note" role="alert">{t('The VNVR service is not answering.')} {app.coreError}</div>
    {:else if nothing}
      <div class="app-monitor__note">{grid ? t('No cameras in this view yet. Add them on the Live page.') : t('This camera is no longer in VNVR.')}</div>
    {:else}
      <div
        class="app-monitor__grid"
        style:gap="{GAP}px"
        style:width={grid && cells ? `${cells.width}px` : `${big.width}px`}
        style:height={grid && cells ? `${cells.height}px` : `${big.height}px`}
        style:grid-template-columns="repeat({grid?.cols ?? 1}, minmax(0, 1fr))"
        style:grid-template-rows="repeat({grid?.rows ?? 1}, minmax(0, 1fr))"
      >
        <!-- A camera opened from the grid is its own tile laid over it: the others stay, so no stream reopens. -->
        {#each slots as key, i (key ?? `empty:${grid?.page}:${i}`)}
          {@const { device, channel } = app.lookup(key)}
          {@const place = grid ? tileAt(grid.layout, grid.extra, i) : undefined}
          {@const alone = !!solo && key === solo}
          <div
            class="app-cell"
            class:app-cell--hidden={!!solo && !alone}
            class:app-monitor__solo={alone}
            style:width={alone ? `${big.width}px` : null}
            style:height={alone ? `${big.height}px` : null}
            style:grid-column={place && !alone ? `${place.x + 1} / span ${place.w}` : null}
            style:grid-row={place && !alone ? `${place.y + 1} / span ${place.h}` : null}
          >
            <CameraTile
              bare
              {device}
              {channel}
              channelKey={key}
              number={i + 1}
              stream={grid ? monitorStream(grid.layout, i % slots.length, !!unit) : 'main'}
              selected={false}
              maximized={alone}
              onselect={() => {}}
              onmaximize={() => (zoomed = zoomed ? null : key)}
            />
          </div>
        {/each}
      </div>
    {/if}
  </div>

  {#if app.ready}
    <div class="app-monitor__bar" role="toolbar" aria-label={t('Second screen')}>
      <span class="app-monitor__title">{title}</span>
      {#if grid && grid.pages > 1 && !solo}
        <button class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Previous page')} title={t('Previous page (Page Up)')} onclick={() => (page = grid.page - 1)}><ChevronLeft /></button>
        <span aria-live="polite">{t('Page {page} of {count}', { page: grid.page + 1, count: grid.pages })}</span>
        <button class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Next page')} title={t('Next page (Page Down)')} onclick={() => (page = grid.page + 1)}><ChevronRight /></button>
      {/if}
      {#if grid && solo}
        <button class="vn-btn vn-btn--ghost" onclick={() => (zoomed = null)}><LayoutGrid />{t('Back to the grid')}</button>
      {/if}
      <button class="vn-btn vn-btn--ghost" onclick={() => void toggleFullscreen()}>
        {#if fullscreen}<Shrink />{t('Exit full screen')}{:else}<Expand />{t('Full screen')}{/if}
      </button>
    </div>
  {/if}
  <Toaster />
</main>
