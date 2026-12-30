<script lang="ts">
  // The drawing: blocks from top to bottom, wires between their outputs. Drag
  // the ground to pan, a block to move it, a dot to draw a wire, a block from
  // the palette onto the ground or a wire.
  import { tick, untrack } from 'svelte';
  import type { FlowNode } from '../../core/index.ts';
  import { t } from '../../lib/i18n.svelte.ts';
  import { toast } from '../../lib/toast.svelte.ts';
  import { flows } from '../../lib/flows/flows.svelte.ts';
  import {
    SHAPES, along, closeBranches, connect, curve, edgeAt, insertInto, isFirst, nextSpot, nodeOf, outsideHours, pathD, portPos, portsOf, problems, ranEdges, removeNode, route, spread, startOf, tidy, widthOf,
    type Curve, type Point, type Spot,
  } from '../../lib/flows/graph.ts';
  import { camKey, detailOf, iconOf, portText, titleOf, toneOf } from '../../lib/flows/blocks.ts';
  import FlowIcon from './FlowIcon.svelte';
  import type { Pick } from './FlowPalette.svelte';
  import Plus from '@lucide/svelte/icons/plus';
  import Trash from '@lucide/svelte/icons/trash';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import CircleX from '@lucide/svelte/icons/circle-x';
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import CircleStop from '@lucide/svelte/icons/circle-stop';
  import RotateCw from '@lucide/svelte/icons/rotate-cw';
  import X from '@lucide/svelte/icons/x';
  import Power from '@lucide/svelte/icons/power';
  import PowerOff from '@lucide/svelte/icons/power-off';
  import ZoomIn from '@lucide/svelte/icons/zoom-in';
  import ZoomOut from '@lucide/svelte/icons/zoom-out';
  import Maximize from '@lucide/svelte/icons/maximize';
  import AlignVertical from '@lucide/svelte/icons/align-vertical-distribute-center';

  interface Props {
    /** Opens the list of blocks for a place. */
    onpicker: (s: Spot) => void;
    onrerun: () => void;
  }
  let { onpicker, onrerun }: Props = $props();

  const f = $derived(flows.flow!);
  const d = $derived(flows.data);
  let cv: HTMLElement;
  let view = $state({ x: 0, y: 0, z: 1 });
  let heights = $state<Record<string, number>>({});
  const h = (n: FlowNode) => heights[n.id] || (n.type === 'end' ? 44 : 64);

  const cams = $derived(startOf(f).cfg.cams ?? []);
  const bad = $derived(new Set(problems(f).filter((p) => !p.warning && p.node).map((p) => p.node)));
  const step = $derived(new Map(flows.steps?.map((s) => [s.node, s]) ?? []));
  const live = $derived(flows.live);
  const now = $derived(new Set(live?.now ?? []));
  const ran = $derived(flows.steps ? ranEdges(f, [...flows.steps, ...(live?.now ?? []).map((node) => ({ node, ms: 0 }))]) : null);
  const asleep = $derived(cams.filter((c) => flows.ai[camKey(c)]?.enabled === false).length);
  const needsAI = $derived(f.nodes.some((n) => !n.off && ['see', 'behave', 'plate', 'face'].includes(n.type)));
  const liveText = $derived.by(() => {
    if (!live) return '';
    if (live.error) return live.error;
    const n = live.now.length ? nodeOf(f, live.now[0]!) : undefined, count = flows.steps?.length ?? 0;
    if (live.state === 'running') return n ? t('Running: {name}', { name: titleOf(n, isFirst(f, n.id), d) }) : t('Starting…');
    if (live.state === 'stopped') return live.kind === 'sim' ? t('Stopped') : t('Stopped. What was already done stays done.');
    // It ended at the first block: say why instead of counting.
    if (flows.steps?.length === 1 && flows.steps[0]!.error) return t(flows.steps[0]!.error);
    if (live.kind === 'sim') return t('Simulation finished: {count, plural, one {# block} other {# blocks}}. Nothing was sent or played.', { count });
    const bad = flows.steps?.filter((s) => s.error).length ?? 0;
    return bad ? t('Finished, but {count, plural, one {# block failed} other {# blocks failed}}.', { count: bad }) : t('Finished: {count, plural, one {# block} other {# blocks}} ran without an error.', { count });
  });

  // Hours come and go while the drawing is open.
  let clock = $state(new Date());
  $effect(() => {
    const id = setInterval(() => (clock = new Date()), 20_000);
    return () => clearInterval(id);
  });

  // The block at work stays in sight.
  $effect(() => {
    const id = live?.now[0];
    if (id) untrack(() => void reveal(id));
  });

  // ---- the buttons on a wire: while the pointer is on it, or it was clicked ----
  let over = $state<string | null>(null);
  /** The wire whose remove button is pointed at. */
  let cutting = $state<string | null>(null);
  let leave = 0;
  function enter(id: string) {
    clearTimeout(leave);
    if (!drag?.moved) over = id;
  }
  function left() {
    clearTimeout(leave);
    leave = window.setTimeout(() => (over = null), 220);
  }

  // ---- placing ----
  let fitted = false;
  /** What decides the places: the blocks, their order, their heights. */
  const shape = $derived(JSON.stringify([f.nodes.map((n) => [n.id, n.type, h(n)]), f.edges.map((e) => [e.from, e.port, e.to])]));
  $effect(() => {
    void shape;
    if (flows.auto) untrack(() => tidy(f, h));
    else if (f.nodes.every((n) => heights[n.id])) untrack(() => drag || flows.settle(() => spread(f, h)));
  });
  $effect(() => {
    if (fitted || !f.nodes.every((n) => heights[n.id])) return;
    fitted = true;
    void tick().then(() => fit(0.6));
  });

  /** Shows everything; with a smallest size that stays readable, the beginning of it. */
  export function fit(least = 0.2) {
    if (!cv) return;
    const x0 = Math.min(...f.nodes.map((n) => n.x - widthOf(n) / 2)), x1 = Math.max(...f.nodes.map((n) => n.x + widthOf(n) / 2));
    const y0 = Math.min(...f.nodes.map((n) => n.y)), y1 = Math.max(...f.nodes.map((n) => n.y + h(n))) + 40;
    const w = cv.clientWidth, H = cv.clientHeight;
    const all = Math.min((w - 60) / (x1 - x0), (H - 100) / (y1 - y0)), z = Math.min(1, Math.max(least, all));
    const mid = (x1 - x0) * z > w ? startOf(f).x : (x0 + x1) / 2;
    view = { z, x: w / 2 - mid * z, y: Math.max(24, (H - 56 - (y1 - y0) * z) / 2) - y0 * z };
  }
  /** Brings the chosen block back when it fell outside. */
  async function reveal(id = flows.sel) {
    await tick();
    const n = id ? nodeOf(f, id) : undefined;
    if (!n || !cv) return;
    const x = n.x * view.z + view.x, y = n.y * view.z + view.y;
    if (x < 140 || x > cv.clientWidth - 140 || y < 10 || y > cv.clientHeight - 130) view = { ...view, x: cv.clientWidth / 2 - n.x * view.z, y: cv.clientHeight / 2 - (n.y + h(n) / 2) * view.z };
  }
  function zoom(k: number, cx = cv.clientWidth / 2, cy = cv.clientHeight / 2) {
    const z = Math.min(1.6, Math.max(0.2, view.z * k));
    view = { z, x: cx - ((cx - view.x) * z) / view.z, y: cy - ((cy - view.y) * z) / view.z };
  }
  function wheel(e: WheelEvent) {
    e.preventDefault();
    if (e.ctrlKey || e.metaKey) {
      const r = cv.getBoundingClientRect();
      zoom(Math.exp(-e.deltaY / 200), e.clientX - r.left, e.clientY - r.top);
    } else view = { ...view, x: view.x - e.deltaX, y: view.y - e.deltaY };
  }
  // Svelte's own wheel listener is passive.
  $effect(() => {
    cv.addEventListener('wheel', wheel, { passive: false });
    return () => cv.removeEventListener('wheel', wheel);
  });

  const world = (e: PointerEvent): Point => {
    const r = cv.getBoundingClientRect();
    return { x: (e.clientX - r.left - view.x) / view.z, y: (e.clientY - r.top - view.y) / view.z };
  };
  const inside = (e: PointerEvent) => {
    const r = cv.getBoundingClientRect();
    return e.clientX > r.left && e.clientX < r.right && e.clientY > r.top && e.clientY < r.bottom;
  };
  const under = (e: PointerEvent) => (document.elementFromPoint(e.clientX, e.clientY)?.closest('[data-node]') as HTMLElement | null)?.dataset.node ?? null;

  // ---- pointer ----
  type Drag = { x: number; y: number; moved?: boolean } & (
    | { k: 'pan'; vx: number; vy: number; edge?: string }
    | { k: 'node'; id: string; ox: number; oy: number; loose?: boolean }
    | { k: 'wire'; from: string; port: string }
    | { k: 'pal'; p: Pick & { icon?: any }; touch: boolean }
  );
  let drag: Drag | null = null;
  const fingers = new Map<number, Point>();
  let pinch = 0;
  let hot = $state<string | null>(null);
  let target = $state<string | null>(null);
  let temp = $state.raw<Curve | null>(null);
  let ghost = $state<{ p: Pick; x: number; y: number } | null>(null);

  /** A block of the palette was pressed. */
  export function take(p: Pick, e: PointerEvent) {
    if (e.button) return;
    drag = { k: 'pal', p, x: e.clientX, y: e.clientY, touch: e.pointerType === 'touch' };
  }

  function down(e: PointerEvent) {
    const el = e.target as Element;
    if (e.button || el.closest('[data-tool]')) return;
    fingers.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (fingers.size === 2) {
      const [a, b] = [...fingers.values()] as [Point, Point];
      pinch = Math.hypot(a.x - b.x, a.y - b.y);
      drag = null;
      return;
    }
    const at = { x: e.clientX, y: e.clientY };
    const node = (el.closest('[data-node]') as HTMLElement | null)?.dataset.node;
    const port = (el.closest('[data-port]') as HTMLElement | null)?.dataset.port;
    if (node && port) drag = { k: 'wire', from: node, port, ...at };
    else if (node) {
      const n = nodeOf(f, node)!;
      drag = { k: 'node', id: node, ox: n.x, oy: n.y, ...at };
    } else drag = { k: 'pan', vx: view.x, vy: view.y, edge: (el.closest('[data-edge]') as SVGElement | null)?.dataset.edge, ...at };
    (document.activeElement as HTMLElement | null)?.blur?.();
    e.preventDefault();
  }
  function move(e: PointerEvent) {
    if (fingers.has(e.pointerId)) fingers.set(e.pointerId, { x: e.clientX, y: e.clientY });
    if (fingers.size === 2) {
      const [a, b] = [...fingers.values()] as [Point, Point], dist = Math.hypot(a.x - b.x, a.y - b.y), r = cv.getBoundingClientRect();
      zoom(dist / pinch, (a.x + b.x) / 2 - r.left, (a.y + b.y) / 2 - r.top);
      pinch = dist;
      return;
    }
    const g = drag;
    if (!g) return;
    if (!g.moved) {
      if (Math.hypot(e.clientX - g.x, e.clientY - g.y) < 5) return;
      g.moved = true;
      over = null;
      if (g.k === 'node') {
        flows.push();
        flows.auto = false;
        g.loose = !f.edges.some((x) => x.from === g.id || x.to === g.id);
      }
    }
    if (g.k === 'pan') view = { ...view, x: g.vx + e.clientX - g.x, y: g.vy + e.clientY - g.y };
    else if (g.k === 'node') {
      const n = nodeOf(f, g.id)!;
      n.x = g.ox + (e.clientX - g.x) / view.z;
      n.y = g.oy + (e.clientY - g.y) / view.z;
      hot = g.loose ? edgeAt(f, { x: n.x, y: n.y + 30 }, h, n.id) : null;
    } else if (g.k === 'wire') {
      const n = nodeOf(f, g.from)!, to = under(e);
      target = to && to !== g.from ? to : null;
      temp = curve(portPos(f, n, g.port, h), world(e));
    } else if (!g.touch) {
      ghost = { p: g.p, x: e.clientX, y: e.clientY };
      hot = inside(e) ? edgeAt(f, world(e), h) : null;
    }
  }
  function up(e: PointerEvent) {
    fingers.delete(e.pointerId);
    const g = drag, onto = hot;
    drag = null;
    hot = target = null;
    temp = null;
    ghost = null;
    if (!g || e.type === 'pointercancel') return;
    if (g.k === 'pan' && !g.moved) {
      flows.sel = null;
      flows.wire = g.edge ?? null;
      if (flows.runId !== null) flows.clearRun();
    } else if (g.k === 'node') {
      if (!g.moved) flows.select(g.id);
      else if (onto) {
        insertInto(f, onto, nodeOf(f, g.id)!);
        flows.auto = true;
      }
    } else if (g.k === 'wire') {
      const to = under(e);
      if (g.moved && to && to !== g.from) join(g.from, g.port, to);
      else if (!g.moved || inside(e)) onpicker({ from: g.from, port: g.port });
    } else if (g.k === 'pal') {
      if (!g.moved) addSmart(g.p);
      else if (!g.touch && inside(e)) {
        if (onto) flows.add(g.p.type, g.p.cfg, { edge: onto });
        else if (f.nodes.length === 1) flows.add(g.p.type, g.p.cfg, { from: startOf(f).id, port: 'out' });
        else flows.add(g.p.type, g.p.cfg, { at: world(e) });
        void reveal();
      }
    }
  }
  /** Puts a clicked block where it most likely belongs. */
  export function addSmart(p: Pick) {
    const s = SHAPES[p.type], start = startOf(f).id;
    const lone = s.event && (!s.check || !f.edges.some((e) => e.from === start));
    flows.add(p.type, p.cfg, lone ? { from: start, port: 'out' } : nextSpot(f, flows.sel));
    void reveal();
  }
  function join(a: string, port: string, b: string) {
    const g = { nodes: f.nodes, edges: [...f.edges] };
    const r = connect(g, a, port, b);
    if (r === 'loop') toast(t('A wire cannot go back up: the scenario would never end.'), { kind: 'danger' });
    if (r === 'full') toast(t('This scenario has as many wires as it can hold.'), { kind: 'danger' });
    if (r !== 'ok') return;
    flows.push();
    f.edges = g.edges;
  }

  function cutWire(id: string) {
    flows.push();
    f.edges = f.edges.filter((e) => e.id !== id);
    over = cutting = null;
    if (flows.wire === id) flows.wire = null;
  }
  export function removeSel() {
    if (flows.wire) cutWire(flows.wire);
    else if (flows.sel && nodeOf(f, flows.sel)?.type !== 'start') {
      flows.push();
      removeNode(f, flows.sel);
      flows.sel = null;
    }
  }
  export function endBranches() {
    flows.push();
    closeBranches(f);
    flows.auto = true;
  }
  function key(e: KeyboardEvent) {
    const el = e.target as HTMLElement;
    if (document.querySelector('dialog[open]') || el.closest('input, textarea, select')) return;
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'z') {
      e.preventDefault();
      if (e.shiftKey) flows.redo();
      else flows.undo();
    } else if (e.key === 'Delete' || e.key === 'Backspace') {
      if (flows.wire || flows.sel) e.preventDefault();
      removeSel();
    } else if (e.key === 'Escape') {
      flows.sel = flows.wire = null;
      flows.clearRun();
    } else if ((e.key === 'Enter' || e.key === ' ') && el.dataset.node) {
      e.preventDefault();
      flows.select(el.dataset.node);
    }
  }

  const wires = $derived(f.edges.map((e) => ({ e, cs: route(f, e, h) })).filter((w) => w.cs.length));
