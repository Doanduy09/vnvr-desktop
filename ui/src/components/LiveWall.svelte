<script lang="ts">
  import { guard, guardBar } from '../lib/guard.svelte.ts';
  import { followAI } from '../lib/ai-cams.svelte.ts';
  import GuardWall from './GuardWall.svelte';
  import { dropTarget, type DropZone } from '../lib/drag.ts';
  // Live view: device column, toolbar (paging, Auto-Tour), tile grid and the right panel.
  import { untrack, tick } from 'svelte';
  import NoDevices from './NoDevices.svelte';
  import { t } from '../lib/i18n.svelte.ts';
  import { toast } from '../lib/toast.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { LAYOUTS, TEMPLATES, bigPicture, fitCells, panelUnder, removeRow, tileAt, MAX_EXTRA_ROWS, TOUR_CHOICES, filledSlots, pageCount, pageSlots, reconcileSlots, slotPages, tileForDigit, type ChannelKey, addToSlots, insertInSlot, moveInList, placeInSlot, type Slots } from '../lib/wall.ts';
  import WallViewBar from './WallViewBar.svelte';
  import LiveSearchPanel from './LiveSearchPanel.svelte';
  import SeenPanel from './SeenPanel.svelte';
  import { liveSearch } from '../lib/liveSearch.svelte.ts';
  import ScanSearch from '@lucide/svelte/icons/scan-search';
  import { PtzHold, vectorForKey } from '../lib/ptz.ts';
  import { ErrorCode, RpcError } from '../core/index.ts';
  import CameraDetail from './CameraDetail.svelte';
  import CameraTile from './CameraTile.svelte';
  import DeviceTree from './DeviceTree.svelte';
  import ColumnResizer from './ColumnResizer.svelte';
  import { side } from '../lib/side.svelte.ts';
  import DeviceStrip from './DeviceStrip.svelte';
  import ChevronLeft from '@lucide/svelte/icons/chevron-left';
  import ChevronRight from '@lucide/svelte/icons/chevron-right';
  import ChevronDown from '@lucide/svelte/icons/chevron-down';
  import ChevronUp from '@lucide/svelte/icons/chevron-up';
  import LayoutGrid from '@lucide/svelte/icons/layout-grid';
  import X from '@lucide/svelte/icons/x';
  import Plus from '@lucide/svelte/icons/plus';
  import Monitor from '@lucide/svelte/icons/monitor';

  $effect(() => (app.core ? followAI(app.core) : undefined));

  let lastTour = $state(20);
  // Start from the last measured size so the grid never lays out from zero.
  let stageW = $state(app.stageSize.w);
  let stageH = $state(app.stageSize.h);
  $effect(() => {
    if (stageW && stageH) app.stageSize = { w: stageW, h: stageH };
  });
  let stageEl = $state<HTMLElement | undefined>();
  // Columns mode and added rows scroll: a maximized tile is shown from the top, and going
  // back returns to where the user was.
  let savedScroll = 0;
  $effect(() => {
    const m = app.maximized;
    const el = untrack(() => stageEl);
    if (!el) return;
    // The scrollbar's room comes and goes with it, which no resize reports.
    void tick().then(() => (stageW = el.clientWidth || stageW));
    if (m) {
      savedScroll = el.scrollTop;
      el.scrollTop = 0;
    } else {
      requestAnimationFrame(() => (el.scrollTop = savedScroll));
    }
  });

  $effect(() => {
    const devices = app.devices;
    untrack(() => {
      app.setWallSlots(reconcileSlots(app.wallSlots, devices));
      if (app.maximized && !app.lookup(app.maximized).channel) app.maximized = null;
      if (app.selected && !app.lookup(app.selected).channel) app.selected = null;
      if (app.wallDevice !== null && !app.wallUnit(app.wallDevice)?.keys.length) app.showAllDevices();
    });
  });

  /** Play on a recorder or a camera group: the wall shows only its cameras. */
  const onlyDevice = $derived(app.wallUnit(app.wallDevice) ?? null);
  /** Columns mode: the cameras on the wall, `wallCols` per row, the stage scrolls. */
  const scroll = $derived(app.wallCols > 0);
  /** The grid template: where each tile of a page sits and how big it is. */
  const tpl = $derived(TEMPLATES[app.layout]);
  /** Rows of small tiles added below the template (the user's wall only). */
  const extra = $derived(onlyDevice || app.wallCols > 0 ? 0 : app.extraRows);
  const perPage = $derived(tpl.tiles.length + extra * tpl.cols);
  /** Cameras on screen: the recorder's own, or the user's wall. */
  const onWall = $derived(onlyDevice ? app.deviceKeys : filledSlots(app.wallSlots));
  /** Columns mode: pinned first, then the wall in order, then one empty tile to drop into. */
  const scrollKeys = $derived.by<(ChannelKey | null)[]>(() => {
    const pins = app.pinned.filter((k) => onWall.includes(k));
    const keys = [...pins, ...onWall.filter((k) => !pins.includes(k))];
    return onlyDevice ? keys : [...keys, null];
  });
  const pages = $derived(scroll ? 1 : onlyDevice ? pageCount(onWall.length, perPage) : slotPages(app.wallSlots, perPage));
  const current = $derived(Math.min(Math.max(0, scroll ? 0 : app.wallPage), pages - 1));
  const pageKeys = $derived.by<(ChannelKey | null)[]>(() => {
    if (scroll) return scrollKeys;
    if (onlyDevice) return pageSlots(onWall, perPage, current);
    const start = current * perPage;
    return Array.from({ length: perPage }, (_, i) => app.wallSlots[start + i] ?? null);
  });
  // A maximized tile is the same tile, grown: the others stay mounted (hidden),
  // so neither maximizing nor going back opens a stream again.
  const slots = $derived(app.maximized && !pageKeys.includes(app.maximized) ? [app.maximized] : pageKeys);
  // The grid keeps its own layout while a tile is maximized: that tile is laid
  // over the stage, the others keep their size (hidden), so nothing re-lays
  // out when going back.
  const cols = $derived(scroll ? app.wallCols : tpl.cols);
  const rows = $derived(tpl.rows + extra);
  const fit = $derived(!scroll);
  /** The camera whose details the panel under the pictures shows. */
  const detailOf = $derived.by(() => {
    const key = app.maximized ?? app.selected;
    return key && !app.fullscreen && app.lookup(key).channel ? key : null;
  });
  /** The panel is open, and scrolls with the pictures (in columns mode it stays below them). */
  const panelBelow = $derived(!!detailOf && app.inspectorOpen && (fit || !!app.maximized));
  // One camera always fills the width of the stage, from its top. Its panel
  // gets what is left below; when that is too little it goes further down and
  // the stage scrolls. The picture never gives way. Full screen fits the screen.
  const maxBox = $derived(bigPicture(stageW, stageH, !!app.fullscreen));
  const band = $derived.by(() => {
    if (!panelBelow) return null;
    const grid = (cells?.cellH ?? 0) * rows + GAP * (rows - 1) + (canAddRows ? ADD_ROW : 0);
    return panelUnder(app.maximized ? maxBox.h : grid, stageH);
  });
  let scrolled = $state(0);
  /** Too little of the open panel is in sight: an arrow at the foot of the stage brings it up. */
  const panelFar = $derived(!!band && band.top - scrolled > stageH - 60);

  async function openPanel() {
    app.setInspectorOpen(true);
    await tick();
    if (panelFar) showPanel();
  }
  function showPanel() {
    stageEl?.scrollTo({ top: stageEl.scrollHeight });
  }

  /** Where the maximized camera is among its recorder's channels (‹ › over the picture). */
  const maxSiblings = $derived.by(() => {
    if (!app.maximized) return null;
    const { device, channel } = app.lookup(app.maximized);
    if (!device || !channel || device.channels.length < 2) return null;
    return { at: device.channels.findIndex((c) => c.index === channel.index) + 1, count: device.channels.length };
  });
  $effect(() => {
    app.infoBelow = !!app.maximized && !!band;
    return () => (app.infoBelow = false);
  });

  // Fit the template's cols × rows grid of 16:9 cells inside the stage. Rows
  // get an explicit height so a big tile (2×2, 3×3) spans exact cells.
  const GAP = 8;
  /** The row with the Add row button. */
  const ADD_ROW = 44;
  // The grid always has the full width: what does not fit below is scrolled to.
  // The template fills the stage; rows added below keep its cell size and scroll.
  const cells = $derived(fit ? fitCells(stageW, Infinity, cols, tpl.rows, GAP) : null);
  const gridWidth = $derived(!fit ? stageW : (cells?.width ?? 0));
  const cellH = $derived(cells?.cellH ?? 0);
  const canAddRows = $derived(fit && !onlyDevice && !app.maximized && !!cellH);
  /** Added rows that may go: empty on every page of the wall. */
  const emptyRows = $derived.by(() => {
    if (!canAddRows) return [];
    return Array.from({ length: extra }, (_, r) => r).filter((r) => removeRow(app.wallSlots, perPage, tpl.cols, tpl.tiles.length + r * tpl.cols) !== null);
  });

  // Auto-Tour: step through pages; paused while one camera is maximized.
  $effect(() => {
    const seconds = app.tourSeconds;
    if (!seconds || app.maximized || pages < 2) return;
    const id = setInterval(() => {
      app.wallPage = step(untrack(() => current), 1);
    }, seconds * 1000);
    return () => clearInterval(id);
  });

  /** Next page, wrapping around. */
  function step(page: number, delta: number): number {
    return (((page + delta) % pages) + pages) % pages;
  }

  function go(delta: number) {
    app.maximized = null;
    app.wallPage = step(current, delta);
  }

  /** The wall once `key` is dropped on tile `slot`, or null when nothing may move. */
  function after(key: ChannelKey, slot: number, zone: DropZone): Slots | null {
    const target = slots[slot];
    // One recorder or group: its own cameras change places, nothing comes or goes.
    if (onlyDevice) {
      const at = target ? onWall.indexOf(target) : -1;
      return onWall.includes(key) && at >= 0 ? moveInList(onWall, key, at, zone === 'replace') : null;
    }
    if (scroll) {
      if (target && app.pinned.includes(target)) return null;
      if (!target) return addToSlots(app.wallSlots, key, perPage, current).slots;
    }
    const index = scroll ? app.wallSlots.indexOf(target!) : current * perPage + slot;
    return zone === 'push' && target ? insertInSlot(app.wallSlots, key, index) : placeInSlot(app.wallSlots, key, index);
  }

  // While a camera is dragged over a tile the others already make room: each
  // moves (CSS only, so no stream reopens) to the cell it would end up in.
  let hover = $state<{ key: ChannelKey; slot: number; zone: DropZone } | null>(null);
  let hoverEnd: ReturnType<typeof setTimeout> | undefined;
  let gridEl = $state<HTMLElement>();

  function dragOver(slot: number, zone: DropZone | null, key: ChannelKey) {
    clearTimeout(hoverEnd);
    // Leaving for the gap between two tiles must not snap everything back.
    if (!zone) hoverEnd = setTimeout(() => (hover = null), 120);
    else if (!app.maximized) hover = { key, slot, zone };
  }

  /** Where each tile goes in the preview, and which cell the camera would take. */
  const preview = $derived.by(() => {
    if (!hover || !gridEl) return null;
    const next = after(hover.key, hover.slot, hover.zone);
    if (!next) return null;
    let keys: (ChannelKey | null)[];
    if (scroll) {
      const filled = filledSlots(next);
      const pins = app.pinned.filter((k) => filled.includes(k));
      keys = [...pins, ...filled.filter((k) => !pins.includes(k)), null];
    } else keys = Array.from({ length: perPage }, (_, i) => next[current * perPage + i] ?? null);
    const cells = [...gridEl.children] as HTMLElement[];
    const moves = slots.map((k, i) => {
      if (!k) return null;
      const j = keys.indexOf(k);
      if (j === i) return null;
      const from = cells[i];
      const to = cells[j];
      // The dragged tile leaves its place; a camera pushed off the page fades.
      if (k === hover!.key || !from || !to) return { away: true, dx: 0, dy: 0, sx: 1, sy: 1 };
      return { away: false, dx: to.offsetLeft - from.offsetLeft, dy: to.offsetTop - from.offsetTop, sx: to.offsetWidth / from.offsetWidth, sy: to.offsetHeight / from.offsetHeight };
    });
    return { moves, target: keys.indexOf(hover.key) };
  });

  /** A camera dropped on tile `slot` of the screen. */
  function drop(key: ChannelKey, slot: number, zone: DropZone) {
    clearTimeout(hoverEnd);
    hover = null;
    if (app.maximized) {
      app.pick(key);
      return;
    }
    // The one-recorder view arranges its own cameras; one from elsewhere goes
    // back to the wall, which shows it.
    if (onlyDevice) {
      if (!onlyDevice.keys.includes(key)) return void app.pick(key, true);
      app.selected = key;
      const order = after(key, slot, zone) as ChannelKey[] | null;
      if (!order || order.every((k, i) => k === onlyDevice.keys[i])) return;
      app.setUnitOrder(onlyDevice.id, order);
      toast(t('Position saved'), { ms: 2500 });
      return;
    }
    const next = after(key, slot, zone);
    if (!next) return;
    app.selected = key;
    // Dropped back where it was: nothing to save.
    if (next.length === app.wallSlots.length && next.every((k, i) => k === app.wallSlots[i])) return;
    app.setWallSlots(next);
    toast(t('Position saved'), { ms: 2500 });
  }

  function setTour(on: boolean) {
    if (on) void app.setTourSeconds(lastTour || 20);
    else {
      if (app.tourSeconds) lastTour = app.tourSeconds;
      void app.setTourSeconds(0);
    }
  }

  // Keyboard PTZ for the selected tile: arrows pan/tilt, +/- zoom, while held.
  let keyHold: PtzHold | null = null;
  let heldKey = '';

  function selectedPtz() {
    const key = app.selected;
    const { device, channel } = app.lookup(key);
    if (!key || !device || !channel?.hasPtz || !channel.online || app.ptzUnavailable[key]) return null;
    return { key, device, channel };
  }

  function startKeyPtz(e: KeyboardEvent): boolean {
    const v = vectorForKey(e.key);
    const target = selectedPtz();
    if (!v || !target) return false;
    e.preventDefault();
    if (e.repeat || heldKey === e.key) return true;
    keyHold?.release();
    const core = app.core!;
    heldKey = e.key;
    keyHold = new PtzHold(
      (vec) => core.ptzMove({ deviceId: target.device.id, channel: target.channel.index, ...vec }),
      () => core.ptzStop(target.device.id, target.channel.index),
      (err) => {
        if (RpcError.from(err).code === ErrorCode.Unsupported) app.markPtzUnavailable(target.key);
      },
    );
    keyHold.start(v);
    return true;
  }

  function onKeyUp(e: KeyboardEvent) {
    if (keyHold && e.key === heldKey) {
      keyHold.release();
      keyHold = null;
      heldKey = '';
    }
  }

  function onKey(e: KeyboardEvent) {
    if (app.page !== 'live' || app.addDeviceOpen || e.defaultPrevented) return;
    const el = e.target instanceof HTMLElement ? e.target : null;
    if (el?.closest('input, select, textarea, dialog, [contenteditable="true"]')) return;
    if (e.altKey && /^[1-4]$/.test(e.key)) {
      e.preventDefault();
      app.changeLayout(LAYOUTS[Number(e.key) - 1]);
      return;
    }
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    if (/^[1-9]$/.test(e.key)) {
      const i = tileForDigit(Number(e.key), slots.length);
      if (i !== null && slots[i]) {
        e.preventDefault();
        app.selected = slots[i];
      }
      return;
    }
    const onWall = el === document.body || !!el?.closest('.app-grid');
    if (onWall && startKeyPtz(e)) return;
    switch (e.key) {
      case 'Enter':
        if (app.selected && el === document.body) {
          e.preventDefault();
          app.toggleMaximize();
        }
        break;
      case 'f':
      case 'F':
        if (app.maximized || app.selected) {
          e.preventDefault();
          app.toggleFullscreen();
        }
        break;
      case '[':
      case ']':
        if (app.maximized) {
          e.preventDefault();
          app.stepMaximized(e.key === ']' ? 1 : -1);
        }
        break;
      case 'Escape':
        if (app.fullscreen) app.toggleFullscreen();
        else if (app.maximized) app.toggleMaximize(app.maximized);
        else app.selected = null;
        break;
      case 'PageDown':
      case 'ArrowRight':
        if (onWall) {
          e.preventDefault();
          go(1);
        }
        break;
      case 'PageUp':
      case 'ArrowLeft':
        if (onWall) {
          e.preventDefault();
          go(-1);
        }
        break;
    }
  }

  const showSeen = $derived(guard.on && guard.events);
  // One column at a time: the one asked for last. The search keeps running.
  $effect(() => {
    if (showSeen) liveSearch.open = false;
  });

  // Keep the toolbar on one line: hide labels, one step at a time, only
  // while it does not fit; past that it takes a second line
  // (app.css, .app-toolbar--wall). Measured, so it
  // works for every language and whatever the view is called.
  function fitToolbar(node: HTMLElement) {
    const tooTight = () => {
      if (node.scrollWidth > node.clientWidth + 1) return true;
      const names = node.querySelectorAll<HTMLElement>('.app-viewbar__name, .app-toolbar__only > span');
      // Part of a pixel short is enough for an ellipsis: compare the exact widths.
      const text = document.createRange();
      return [...names].some((n) => {
        text.selectNodeContents(n);
        return text.getBoundingClientRect().width > n.getBoundingClientRect().width + 0.05;
      });
    };
    const fit = () => {
      let level = 0;
      node.dataset.tight = '0';
      while (level < 4 && tooTight()) node.dataset.tight = String(++level);
    };
    const ro = new ResizeObserver(fit);
    ro.observe(node);
    // Labels and the view's name change without the toolbar resizing.
    const mo = new MutationObserver(() => requestAnimationFrame(fit));
    mo.observe(node, { subtree: true, childList: true, characterData: true });
    return { destroy: () => (ro.disconnect(), mo.disconnect()) };
  }
