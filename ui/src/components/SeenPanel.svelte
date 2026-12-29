<script lang="ts">
  // The column beside the live pictures: who and what went past the cameras on
  // screen, newest first, as it happens. A card opens everything known about it.
  import { untrack } from 'svelte';
  import { t, currentLanguage } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { guard } from '../lib/guard.svelte.ts';
  import { errorText } from '../lib/errors.ts';
  import { mergeNewest } from '../lib/dashboard.ts';
  import { mergeEvent } from '../lib/events.ts';
  import { classLabel, kindLabel, ruleTypeLabel } from '../lib/event-labels.ts';
  import { outfitLabel } from '../lib/colors.ts';
  import { CLASSES, detections, filtersOn, inView, LIMITS, LIVE_MS, noFilter, passes, query, dayRange, seenLimit, setSeenLimit, type Detection } from '../lib/seen.ts';
  import { keyOf, parseKey, type ChannelKey } from '../lib/wall.ts';
  import type { AIViolation, DeviceEvent, SeenObject } from '../core/index.ts';
  import ClassIcon from './ClassIcon.svelte';
  import EventPicture from './EventPicture.svelte';
  import SeenDialog from './SeenDialog.svelte';
  import ViolationPicture from './ViolationPicture.svelte';
  import ScanEye from '@lucide/svelte/icons/scan-eye';
  import ListFilter from '@lucide/svelte/icons/list-filter';
  import Search from '@lucide/svelte/icons/search';
  import X from '@lucide/svelte/icons/x';
  import ImageOff from '@lucide/svelte/icons/image-off';
  import ArrowUp from '@lucide/svelte/icons/arrow-up';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  let { keys }: { keys: ChannelKey[] } = $props();

  const PAGE = 30;
  /** The computer's own cameras: a paired Hub keeps its detections to itself. */
  const local = $derived(keys.filter((k) => !app.device(parseKey(k).deviceId)?.remote).slice(0, 64));
  /** Changes only when the cameras do. */
  const watched = $derived(local.join('|'));

  let seen = $state.raw<SeenObject[]>([]);
  let violations = $state.raw<AIViolation[]>([]);
  let events = $state.raw<DeviceEvent[]>([]);
  let now = $state(Date.now());
  let loaded = $state(false);
  let more = $state(false);
  let older = $state(false);
  let error = $state('');
  let filter = $state(noFilter());
  /** What was typed, looked up once the typing stops. */
  let typed = $state('');
  let choosing = $state(false);
  /** Never more in the list: a camera on a road sees thousands a day. */
  let most = $state(seenLimit());
  const on = $derived(filtersOn(filter));
  const narrowed = $derived(on > 0 || !!filter.text);
  const asked = $derived(JSON.stringify(query(filter)));
  let open = $state<Detection | null>(null);

  const channels = () => local.map((k) => parseKey(k)).map((c) => ({ deviceId: c.deviceId, channel: c.channel }));
  const mine = (e: { deviceId: string; channel: number }) => local.includes(keyOf(e.deviceId, e.channel));

  let seq = 0;
  async function load() {
    const core = app.core;
    if (!core || !local.length) return void (loaded = true);
    const n = ++seq;
    const span = (filter.day && dayRange(filter.day)) || { from: new Date(Date.now() - 864e5).toISOString() };
    try {
      const [r, v] = await Promise.all([
        core.recentSeen({ channels: channels(), limit: PAGE, ...query(filter) }),
        // Without rules there are none; the list stands without them.
        core.aiViolations({ channels: channels(), ...span, limit: PAGE }).catch(() => null),
      ]);
      if (n !== seq) return;
      const next = mergeNewest(seen, r.seen, most);
      if (next.length === r.seen.length) more = !!r.more;
      seen = next;
      if (v) violations = v.violations;
      error = '';
    } catch (e) {
      if (n === seq) error = errorText(e);
    } finally {
      if (n === seq) loaded = true;
    }
  }

  async function showMore() {
    const last = seen.at(-1);
    if (!app.core || !last || older || !more || seen.length >= most) return;
    older = true;
    const was = watched + asked;
    try {
      const r = await app.core.recentSeen({ channels: channels(), before: last.id, limit: Math.min(PAGE, most - seen.length), ...query(filter) });
      if (was !== watched + asked || seen.at(-1)?.id !== last.id) return;
      seen = [...seen, ...r.seen];
      more = !!r.more;
      // What was read further down stays, however many new ones come in on top.
      if (held) held = items;
    } catch (e) {
      error = errorText(e);
    } finally {
      older = false;
    }
  }

  $effect(() => {
    const core = app.core;
    void watched;
    events = [];
    if (!core) return;
    let gone = false;
    core.listEvents({ from: new Date(Date.now() - LIVE_MS).toISOString(), to: new Date().toISOString(), source: 'ai', limit: 100 }).then(
      (l) => { if (!gone) for (const e of l) if (mine(e) && inView(e, Date.now())) events = mergeEvent(events, e, 50); },
      () => {},
    );
    // A busy road sees several a second: at most two readings a second.
    let timer: ReturnType<typeof setTimeout> | undefined;
    const soon = () => {
      timer ??= setTimeout(() => {
        timer = undefined;
        if (!document.hidden) void load();
      }, 500);
    };
    const offs = [
      core.onSeen((n) => { if (mine(n)) soon(); }),
      core.onEvent((e) => {
        if (e.source !== 'ai' || !mine(e)) return;
        if (e.kind === 'violation') soon();
        else events = e.end ? events.filter((x) => x.id !== e.id) : mergeEvent(events, e, 50);
      }),
    ];
    const tick = setInterval(() => (now = Date.now()), 5000);
    document.addEventListener('visibilitychange', soon);
    return () => {
      gone = true;
      for (const off of offs) off();
      clearInterval(tick);
      clearTimeout(timer);
      document.removeEventListener('visibilitychange', soon);
    };
  });

  // Read again from the newest for other cameras or another filter.
  $effect(() => {
    void watched;
    void asked;
    if (!app.core) return;
    seen = [];
    violations = [];
    loaded = false;
    more = false;
    untrack(() => void load());
  });
  $effect(() => {
    const text = typed.trim();
    const timer = setTimeout(() => (filter.text = text), 300);
    return () => clearTimeout(timer);
  });

  const all = $derived(detections(seen, violations, events, Math.max(now, Date.now()), more).filter((d) => passes(d, filter)).slice(0, most));
  // While the pointer is on the list, or it is scrolled, it holds still: a card
  // must not move away from under a click.
  let list = $state<HTMLElement>();
  let held = $state.raw<Detection[] | null>(null);
  let over = false;
  const hold = () => (held ??= all);
  function release() {
    if (!over && !open && (list?.scrollTop ?? 0) < 8) held = null;
  }
  $effect(() => {
    void watched;
    void asked;
    held = null;
  });
  const items = $derived.by(() => {
    if (!held) return all;
    const now = new Map(all.map((d) => [d.key, d]));
    // Older ones asked for with the button still come in at the end.
    const known = new Set(held.map((d) => d.key));
    const end = held.at(-1);
    const at = (d: Detection) => d.last ?? d.first;
    return [...held.map((d) => now.get(d.key) ?? d), ...(end ? all.filter((d) => !d.live && !known.has(d.key) && at(d) <= at(end)) : all)];
  });
  const fresh = $derived.by(() => {
    if (!held) return 0;
    const known = new Set(items.map((d) => d.key));
    return all.filter((d) => !d.live && !known.has(d.key)).length;
  });
  function scrolled() {
    if (!list) return;
    if (list.scrollTop >= 8) hold();
    else release();
    if (list.scrollHeight - list.scrollTop - list.clientHeight < 300) void showMore();
  }

  // The keys go from card to card, in the list and in the open dialog.
  const card = (key: string) => list?.querySelector<HTMLElement>(`[data-key="${key}"]`);
  const place = $derived(open ? items.findIndex((d) => d.key === open?.key) : -1);
  async function step(by: 1 | -1) {
    // The one open must keep its place while new ones push the last out.
    held = items;
    if (place < 0) return;
    if (place + by >= items.length) await showMore();
    const next = items[place + by];
    if (!next || !open) return;
    open = next;
    card(next.key)?.scrollIntoView({ block: 'nearest' });
  }
  function show(d: Detection) {
    hold();
    open = d;
  }
  function shut() {
    const key = open?.key;
    open = null;
    release();
    if (key) requestAnimationFrame(() => card(key)?.focus({ preventScroll: true }));
  }
  function move(e: KeyboardEvent) {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    // Not also to the wall, where they move a camera.
    e.stopPropagation();
    e.preventDefault();
    hold();
    const at = items.findIndex((d) => d.key === (e.target as HTMLElement).dataset.key);
    const next = items[at + (e.key === 'ArrowDown' ? 1 : -1)];
    if (next) card(next.key)?.focus();
  }
  function toggleClass(c: string) {
    filter.classes = filter.classes.includes(c) ? filter.classes.filter((x) => x !== c) : [...filter.classes, c];
  }
  function clear() {
    typed = '';
    filter = noFilter();
  }
  function limit(n: number) {
    most = n;
    setSeenLimit(n);
    seen = seen.slice(0, n);
    void load();
  }
  function toTop() {
    held = null;
    list?.scrollTo({ top: 0 });
  }

  const today = $derived(new Intl.DateTimeFormat(currentLanguage(), { hour: '2-digit', minute: '2-digit', second: '2-digit' }));
  const other = $derived(new Intl.DateTimeFormat(currentLanguage(), { day: 'numeric', month: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit' }));
  const clock = (ms: number) => (new Date(ms).toDateString() === new Date().toDateString() ? today : other).format(ms);
  const camera = (d: Detection) => app.lookup(keyOf(d.deviceId, d.channel)).channel?.name || t('Channel {n}', { n: d.channel });
  const img = (b: string) => `data:image/jpeg;base64,${b}`;
  const title = (d: Detection) =>
    d.violation ? ruleTypeLabel(d.violation.ruleType) : d.seen?.person?.name ?? (d.cls ? classLabel(d.cls) : kindLabel(d.kind));
  const icon = (d: Detection) => (d.kind === 'violation' ? 'violation' : d.cls || d.event?.raw || d.kind);
</script>

<aside class="sp" aria-label={t('Detections')}>
  <div class="sp-head">
    <ScanEye />
    <h2>{t('Detections')}</h2>
    <span class="app-spacer"></span>
    <button class="vn-btn vn-btn--ghost vn-btn--sm vn-btn--icon" onclick={() => (guard.events = false)} aria-label={t('Close')} title={t('Close')}><X /></button>
  </div>
  <div class="sp-find">
    <label class="sp-search"><Search /><input type="search" maxlength="40" bind:value={typed} placeholder={t('Plate or name')} aria-label={t('Search detections by plate or name')} /></label>
    <button class="vn-btn vn-btn--sm vn-btn--icon {on || choosing ? 'vn-btn--soft' : 'vn-btn--ghost'}" aria-expanded={choosing} aria-label={on ? t('Filter, {n} on', { n: on }) : t('Filter')} title={t('Filter')} onclick={() => (choosing = !choosing)}><ListFilter />{#if on}<i class="sp-count" aria-hidden="true">{on}</i>{/if}</button>
  </div>
  {#if choosing}
    <div class="vn-card sp-filter">
      <div role="group" aria-label={t('Kind')} class="sp-chips">
        {#each CLASSES as c (c)}<button aria-pressed={filter.classes.includes(c)} onclick={() => toggleClass(c)}><ClassIcon cls={c} />{classLabel(c)}</button>{/each}
        <button aria-pressed={filter.violations} onclick={() => (filter.violations = !filter.violations)}><ClassIcon cls="violation" />{t('Violations')}</button>
      </div>
      <label class="sp-row"><span>{t('Day')}</span><input class="vn-input" type="date" bind:value={filter.day} /></label>
      <label class="sp-row"><span>{t('Show at most')}</span><select class="vn-input" value={most} onchange={(e) => limit(Number(e.currentTarget.value))}>{#each LIMITS as n (n)}<option value={n}>{n}</option>{/each}</select></label>
      {#if narrowed}<button class="vn-btn vn-btn--sm" onclick={clear}>{t('Clear filters')}</button>{/if}
    </div>
  {/if}
  {#if error}<div class="vn-banner vn-banner--warn" role="alert"><TriangleAlert /><div>{error}</div></div>{/if}
  {#if fresh}<button class="vn-btn vn-btn--sm vn-btn--soft sp-new" onclick={toTop}><ArrowUp />{t('{count, plural, one {# new} other {# new}}', { count: fresh })}</button>{/if}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="sp-scroll" bind:this={list} onpointerenter={() => { over = true; hold(); }} onpointerleave={() => { over = false; release(); }} onscroll={scrolled}>
    {#if !loaded}
      <p class="sp-note" role="status"><LoaderCircle class="app-spin" />{t('Loading…')}</p>
    {:else if !items.length && !error}
      {#if narrowed}<p class="sp-note">{t('Nothing found for this search on the cameras on screen.')}</p>{:else}
      <p class="sp-note">{t('Nothing detected yet. People and vehicles appear here as they go past the cameras on screen.')}</p>{/if}
    {/if}
    <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
    <ul onkeydown={move}>
      {#each items as d (d.key)}
        {@const s = d.seen}
        {@const pic = s?.plate?.vehicleJpeg ?? s?.thumb}
        <li>
          <button class="sp-card" data-key={d.key} onclick={() => show(d)}>
            <span class="sp-pic">
              {#if d.violation}<ViolationPicture violation={d.violation} />
              {:else if d.event}<EventPicture event={d.event} />
              {:else if pic}<img src={img(pic)} alt="" />
              {:else}<ImageOff />{/if}
            </span>
            <span class="sp-text">
              <span class="sp-title"><ClassIcon cls={icon(d)} /><b>{title(d)}</b></span>
              {#if s?.plate?.plate}<span class="sp-plate">{#if s.plate.plateJpeg}<img src={img(s.plate.plateJpeg)} alt="" />{/if}<b class="vn-plate">{s.plate.display}</b></span>{/if}
              {#if s?.vehicle && (s.vehicle.name || s.vehicle.group)}<span class="sp-mark sp-mark--known">{s.vehicle.name || s.vehicle.group}</span>{/if}
              {#each s?.violations ?? [] as v (v.id)}<span class="sp-mark sp-mark--danger">{ruleTypeLabel(v.ruleType)}</span>{/each}
              {#if s?.color && s.color !== 'unknown' && !s.plate?.plate}<span>{outfitLabel(s.kind, s.color, s.color2)}</span>{/if}
              <span>{camera(d)}</span>
              {#if d.live}<span class="sp-live"><i aria-hidden="true"></i>{t('In view now')}</span>{:else}<span class="sp-time">{clock(d.last ?? d.first)}</span>{/if}
            </span>
          </button>
        </li>
      {/each}
    </ul>
    {#if loaded && seen.length >= most}<p class="sp-note">{t('Showing the newest {n}. Search or pick a day to find older ones.', { n: most })}</p>{:else if more && loaded}<button class="vn-btn vn-btn--ghost vn-btn--sm" disabled={older} onclick={showMore}>{t('Show more')}</button>{/if}
  </div>
</aside>

<SeenDialog detection={open} place={place + 1} count={items.length} more={more && seen.length < most} onstep={(by) => void step(by)} onclose={shut} onsaved={() => void load()} />

<style>
  .sp { flex: none; display: flex; flex-direction: column; gap: var(--space-2); width: 300px; box-sizing: border-box; padding: var(--space-3) 0 0 var(--space-3); border-left: 1px solid var(--line-100); background: var(--bg-000); min-height: 0; }
  .sp > :not(.sp-scroll) { margin-right: var(--space-3); }
  .sp-head { display: flex; align-items: center; gap: var(--space-2); }
  .sp-head h2 { margin: 0; font-size: 15px; font-weight: 600; }
  .sp-head > :global(svg) { width: 18px; height: 18px; }
  .sp-find { display: flex; align-items: center; gap: var(--space-2); }
  .sp-find > button { position: relative; }
  .sp-search { flex: 1; min-width: 0; display: flex; align-items: center; gap: 6px; height: 32px; box-sizing: border-box; padding: 0 10px; border: 1px solid var(--line-200, var(--line-100)); border-radius: var(--radius-md); background: var(--bg-100); color: var(--ink-muted); }
  .sp-search:focus-within { outline: 2px solid var(--focus); outline-offset: 1px; }
  .sp-search :global(svg) { flex: none; width: 15px; height: 15px; }
  .sp-search input { flex: 1; min-width: 0; border: 0; outline: 0; background: none; color: var(--ink); font: inherit; font-size: 13px; }
  .sp-count { position: absolute; top: -4px; right: -4px; min-width: 16px; height: 16px; border-radius: 8px; background: var(--brand); color: #fff; font: 600 10px/16px inherit; font-style: normal; text-align: center; }
  .sp-filter { gap: var(--space-3); padding: var(--space-3); }
  .sp-chips { --ci: 17px; display: flex; flex-wrap: wrap; gap: 6px; }
  .sp-chips button { display: inline-flex; align-items: center; gap: 6px; padding: 3px 10px 3px 4px; border: 1px solid var(--line-100); border-radius: 999px; background: none; color: var(--ink-muted); font: inherit; font-size: 12px; line-height: 18px; cursor: pointer; }
  .sp-chips button[aria-pressed='true'] { border-color: var(--brand); color: var(--brand); background: var(--brand-soft); }
  .sp-row { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); font-size: 13px; }
  .sp-row .vn-input { width: 140px; }
  .sp-new { justify-content: center; }
  .sp-scroll { flex: 1; min-height: 0; overflow-y: auto; padding-right: var(--space-3); padding-bottom: var(--space-3); }
  .sp-note { display: flex; align-items: center; gap: var(--space-2); margin: var(--space-2) 0; font-size: 13px; color: var(--ink-muted); }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--space-2); }
  .sp-card { display: flex; align-items: center; gap: var(--space-3); width: 100%; box-sizing: border-box; padding: var(--space-2); border: 1px solid var(--line-100); border-radius: var(--radius-md); background: var(--bg-100); color: inherit; font: inherit; text-align: left; cursor: pointer; }
  .sp-card:hover { background: var(--bg-200); }
  .sp-card:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
  .sp-pic { flex: none; display: grid; place-items: center; width: 76px; height: 76px; border-radius: 4px; overflow: hidden; background: var(--bg-200); color: var(--ink-muted); }
  .sp-pic :global(img) { width: 100%; height: 100%; object-fit: cover; }
  .sp-pic :global(.app-evpic) { width: 100%; height: 100%; }
  .sp-text { flex: 1; min-width: 0; display: flex; flex-direction: column; align-items: flex-start; gap: 3px; font-size: 12px; line-height: 16px; color: var(--ink-muted); overflow-wrap: anywhere; }
  .sp-title { --ci: 20px; display: flex; align-items: center; gap: 6px; }
  .sp-title b { font-size: 13px; font-weight: 600; color: var(--ink); }
  .sp-plate { display: flex; align-items: center; flex-wrap: wrap; gap: 4px 6px; color: var(--ink); font-size: 14px; }
  .sp-plate img { display: block; max-width: 60px; max-height: 24px; border-radius: 2px; }
  .sp-mark { font-weight: 600; }
  .sp-mark--known { color: var(--brand); }
  .sp-mark--danger { color: var(--danger); }
  .sp-time { font-variant-numeric: tabular-nums; }
  .sp-live { display: inline-flex; align-items: center; gap: 6px; color: var(--ok); font-weight: 600; }
  .sp-live i { width: 7px; height: 7px; border-radius: 50%; background: currentColor; animation: sp-pulse 1.4s ease-in-out infinite; }
  @keyframes sp-pulse { 50% { opacity: .3; } }
  @media (prefers-reduced-motion: reduce) { .sp-live i { animation: none; } }
</style>