</script>

<svelte:window onpointermove={move} onpointerup={up} onpointercancel={up} onkeydown={key} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="cv" bind:this={cv} onpointerdown={down} style:background-size="{24 * view.z}px {24 * view.z}px" style:background-position="{view.x}px {view.y}px">
  <div class="world" style:transform="translate({view.x}px, {view.y}px) scale({view.z})" style:--grow={Math.min(1.5, Math.max(1, 1 / view.z))}>
    <svg class="wires" aria-hidden="true">
      {#each wires as { e, cs } (e.id)}
        {@const p = cs.map(pathD).join(' ')}
        <g class="w" class:w--over={over === e.id} class:w--sel={flows.wire === e.id} class:w--cut={cutting === e.id} class:w--hot={hot === e.id} class:w--ran={ran?.has(e.id)} class:w--off={ran && !ran.has(e.id)} class:w--now={ran?.has(e.id) && now.has(e.to)} data-edge={e.id} onpointerenter={() => enter(e.id)} onpointerleave={left}>
          <path class="w__hit" d={p} /><path class="w__line" d={p} />
        </g>
      {/each}
      {#if temp}<path class="w__temp" d={pathD(temp)} />{/if}
    </svg>
    {#each f.nodes as n (n.id)}
      {@const first = isFirst(f, n.id)}
      {@const ps = portsOf(f, n)}
      {@const s = step.get(n.id)}
      {@const detail = detailOf(n, d, cams)}
      <div class="node node--{n.type}" class:node--sel={flows.sel === n.id} class:node--bad={bad.has(n.id)} class:node--tgt={target === n.id} class:node--ran={!!s && !s.error && !s.skip} class:node--err={!!s?.error} class:node--now={now.has(n.id)} class:node--skip={n.off} class:node--off={flows.steps && !s && !now.has(n.id) && n.type !== 'start'}
        data-node={n.id} role="button" tabindex="0" aria-label={titleOf(n, first, d)} aria-pressed={flows.sel === n.id}
        style:width="{widthOf(n)}px" style:transform="translate({n.x - widthOf(n) / 2}px, {n.y}px)" bind:offsetHeight={heights[n.id]}>
        {#if n.type !== 'start'}<i class="node__in"></i>{/if}
        <FlowIcon icon={iconOf(n)} tone={toneOf(n.type)} round={n.type === 'end'} small={n.type === 'end'} />
        <span class="node__text"><b>{titleOf(n, first, d)}</b>{#if n.off}<span>{first ? t('Off: does not start it') : t('Off: passed over')}</span>{:else if detail}<span>{detail}</span>{/if}
          {#if n.type === 'start' && asleep && needsAI}<span class="node__note">{t('{count, plural, one {AI is off on # camera} other {AI is off on # cameras}}', { count: asleep })}</span>{/if}
          {#if n.type === 'start' && outsideHours(n.cfg, clock)}<span class="node__note">{t('Outside these hours now: it does not start by itself')}</span>{/if}</span>
        {#if now.has(n.id) || (s && !s.skip)}<span class="node__state">{#if now.has(n.id)}<LoaderCircle class="node__now app-spin" />{:else if s?.error}<CircleX class="node__err" />{:else}<CircleCheck class="node__ok" />{/if}</span>
        {:else if bad.has(n.id)}<TriangleAlert class="node__warn" />{/if}
        {#if n.type !== 'start' && n.type !== 'end'}
          <button type="button" class="node__use" class:node__use--off={n.off} data-tool role="switch" aria-checked={!n.off} aria-label={t('Use this block')} title={n.off ? t('Block is off. Click to turn it on') : t('Block is on. Click to turn it off')} onclick={() => flows.flip(n.id)}>{#if n.off}<PowerOff />{:else}<Power />{/if}</button>
        {/if}
        {#if flows.sel === n.id && n.type !== 'start'}
          <button type="button" class="plus plus--del node__del" data-tool onclick={removeSel} aria-label={t('Remove this block')} title={t('Remove this block')}><Trash /></button>
        {/if}
        {#each ps as p, i (p)}
          <button type="button" class="port" data-port={p} style:left="{((i + 0.5) / ps.length) * 100}%" tabindex="-1" aria-label={portText(n, p) ? t('Join from “{port}”', { port: portText(n, p) }) : t('Join to another block')}></button>
        {/each}
      </div>
    {/each}
    {#each f.nodes as n (n.id)}
      {@const ps = portsOf(f, n)}
      {#each ps as p (p)}
        {@const at = portPos(f, n, p, h)}
        {@const label = ps.length > 1 ? portText(n, p) : ''}
        {#if label}<span class="plabel plabel--{p}" class:plabel--ran={step.get(n.id)?.port === p} style:left="{at.x}px" style:top="{at.y + 20}px">{label}</span>{/if}
        {#if !f.edges.some((e) => e.from === n.id && e.port === p)}
          <button type="button" class="plus plus--open" data-tool onclick={() => onpicker({ from: n.id, port: p })} style:left="{at.x}px" style:top="{at.y + (label ? 48 : 28)}px" aria-label={t('Add the next block')}><Plus /></button>
        {/if}
      {/each}
    {/each}
    {#each wires as { e, cs } (e.id)}
      {@const m = along(cs, cs.length === 1 && portsOf(f, nodeOf(f, e.from)!).length > 1 ? 0.66 : 0.5)}
      {@const add = e.from !== startOf(f).id}
      <div class="wtools" class:wtools--show={over === e.id || flows.wire === e.id} data-tool role="group" aria-label={t('Wire')} onpointerenter={() => enter(e.id)} onpointerleave={left} style:left="{m.x}px" style:top="{m.y}px">
        {#if add}<button type="button" class="plus plus--mid" onclick={() => onpicker({ edge: e.id })} aria-label={t('Put a block in here')} title={t('Put a block in here')}><Plus /></button>{/if}
        <button type="button" class="plus plus--del" onpointerenter={() => (cutting = e.id)} onpointerleave={() => (cutting = null)} onclick={() => cutWire(e.id)} aria-label={t('Remove this wire')} title={t('Remove this wire')}><Trash /></button>
      </div>
    {/each}
  </div>
  {#if live}
    <div class="live live--{live.state}" data-tool role="status">
      {#if live.state === 'running'}<LoaderCircle class="app-spin" />{:else if live.state === 'ok'}<CircleCheck />{:else if live.state === 'failed'}<CircleX />{:else}<CircleStop />{/if}
      <span><b>{live.kind === 'sim' ? t('Simulation') : t('Test run')}</b>{liveText}</span>
      {#if live.state === 'running'}<button type="button" class="vn-btn" onclick={() => flows.stopLive()}><CircleStop />{t('Stop')}</button>
      {:else}<button type="button" class="vn-btn" onclick={onrerun}><RotateCw />{t('Run again')}</button>
        <button type="button" class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Close')} onclick={() => flows.clearRun()}><X /></button>{/if}
    </div>
  {/if}
  <div class="tools" data-tool>
    <button type="button" class="vn-btn vn-btn--icon" aria-label={t('Zoom in')} title={t('Zoom in')} onclick={() => zoom(1.2)}><ZoomIn /></button>
    <button type="button" class="vn-btn vn-btn--icon" aria-label={t('Zoom out')} title={t('Zoom out')} onclick={() => zoom(1 / 1.2)}><ZoomOut /></button>
    <button type="button" class="vn-btn vn-btn--icon" aria-label={t('Show everything')} title={t('Show everything')} onclick={() => fit()}><Maximize /></button>
    <button type="button" class="vn-btn" aria-label={t('Tidy up')} onclick={async () => { flows.push(); flows.auto = true; tidy(f, h); await tick(); fit(); }}><AlignVertical /><span>{t('Tidy up')}</span></button>
  </div>
</div>

{#if ghost}
  <div class="ghost" style:transform="translate({ghost.x + 8}px, {ghost.y + 8}px)"><FlowIcon icon={iconOf(ghost.p)} tone={toneOf(ghost.p.type)} small /><b>{titleOf(ghost.p, true, d)}</b></div>
{/if}

<style>
  .cv { flex: 1; min-width: 0; position: relative; overflow: hidden; background-color: var(--bg-000); background-image: radial-gradient(var(--line-100) 1.2px, transparent 1.2px); cursor: grab; touch-action: none; user-select: none; -webkit-user-select: none; }
  .cv:active { cursor: grabbing; }
  .world { position: absolute; left: 0; top: 0; transform-origin: 0 0; }
  .wires { position: absolute; left: 0; top: 0; width: 1px; height: 1px; overflow: visible; }
  .w path, .w__temp { fill: none; }
  .w__line { stroke: var(--ink-subtle); stroke-width: 2; }
  .w__hit { stroke: transparent; stroke-width: 18; pointer-events: stroke; cursor: pointer; }
  .w:hover .w__line, .w--over .w__line { stroke: var(--ink); }
  .w--off .w__line { opacity: .35; }
  .w--ran .w__line { stroke: var(--ok); stroke-width: 3.5; }
  .w--sel .w__line { stroke: var(--brand); stroke-width: 3; }
  .w--hot .w__line { stroke: var(--brand); stroke-width: 5; }
  .w--cut .w__line { stroke: var(--danger); stroke-width: 3; opacity: 1; }
  .w__temp { stroke: var(--brand); stroke-width: 3; stroke-dasharray: 6 5; }

  .node { box-sizing: border-box; position: absolute; left: 0; top: 0; min-height: 60px; display: flex; align-items: center; gap: 12px; padding: 12px; background: var(--bg-100); border: 1.5px solid var(--line-200); border-radius: 12px; cursor: pointer; transition: opacity .2s; }
  .node:hover { border-color: var(--ink-muted); }
  .node:focus-visible { outline: 2px solid var(--focus); outline-offset: 3px; }
  .node--end { min-height: 44px; padding: 5px 16px 5px 8px; border-radius: 99px; }
  /* Where it begins: the logo's colours as its border, and its gradient inside as a tint light enough to read on. */
  .node--start, .node--start:hover {
    border: 2px solid transparent;
    background:
      linear-gradient(120deg, color-mix(in srgb, #6366f1 20%, var(--bg-100)), color-mix(in srgb, #2563eb 11%, var(--bg-100)) 50%, color-mix(in srgb, #06b6d4 18%, var(--bg-100))) padding-box,
      conic-gradient(from var(--start-turn), #6366f1, #2563eb 30%, #06b6d4 50%, #2563eb 70%, #6366f1) border-box;
    animation: start-run 6s linear infinite;
  }
  /* The border's colours travel slowly round the block. Registered as an angle, or it would jump instead of turn. */
  @property --start-turn { syntax: '<angle>'; inherits: false; initial-value: 300deg; }
  @keyframes start-run { to { --start-turn: 660deg; } }
  .node--bad { border-color: var(--warn); }
  .node--skip { border-style: dashed; background: var(--bg-000); }
  .node--skip > :global(:first-child), .node--skip .node__text { opacity: .55; }
  .node--off { opacity: .38; }
  .node--now { border-color: var(--brand); animation: at-work 1.2s ease-in-out infinite; }
  @keyframes at-work { 50% { box-shadow: 0 0 0 6px var(--brand-soft); } }
  .node__use { flex: none; display: flex; align-items: center; justify-content: center; width: 32px; height: 32px; margin: -4px -4px -4px 0; padding: 0; border: 0; border-radius: 50%; background: none; color: var(--ok); cursor: pointer; }
  .node__use:hover { background: var(--bg-300); }
  .node__use:focus-visible { outline: 2px solid var(--focus); }
  .node__use--off { color: var(--ink-muted); }
  .node__use :global(svg) { width: 16px; height: 16px; }
  .node__state { position: absolute; right: -10px; top: -11px; display: flex; border-radius: 50%; background: var(--bg-000); }
  .node--sel:not(.node--start) .node__state { right: 20px; }
  .node .node__note { color: var(--warn); font-weight: 600; }
  .node :global(.node__now), .node :global(.node__ok) { width: 20px; height: 20px; flex: none; color: var(--brand); }
  .node :global(.node__ok) { color: var(--ok); }
  .w--now .w__line { stroke: var(--brand); stroke-width: 3.5; stroke-dasharray: 8 6; animation: flow 0.5s linear infinite; }
  @keyframes flow { to { stroke-dashoffset: -14; } }
  .live { position: absolute; left: 50%; bottom: 60px; transform: translateX(-50%); z-index: 5; box-sizing: border-box; display: flex; align-items: center; gap: 12px; width: max-content; max-width: calc(100% - 24px); padding: 8px 8px 8px 14px; border: 1.5px solid var(--brand); border-radius: 12px; background: var(--bg-100); box-shadow: var(--shadow-overlay); font-size: 13px; line-height: 18px; cursor: default; }
  .live span { min-width: 0; overflow-wrap: anywhere; }
  .live span b { display: block; font-weight: 600; }
  .live > :global(svg) { width: 20px; height: 20px; flex: none; color: var(--brand); }
  .live .vn-btn { flex: none; }
  .live--ok { border-color: var(--ok); }
  .live--ok > :global(svg) { color: var(--ok); }
  .live--failed { border-color: var(--danger); }
  .live--failed > :global(svg) { color: var(--danger); }
  .live--stopped { border-color: var(--line-200); }
  .live--stopped > :global(svg) { color: var(--ink-muted); }
  .node--ran { border-color: var(--ok); }
  .node--err { border-color: var(--danger); }
  .node--sel { border-color: var(--brand); box-shadow: 0 0 0 3px var(--brand-soft); }
  .node--tgt { border-color: var(--ok); box-shadow: 0 0 0 3px var(--ok); }
  .node__text { flex: 1; min-width: 0; }
  .node__text b { display: block; font-size: 14px; line-height: 19px; font-weight: 600; }
  .node__text span { display: block; font-size: 12.5px; line-height: 17px; color: var(--ink-muted); margin-top: 1px; overflow-wrap: anywhere; }
  .node :global(.node__warn), .node :global(.node__err) { width: 20px; height: 20px; flex: none; color: var(--warn); }
  .node :global(.node__err) { color: var(--danger); }
  .node__in { position: absolute; left: 50%; top: -5px; width: 9px; height: 9px; margin-left: -4.5px; border-radius: 50%; background: var(--ink-subtle); }
  .port { position: absolute; bottom: -8px; box-sizing: border-box; width: 15px; height: 15px; margin-left: -7.5px; padding: 0; border-radius: 50%; background: var(--bg-000); border: 2.5px solid var(--brand); cursor: crosshair; }
  .port::after { content: ""; position: absolute; inset: -9px; }
  .port:hover { background: var(--brand); }

  .plabel { position: absolute; transform: translate(-50%, -50%); font-size: 12px; line-height: 18px; font-weight: 600; padding: 0 8px; border-radius: 99px; background: var(--bg-300); color: var(--ink); white-space: nowrap; pointer-events: none; }
  .plabel--yes, .plabel--stranger { background: var(--brand-fill); color: var(--on-brand-fill); }
  .plabel--ran { outline: 2.5px solid var(--ok); }
  .plus { box-sizing: border-box; position: absolute; width: 24px; height: 24px; margin: -12px; padding: 0; border-radius: 50%; border: 1.5px solid var(--line-200); background: var(--bg-100); color: var(--ink-muted); display: flex; align-items: center; justify-content: center; cursor: pointer; }
  .plus :global(svg) { width: 14px; height: 14px; }
  /* Drawn larger as the drawing gets smaller, so they stay easy to hit. */
  .wtools { position: absolute; transform: translate(-50%, -50%) scale(var(--grow)); display: flex; align-items: center; gap: 6px; padding: 4px; opacity: 0; pointer-events: none; transition: opacity .12s; }
  .wtools .plus { position: static; margin: 0; }
  .wtools--show, .wtools:focus-within { opacity: 1; pointer-events: auto; z-index: 2; }
  .plus--mid { border-color: var(--brand); color: var(--brand); }
  .plus:hover { background: var(--brand-fill); border-color: var(--brand-fill); color: var(--on-brand-fill); }
  .plus--open { width: 28px; height: 28px; margin: -14px; border-style: dashed; border-color: var(--brand); color: var(--brand); }
  .plus--del { color: var(--danger); border-color: var(--danger); }
  .plus--del:hover { background: var(--danger); border-color: var(--danger); color: var(--bg-100); }
  .node__del { top: -2px; right: -2px; transform: scale(var(--grow)); }
  .node__del::after { content: ""; position: absolute; inset: -5px; }
  .tools { position: absolute; left: 12px; bottom: 12px; display: flex; gap: 6px; cursor: default; }
  .tools .vn-btn { border: 1px solid var(--line-100); }
  .ghost { position: fixed; left: 0; top: 0; z-index: 50; display: flex; align-items: center; gap: 10px; padding: 8px 14px 8px 8px; background: var(--bg-100); border: 1.5px solid var(--brand); border-radius: 12px; pointer-events: none; font-size: 13px; }
  @media (max-width: 900px) { .tools .vn-btn span { display: none; } }
  @media (prefers-reduced-motion: reduce) { .node, .wtools { transition: none; } .node--now, .w--now .w__line { animation: none; } }
</style>