</script>

<!-- On the line between the pictures and the camera's panel: closes and opens it. -->
{#snippet arrow(open: boolean, far = false)}
  <button class="app-panel-arrow" aria-expanded={open} aria-label={open ? t('Hide details') : t('Show details')} title={open ? t('Hide details') : t('Show details')} onclick={() => (open ? app.setInspectorOpen(false) : far ? showPanel() : void openPanel())}>
    {#if open}<ChevronDown size={14} />{:else}<ChevronUp size={14} />{/if}
  </button>
{/snippet}

<svelte:window onkeydown={onKey} onkeyup={onKeyUp} onblur={() => keyHold?.release()} />

<div class="app-wall" style:--side-col="{side.width}px">
  {#if app.devicesCollapsed}
    <aside class="app-wall__strip"><DeviceStrip /></aside>
  {:else}
    <aside class="app-wall__tree"><DeviceTree /><ColumnResizer /></aside>
  {/if}

  <section class="app-wall__body" aria-label={t('Live wall')}>
    {#if app.devices.length === 0}
      <NoDevices title={t('No devices yet')} text={t('Add a recorder or camera on this network to start watching.')} />
    {:else}
      <div class="app-toolbar app-toolbar--wall" role="toolbar" aria-label={t('Live wall controls')} use:fitToolbar>
        <!-- With the panel closed, one camera needs its own way back. It takes the
             place of the pages, and the rest of the row does not move. -->
        <div class="app-toolbar__swap" class:app-toolbar__swap--back={!!app.maximized && !app.inspectorOpen}>
        <button class="vn-btn vn-btn--soft" title={t('Back to the grid (Esc)')} onclick={() => app.toggleMaximize(app.maximized)}><LayoutGrid />{t('Back to the grid')}</button>
        <div class="app-toolbar__group">
          <button class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Previous page')} title={t('Previous page (Page Up)')} disabled={scroll || (pages < 2 && !app.maximized)} onclick={() => go(-1)}><ChevronLeft /></button>
          <span class="app-toolbar__text" aria-live="polite">{t('Page {page} of {count}', { page: current + 1, count: pages })}</span>
          <button class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Next page')} title={t('Next page (Page Down)')} disabled={scroll || (pages < 2 && !app.maximized)} onclick={() => go(1)}><ChevronRight /></button>
        </div>
        </div>

        <div class="app-toolbar__group">
          <label class="vn-switch">
            <input type="checkbox" checked={app.tourSeconds > 0} onchange={(e) => setTour(e.currentTarget.checked)} />
            <span class="vn-switch__track"></span><span class="app-toolbar__tour-label">{t('Auto-tour')}</span>
          </label>
          {#if app.tourSeconds > 0}
            <select class="vn-input" aria-label={t('Auto-tour interval')} value={String(app.tourSeconds)} onchange={(e) => void app.setTourSeconds(Number(e.currentTarget.value))}>
              {#each TOUR_CHOICES.filter((s) => s > 0) as s (s)}
                <option value={String(s)}>{t('Every {seconds} s', { seconds: s })}</option>
              {/each}
            </select>
          {/if}
        </div>

        <label class="vn-switch" title={t('Show the name, stream and LIVE over each picture')}>
          <input type="checkbox" checked={app.tileInfo} onchange={(e) => app.setTileInfo(e.currentTarget.checked)} />
          <span class="vn-switch__track"></span><span>{t('Info')}</span>
        </label>

        <span class="app-guard-slot" bind:this={guardBar.el}>{#if !app.maximized}<GuardWall keys={slots.filter((k) => !!k) as ChannelKey[]} />{/if}</span>

        <span class="app-toolbar__count">{t('{count, plural, one {# camera} other {# cameras}}', { count: onWall.length })}</span>

        {#if onlyDevice}
          <span class="app-toolbar__only" title={t('Only the cameras of {name}', { name: onlyDevice.name })}>
            <span>{onlyDevice.name}</span>
            <button aria-label={t('Show every camera')} title={t('Show every camera')} onclick={() => app.showAllDevices()}><X size={13} /></button>
          </span>
        {/if}

        <span class="app-spacer"></span>
        <button class="vn-btn vn-btn--ghost app-toolbar__ai" class:app-toolbar__ai--on={liveSearch.running} aria-pressed={liveSearch.open} title={liveSearch.running ? t('Search with AI is watching') : t('Search with AI')} onclick={() => (liveSearch.open = !liveSearch.open)}>
          <ScanSearch size={15} /><span class="app-toolbar__ai-label">{t('Search with AI')}</span>{#if liveSearch.running}<span class="app-toolbar__ai-dot" aria-hidden="true"></span>{/if}
        </button>
        <button class="vn-btn vn-btn--ghost app-toolbar__screen" title={t('Open in a separate window for a second screen')} onclick={() => void app.openMonitor(app.maximized ? { kind: 'camera', key: app.maximized } : { kind: 'wall', view: app.viewId, unit: app.wallDevice, layout: app.layout, page: current })}>
          <Monitor size={15} /><span class="app-toolbar__screen-label">{t('Second screen')}</span>
        </button>
        <WallViewBar />
      </div>

      <div class="app-stage" class:app-stage--scroll={!fit || extra > 0} class:app-stage--max={!!app.maximized} class:app-stage--panel={fit || !!band} onscroll={(e) => (scrolled = e.currentTarget.scrollTop)} bind:this={stageEl} bind:clientWidth={stageW} bind:clientHeight={stageH}>
        <div
          bind:this={gridEl}
          class="app-grid"
          class:app-grid--flow={!fit}
          class:app-grid--tpl={fit && !!cellH}
          style:width={gridWidth ? `${gridWidth}px` : '100%'}
          style:grid-template-columns="repeat({cols}, minmax(0, 1fr))"
          style:grid-template-rows={fit && cellH ? `repeat(${rows}, ${cellH}px)` : null}
        >
          {#each slots as key, i (key ?? `empty:${current}:${i}`)}
            {@const { device, channel } = app.lookup(key)}
            {@const pinned = !!key && app.pinned.includes(key)}
            {@const isMax = !!app.maximized && key === app.maximized}
            {@const place = fit ? tileAt(app.layout, extra, i) : undefined}
            {@const move = preview?.moves[i]}
            <div
              class="app-cell"
              data-drop={key ? 'occupied' : 'empty'}
              use:dropTarget={{ over: (z, k) => dragOver(i, z, k), drop: (k, z) => drop(k, i, z) }}
              class:app-cell--target={preview?.target === i}
              class:app-cell--moved={!!move && !move.away}
              class:app-cell--away={!!move && move.away}
              style:--dx={move ? `${move.dx}px` : null}
              style:--dy={move ? `${move.dy}px` : null}
              style:--sx={move ? move.sx : null}
              style:--sy={move ? move.sy : null}
              class:app-cell--hidden={!!app.maximized && !isMax}
              class:app-cell--max={isMax}
              class:app-cell--full={isMax && app.fullscreen}
              class:app-cell--pinned={pinned && !fit}
              class:app-cell--alert={!!key && !!liveSearch.flashing[key]}
              style:left={isMax ? '0px' : null}
              style:top={isMax ? '0px' : null}
              style:width={isMax ? `${maxBox.w}px` : null}
              style:height={isMax ? `${maxBox.h}px` : null}
              style:grid-column={place ? `${place.x + 1} / span ${place.w}` : null}
              style:grid-row={place ? `${place.y + 1} / span ${place.h}` : null}
            >
              <CameraTile
                {device}
                {channel}
                channelKey={key}
                number={i + 1}
                stream={key ? app.streamOf(key) : 'sub'}
                selected={!!key && key === app.selected}
                maximized={isMax}
                {pinned}
                onpin={scroll ? () => key && app.togglePin(key) : undefined}
                onremove={onlyDevice ? undefined : () => key && app.removeFromWall(key)}
                onselect={() => key && (app.selected = key)}
                onmaximize={() => app.toggleMaximize(key)}
              />
            </div>
          {/each}
        </div>
        {#if canAddRows}
          {#each emptyRows as r (r)}
            <button
              class="app-row-remove"
              style:top="{(tpl.rows + r) * (cellH + GAP) + 6}px"
              style:left="{(stageW - gridWidth) / 2 + gridWidth - 30}px"
              title={t('Remove this empty row')}
              aria-label={t('Remove empty row {number}', { number: r + 1 })}
              onclick={() => app.removeWallRow(r)}><X size={14} /></button>
          {/each}
          <div class="app-row-add" style:width="{gridWidth}px">
            <button class="vn-btn vn-btn--ghost vn-btn--sm" disabled={app.extraRows >= MAX_EXTRA_ROWS} onclick={() => app.addWallRow()}><Plus size={14} />{t('Add row')}</button>
          </div>
        {/if}
        {#if band && detailOf}
          <div class="app-band-slot" style:top="{band.top}px" style:height="{band.h}px">
            {@render arrow(true)}
            <CameraDetail channelKey={detailOf} />
          </div>
        {/if}
        {#if app.maximized && maxSiblings}
          <div class="app-maxnav" style:left="0" style:top="0" style:width="{maxBox.w}px" style:height="{maxBox.h}px">
            <button class="app-maxnav__btn app-maxnav__btn--prev" aria-label={t('Previous camera')} title={t('Previous camera of this recorder ([)')} onclick={() => app.stepMaximized(-1)}><ChevronLeft /></button>
            <span class="app-maxnav__pos">{t('CH {at} / {count}', { at: maxSiblings.at, count: maxSiblings.count })}</span>
            <button class="app-maxnav__btn app-maxnav__btn--next" aria-label={t('Next camera')} title={t('Next camera of this recorder (])')} onclick={() => app.stepMaximized(1)}><ChevronRight /></button>
          </div>
        {/if}
      </div>
      <!-- The selected camera's tabs under the grid. -->
      {#if detailOf && !app.inspectorOpen}
        <div class="app-wall__closed">{@render arrow(false)}</div>
      {:else if panelFar}
        <div class="app-wall__far">{@render arrow(false, true)}</div>
      {:else if detailOf && !band}
        <div class="app-wall__detail">{@render arrow(true)}<CameraDetail channelKey={detailOf} /></div>
      {/if}
    {/if}
  </section>

  {#if liveSearch.open}
    <LiveSearchPanel keys={onWall} />
  {:else if showSeen}
    <SeenPanel keys={app.maximized ? [app.maximized] : (slots.filter((k) => !!k) as ChannelKey[])} />
  {/if}
</div>
