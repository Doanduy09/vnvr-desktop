<script lang="ts">
  // Over a live picture, alone or in the grid: what the AI sees right now (boxes and track
  // numbers), the drawn lines and zones, and today's count through them.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { adjusted } from '../lib/counting.ts';
  import PencilLine from '@lucide/svelte/icons/pencil-line';
  import { boxTrim, clipCopy, guard, guardBar, setBoxTrim, type GuardLayer } from '../lib/guard.svelte.ts';
  import { clipWords } from '../lib/clip-words.ts';
  import { boxesAt, push, type Sample } from '../lib/box-delay.ts';
  import { displayPlate } from '../lib/plates.ts';
  import { linesOutside } from '../lib/zones.ts';
  import ArrowDownLeft from '@lucide/svelte/icons/arrow-down-left';
  import ArrowUpRight from '@lucide/svelte/icons/arrow-up-right';
  import Settings2 from '@lucide/svelte/icons/sliders-horizontal';
  import { moduleLabel } from '../lib/modules.ts';
  import { classLabel } from '../lib/event-labels.ts';
  import type { AIChannelState, AIModule, AISettings, AITrackBox, ClipBoxes } from '../core/index.ts';
  import { PlateFeed, type PlateLine } from '../lib/plate-feed.ts';
  import PlateFloat from './PlateFloat.svelte';
  import GuardMenu, { type GuardChoice } from './GuardMenu.svelte';
  import { untrack } from 'svelte';
  import { aiCams, type AISetupPart } from '../lib/ai-cams.svelte.ts';

  interface Props {
    deviceId: string;
    channel: number;
    /** The picture's width / height when it is not stretched to the tile. */
    fit?: number;
    /** The digital zoom's CSS transform, so the drawing follows it. */
    transform?: string;
    /** Seconds the picture runs behind what the player received. */
    lag?: () => number;
    /** When the picture on screen reached this computer (video/player.ts). */
    shownAt?: () => number | null;
    /** Has the picture run this far behind, ms. */
    hold?: (ms: number) => void;
    /** One of several tiles: smaller labels, and the wall has the switch. */
    grid?: boolean;
  }
  /** What the AI needs for a picture and the next one it looks at. */
  const HOLD_MS = 400;
  let { deviceId, channel, fit, transform, lag, shownAt, hold, grid = false }: Props = $props();
  const trimKey = $derived(`${deviceId}/${channel}`);
  const trim = $derived(boxTrim[trimKey] ?? 0);

  let w = $state(0);
  let h = $state(0);
  let boxes = $state.raw<AITrackBox[]>([]);
  let settings = $state.raw<AISettings | null>(null);
  const status = $derived(aiCams.status);
  let plates = $state.raw<PlateLine[]>([]);
  let count = $state.raw<{ in: number; out: number } | null>(null);

  const rect = $derived.by(() => {
    if (!fit || !w || !h) return { x: 0, y: 0, w, h };
    const rw = Math.min(w, h * fit);
    const rh = rw / fit;
    return { x: (w - rw) / 2, y: (h - rh) / 2, w: rw, h: rh };
  });
  const zones = $derived(settings?.config.zones ?? []);
  const lines = $derived(zones.filter((z) => z.type === 'line'));
  const outside = $derived(linesOutside(zones).length > 0);
  /** This camera's zones, lines and kinds, in Monitoring. */
  function adjust() {
    const d = app.device(deviceId);
    const name = d?.channels.find((c) => c.index === channel)?.name || d?.name || '';
    app.countAdjust = { deviceId, channel, name };
  }

  const configure = () =>
    app.follow(() => {
      app.aiTab = 'cameras';
      app.aiConfigure = { deviceId, channel };
      app.page = 'ai';
    });
  const chan = $derived<AIChannelState | undefined>(status?.channels.find((c) => c.deviceId === deviceId && c.channel === channel));
  const areas = $derived(zones.filter((z) => z.type !== 'line'));
  const VEHICLES = ['car', 'motorbike', 'motorcycle', 'bus', 'truck', 'bicycle'];
  const layerOf = (cls: string): 'person' | 'vehicle' | 'other' => (cls === 'person' ? 'person' : VEHICLES.includes(cls) ? 'vehicle' : 'other');

  const toAI = (tab: 'cameras' | 'people' | 'vehicles', vehicleTab?: 'counting') => () =>
    app.follow(() => {
      app.aiTab = tab;
      if (vehicleTab) app.aiVehicleTab = vehicleTab;
      app.page = 'ai';
    });
  const choices = $derived.by((): GuardChoice[] => {
    const cfg = settings?.config;
    const on = (...m: AIModule[]) => m.some((x) => !status?.off?.includes(x));
    const off = (m: AIModule) => t('{name} is switched off in Monitoring.', { name: moduleLabel(m) });
    const camera = !settings || !status ? { no: t('Loading…') } : !chan?.enabled ? { no: t('AI is not on for this camera.'), go: toAI('cameras'), part: 'detect' as const } : null;
    const kinds = cfg?.kinds ?? [];
    const sees = (l: 'person' | 'vehicle') => !kinds.length || kinds.some((k) => layerOf(k) === l);
    const notSeen = { no: t('This camera does not detect this kind.'), go: toAI('cameras'), part: 'detect' as const };
    const make = (id: GuardLayer, label: string, why: () => { no: string; go?: () => void; part?: AISetupPart } | null): GuardChoice => ({ id, label, ...(camera ?? why() ?? { no: '' }) });
    return [
      make('person', t('People'), () => (!sees('person') ? notSeen : !on('person', 'people') ? { no: off('person'), go: toAI('people') } : null)),
      make('vehicle', t('Vehicles'), () => (!sees('vehicle') ? notSeen : !on('vehicle', 'visits', 'count', 'rules') ? { no: off('vehicle'), go: toAI('vehicles') } : null)),
      ...(kinds.some((k) => layerOf(k) === 'other') ? [make('other', t('Other objects'), () => null)] : []),
      make('count', t('Counting lines and totals'), () => (!on('count') ? { no: off('count'), go: toAI('vehicles') } : !lines.length ? { no: t('No counting line drawn.'), go: toAI('cameras'), part: 'zones' } : null)),
      make('plates', t('Plates just read'), () => (!chan?.readPlates ? { no: t('This camera does not read plates.'), go: toAI('cameras'), part: 'plates' } : null)),
      make('zones', t('Zones'), () => (!areas.length ? { no: t('No zone drawn.'), go: toAI('cameras'), part: 'zones' } : null)),
      make('events', t('Detections column on the right'), () => null),
    ];
  });
  /** Chosen and possible. */
  const shows = $derived(new Set(choices.filter((c) => !c.no && guard[c.id]).map((c) => c.id)));

  /** What a clip's copy gets drawn on it: what shows here now. Null: nothing can. */
  export async function clipBoxes(): Promise<ClipBoxes | null> {
    if (!clipCopy.on || !guard.on || !chan?.enabled || !settings) return null;
    const on = shows;
    const drawn = zones.filter((z) => on.has(z.type === 'line' ? 'count' : 'zones'));
    return {
      people: on.has('person'),
      vehicles: on.has('vehicle'),
      others: on.has('other'),
      zones: drawn.map((z) => ({ line: z.type === 'line', points: z.points.map((p): [number, number] => [p.x, p.y]) })),
      trimMs: Math.round(trim * 1000),
      plates: on.has('plates'),
      ...(await clipWords(settings.config.kinds ?? [])),
    };
  }

  /** Why nothing is drawn, '' while the camera is analysed. */
  const why = $derived.by(() => {
    if (!chan?.enabled || !status) return '';
    if (status.paused) return t('Monitoring is paused.');
    if (!chan?.running) return chan?.error || t('This camera is not being analysed right now.');
    return '';
  });

  $effect(() => {
    const core = app.core;
    const d = deviceId;
    const c = channel;
    void aiCams.saved;
    settings = null;
    if (!core) return;
    let gone = false;
    core.getAISettings(d, c).then((s) => { if (!gone) settings = s; }, () => {});
    return () => (gone = true);
  });

  $effect(() => {
    const core = app.core;
    const d = deviceId;
    const c = channel;
    boxes = [];
    plates = [];
    count = null;
    if (!guard.on || !core) return;
    let gone = false;
    const samples: Sample[] = [];
    let delay = -1; // ms, follows the player smoothly
    let frame = 0;
    let shown = '';
    const feed = new PlateFeed(untrack(() => grid) ? 3 : 5);
    /** The boxes say which picture they are of. */
    let exact = false;
    const draw = () => {
      // First, so that nothing below can end it.
      frame = requestAnimationFrame(draw);
      const own = (boxTrim[`${d}/${c}`] ?? 0) * 1000;
      hold?.(HOLD_MS);
      const at = exact ? (shownAt?.() ?? null) : null;
      const want = Math.max(0, (lag?.() ?? 0) * 1000);
      delay = delay < 0 ? want : delay + (want - delay) * 0.05;
      const next = boxesAt(samples, (at ?? Date.now() - delay) - own);
      const key = JSON.stringify(next);
      if (key !== shown) {
        shown = key;
        boxes = next;
      }
      plates = feed.see(next, Date.now());
    };
    frame = requestAnimationFrame(draw);
    void app.countsVersion;
    const counts = async () => {
      // Many tiles ask at once: only those that show a total.
      if (untrack(() => grid && !chan?.lines)) return;
      const day = new Date();
      day.setHours(0, 0, 0, 0);
      try {
        const r = await core.aiStats({ channels: [{ deviceId: d, channel: c }], from: day.toISOString(), to: new Date().toISOString() });
        const all = Object.values(r.totals);
        const sum = adjusted(adjusted({ in: all.reduce((n, x) => n + x.in, 0), out: all.reduce((n, x) => n + x.out, 0), pass: 0 }, r.adjust?.vehicle), r.adjust?.person);
        if (!gone) count = { in: sum.in, out: sum.out };
      } catch { /* the number stays */ }
    };
    const ask = () => {
      void core.aiWatch(d, c, true).catch(() => {});
      void counts();
    };
    const offTracks = core.onAITracks((x) => {
      if (x.deviceId !== d || x.channel !== c) return;
      if (exact !== !!x.at) {
        exact = !!x.at;
        samples.length = 0;
      }
      push(samples, { at: x.at || Date.now(), boxes: x.boxes });
    });
    ask();
    const every = setInterval(ask, 5000);
    return () => {
      gone = true;
      clearInterval(every);
      cancelAnimationFrame(frame);
      hold?.(0);
      offTracks();
      void core.aiWatch(d, c, false).catch(() => {});
    };
  });

  let bar = $state<HTMLDivElement>();
  $effect(() => {
    const el = bar;
    if (!el || !guardBar.el) return;
    guardBar.el.appendChild(el);
    return () => el.remove();
  });

  /** A click on a control is not a click on the camera. */
  const own = (e: Event) => e.stopPropagation();
</script>

<div class="lg" class:lg--grid={grid} bind:clientWidth={w} bind:clientHeight={h}>
  {#if guard.on}
    <div class="lg-draw" style:transform={transform}>
      <div class="lg-pic" style:left="{rect.x}px" style:top="{rect.y}px" style:width="{rect.w}px" style:height="{rect.h}px">
        <svg viewBox="0 0 1 1" preserveAspectRatio="none" aria-hidden="true">
          {#each zones as z (z.id)}
            {#if z.type === 'line'}
              {#if shows.has('count')}<polyline class="lg-line" points={z.points.map((p) => `${p.x},${p.y}`).join(' ')} />{/if}
            {:else if shows.has('zones')}
              <polygon class="lg-zone" points={z.points.map((p) => `${p.x},${p.y}`).join(' ')} />
            {/if}
          {/each}
        </svg>
        {#each boxes as b (b.id)}
          {#if shows.has(layerOf(b.class))}
            <div class="lg-box lg-box--{b.class}" class:lg-box--top={b.box[1] < 0.05} class:lg-box--bottom={b.box[3] > 0.94} style:left="{b.box[0] * 100}%" style:top="{b.box[1] * 100}%" style:width="{(b.box[2] - b.box[0]) * 100}%" style:height="{(b.box[3] - b.box[1]) * 100}%">
              <span>{classLabel(b.class)}</span>
              {#if b.plate}<span class="lg-plate">{displayPlate(b.plate, b.class === 'motorcycle' || b.class === 'motorbike')}</span>{/if}
            </div>
          {/if}
        {/each}
      </div>
    </div>
  {/if}
  {#if guard.on && shows.has('plates')}<PlateFloat lines={plates} {grid} raised={app.tileInfo} />{/if}
  {#if guard.on && ((why && !grid) || (shows.has('count') && count))}
    <div class="lg-tags" class:lg-tags--below={app.tileInfo} data-theme="dark">
      {#if shows.has('count') && count}
        {@const text = t('Today: {in} in, {out} out', { in: count.in, out: count.out })}
        <span class="lg-count" role="img" aria-label={text} title={text}>
          <!-- A number that changes lights up for a moment. -->
          {#key count.in}<span class="lg-count__n lg-count__n--in"><ArrowDownLeft aria-hidden="true" />{count.in}</span>{/key}
          {#key count.out}<span class="lg-count__n lg-count__n--out"><ArrowUpRight aria-hidden="true" />{count.out}</span>{/key}
        </span>
      {/if}
      {#if why && !grid}<span class="vn-chip">{why}</span>{/if}
    </div>
  {/if}
  <!-- Shown in the wall's top bar (guardBar), so nothing covers the picture. -->
  {#if !grid}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="lg-bar" bind:this={bar} onclick={own} ondblclick={own} onkeydown={own}>
      <GuardMenu {choices} camera={{ deviceId, channel }} warn={outside ? t('A counting line is partly outside the zone: crossings there are not counted.') : ''}>
        {#snippet more(close, setUp)}
          <label class="lg-trim">
            <span>{t('Box timing')}: <b>{trim > 0 ? '+' : ''}{trim.toFixed(1)} s</b></span>
            <input type="range" min="-1" max="2" step="0.1" value={trim} oninput={(e) => setBoxTrim(trimKey, Number(e.currentTarget.value))} />
            <span class="lg-note--trim">{t('Boxes ahead of the object: move right. Behind: move left.')}</span>
          </label>
          {#if choices.some((c) => c.id === 'count' && !c.no)}
            <button type="button" class="vn-btn vn-btn--sm lg-setup" onclick={() => { close(); adjust(); }}><PencilLine />{t('Correct the count')}</button>
          {/if}
          <button type="button" class="vn-btn vn-btn--sm lg-setup" onclick={setUp ?? configure}><Settings2 />{t('Monitoring settings')}</button>
        {/snippet}
      </GuardMenu>
    </div>
  {/if}
</div>

<style>
  .lg { position: absolute; inset: 0; overflow: hidden; pointer-events: none; }
  .lg-draw { position: absolute; inset: 0; transform-origin: 0 0; }
  .lg-pic { position: absolute; }
  .lg-pic svg { position: absolute; inset: 0; width: 100%; height: 100%; }
  .lg-line, .lg-zone { fill: none; stroke-width: 2px; vector-effect: non-scaling-stroke; }
  .lg-line { stroke: #f59e0b; }
  .lg-zone { stroke: #a78bfa; stroke-dasharray: 8 6; }
  /* One colour per kind, bright enough for dark ink on every scene. */
  .lg-box { --c: #34d399; position: absolute; border: 2px solid var(--c); border-radius: 4px; box-sizing: border-box; }
  .lg-box--person { --c: #7db8ff; }
  .lg-box--motorcycle, .lg-box--motorbike { --c: #facc15; }
  .lg-box--bicycle { --c: #22d3ee; }
  .lg-box--truck { --c: #fb923c; }
  .lg-box--bus { --c: #d8a4ff; }
  .lg-box span { position: absolute; left: -2px; bottom: 100%; padding: 0 5px; background: var(--c); color: #0b1220; font: 600 12px/17px var(--font-mono, monospace); white-space: nowrap; border-radius: 3px 3px 0 0; }
  .lg-box .lg-plate { font-family: var(--font-sans); font-variant-numeric: tabular-nums; letter-spacing: .03em; bottom: auto; top: 100%; font-size: 14px; line-height: 20px; border-radius: 0 0 3px 3px; }
  /* At the edge of the picture the labels go inside. */
  .lg-box--top span:not(.lg-plate) { bottom: auto; top: 0; }
  .lg-box--bottom .lg-plate { top: auto; bottom: 0; }
  .lg-trim { display: flex; flex-direction: column; gap: 4px; margin-top: var(--space-3); padding-top: var(--space-2); border-top: 1px solid var(--line-100); }
  .lg-trim input { width: 100%; }
  .lg-note--trim { font-size: 11px; color: var(--ink-muted); }
  /* Clear of the labels at the right. */
  .lg--grid .lg-tags { max-width: calc(100% - 72px); }
  .lg--grid .lg-box { border-width: 1.5px; }
  .lg--grid .lg-box span { font-size: 10px; line-height: 14px; padding: 0 4px; }
  .lg--grid .lg-box .lg-plate { font-size: 11px; line-height: 15px; }
  .lg-bar { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); pointer-events: auto; }
  .lg-tags { position: absolute; left: var(--space-2); top: var(--space-2); max-width: calc(100% - 2 * var(--space-2)); display: flex; flex-wrap: wrap; gap: 4px; }
  /* Under the camera's name. */
  .lg-tags--below { top: 36px; }
  .lg-count { display: inline-flex; align-items: center; height: 26px; border-radius: 999px; background: rgb(0 0 0 / .5); color: #fff; font: 600 15px/1 var(--font-sans); font-variant-numeric: tabular-nums; pointer-events: auto; overflow: hidden; }
  .lg-count__n { display: inline-flex; align-items: center; gap: 3px; height: 100%; padding: 0 10px 0 7px; animation: lg-count 1.2s ease-out; }
  /* A short line between the two, so they stay one label. */
  .lg-count__n + .lg-count__n { position: relative; }
  .lg-count__n + .lg-count__n::before { content: ""; position: absolute; left: 0; top: 50%; width: 1px; height: 10px; margin-top: -5px; background: rgb(255 255 255 / .35); }
  .lg--grid .lg-count__n + .lg-count__n::before { height: 8px; margin-top: -4px; }
  .lg-count__n :global(svg) { width: 15px; height: 15px; stroke-width: 2.75; color: var(--c); }
  .lg-count__n--in { --c: #4ade80; }
  .lg-count__n--out { --c: #fbbf24; }
  .lg--grid .lg-count { height: 20px; font-size: 12px; }
  .lg--grid .lg-count__n { gap: 2px; padding: 0 7px 0 5px; }
  .lg--grid .lg-count__n :global(svg) { width: 12px; height: 12px; }
  @keyframes lg-count { from { background: color-mix(in srgb, var(--c) 55%, transparent); } to { background: transparent; } }
  @media (prefers-reduced-motion: reduce) { .lg-count__n { animation: none; } }
  .lg-setup { width: 100%; justify-content: center; margin-top: var(--space-3); }
</style>
