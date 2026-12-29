<script lang="ts">
  // Everything known about one detection: its picture, where and when, the
  // plate, who or whose it is, the lines crossed and the rules broken.
  import { t, currentLanguage } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { classLabel, kindLabel, ruleTypeLabel } from '../lib/event-labels.ts';
  import { outfitLabel } from '../lib/colors.ts';
  import { formatDuration } from '../lib/events.ts';
  import { eventPicture, seenScene } from '../lib/event-pictures.ts';
  import { dirLabel, frameStyle, violationDetail, violationStatusLabel } from '../lib/ai-rules.ts';
  import { confidenceLabel, plateClassName, plateColorLabel } from '../lib/plates.ts';
  import { aiErrorText } from '../lib/ai-text.ts';
  import { asEvent, type Detection } from '../lib/seen.ts';
  import { keyOf } from '../lib/wall.ts';
  import type { DeviceEvent, SeenObject, Zone } from '../core/index.ts';
  import Dialog from './Dialog.svelte';
  import ClassIcon from './ClassIcon.svelte';
  import EventQuickView from './EventQuickView.svelte';
  import ViolationPicture from './ViolationPicture.svelte';
  import ImageOff from '@lucide/svelte/icons/image-off';
  import ChevronDown from '@lucide/svelte/icons/chevron-down';
  import ChevronUp from '@lucide/svelte/icons/chevron-up';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import Video from '@lucide/svelte/icons/video';
  import CarFront from '@lucide/svelte/icons/car-front';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  interface Props {
    detection: Detection | null;
    /** Which of how many it is, from 1; more: older ones can still be read. */
    place: number;
    count: number;
    more: boolean;
    /** To the next (1) or previous (-1) one in the list. */
    onstep: (by: 1 | -1) => void;
    onclose: () => void;
    /** A vehicle was added to the known ones. */
    onsaved: () => void;
  }
  let { detection, place, count, more, onstep, onclose, onsaved }: Props = $props();

  let quick = $state<DeviceEvent | null>(null);
  let scene = $state.raw<{ url: string; box?: number[] } | null>(null);
  let looking = $state(false);
  /** Whether the camera reads plates; undefined until known. */
  let reads = $state<boolean | undefined>();
  /** The vehicle or person that made a violation, once it has left. */
  let found = $state.raw<SeenObject | undefined>();
  let zones = $state.raw<Zone[]>([]);
  let adding = $state(false);
  let name = $state('');
  let group = $state('');
  let saving = $state(false);
  let error = $state('');
  let saved = $state.raw<SeenObject['vehicle']>(undefined);

  $effect(() => {
    const d = detection;
    const core = app.core;
    scene = null;
    looking = false;
    found = undefined;
    reads = undefined;
    zones = [];
    adding = false;
    name = '';
    group = '';
    error = '';
    saved = undefined;
    if (!d || !core) return;
    let live = true;
    // The whole view: of the event while it is still in view, then of the very
    // frame it was seen best in. An event's own picture is no good for that: one
    // event goes on over everything that follows closely.
    const got = d.event?.snapshot ? eventPicture(core, d.event.id).then((url) => url && { url }) : d.seen ? seenScene(core, d.seen.id) : null;
    if (got) {
      looking = true;
      void got.then((p) => {
        if (!live) return;
        scene = p || null;
        looking = false;
      });
    }
    if (d.violation?.objectId)
      core.recentSeen({ channels: [{ deviceId: d.deviceId, channel: d.channel }], object: d.violation.objectId }).then((r) => { if (live) found = r.seen[0]; }, () => {});
    core.getAISettings(d.deviceId, d.channel).then((r) => { if (live) [zones, reads] = [r.config.zones, !!r.config.plates]; }, () => {});
    return () => { live = false; };
  });

  const s = $derived(detection?.seen ?? found);
  const plate = $derived(s?.plate);
  const vehicle = $derived(saved ?? s?.vehicle);
  const breaks = $derived(detection?.violation ? [detection.violation] : s?.violations ?? []);
  /** A violation keeps its picture for good. */
  const shot = $derived(breaks.find((v) => v.pictures & 1));
  const cam = $derived(detection ? app.lookup(keyOf(detection.deviceId, detection.channel)) : undefined);
  const camera = $derived(cam?.channel?.name || t('Channel {n}', { n: detection?.channel ?? 0 }));
  const kind = $derived(!detection ? '' : detection.cls ? classLabel(detection.cls) : kindLabel(detection.kind));
  const title = $derived(!detection ? '' : detection.violation ? ruleTypeLabel(detection.violation.ruleType) : s?.person?.name ?? (plate?.plate ? `${kind} ${plate.display}` : kind));
  /** Why a vehicle has no plate here. */
  const noPlate = $derived(
    !detection || plate || !(detection.event?.kind === 'vehicle' || ['car', 'motorbike', 'motorcycle', 'truck', 'bus'].includes(detection.cls)) ? ''
    : reads === undefined ? '…'
    : !reads ? t('This camera does not read plates.')
    : detection.live ? t('Shown once the vehicle has left the picture.')
    : t('Unreadable'),
  );
  function turnOn() {
    onclose();
    app.openAI('cameras');
  }
  const crop = $derived(plate?.vehicleJpeg ?? s?.thumb);
  const fmt = $derived(new Intl.DateTimeFormat(currentLanguage(), { day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit' }));
  const img = (b: string) => `data:image/jpeg;base64,${b}`;
  function zoneName(id: string): string {
    const z = zones.find((x) => x.id === id);
    if (z?.name) return z.name;
    const line = z?.type === 'line';
    const n = zones.filter((x) => (x.type === 'line') === line).indexOf(z as Zone) + 1;
    return !z ? '' : line ? t('Line {n}', { n }) : t('Zone {n}', { n });
  }

  /** Up and down go through the list, unless something is being typed or is open on top. */
  function move(e: KeyboardEvent) {
    if (!detection || quick || adding || e.altKey || e.ctrlKey || e.metaKey || (e.key !== 'ArrowDown' && e.key !== 'ArrowUp')) return;
    if (document.querySelectorAll('dialog[open]').length > 1) return;
    e.preventDefault();
    e.stopPropagation();
    if (!e.repeat || !looking) onstep(e.key === 'ArrowDown' ? 1 : -1);
  }

  async function save() {
    if (!app.core || !plate?.plate || saving) return;
    saving = true;
    error = '';
    try {
      const v = { plate: plate.plate, ...(name.trim() ? { name: name.trim() } : {}), ...(group.trim() ? { group: group.trim() } : {}) };
      await app.core.setFleet([v]);
      saved = { id: 0, name: v.name, group: v.group };
      adding = false;
      onsaved();
    } catch (e) {
      error = aiErrorText(e);
    } finally {
      saving = false;
    }
  }
</script>

<svelte:window onkeydowncapture={move} />

<Dialog open={!!detection} size="lg" {title} {onclose}>
  {#if detection}
    <div class="sd">
      <div class="sd-pics">
        {#if detection.violation}
          <div class="sd-pic sd-pic--scene"><ViolationPicture violation={detection.violation} box /></div>
        {:else}
          {#if !detection.live}<div class="sd-pic sd-pic--crop">{#if crop}<img data-zoom src={img(crop)} alt={title} />{:else}<ImageOff />{/if}</div>{/if}
          {#if scene}
            <figure><div class="sd-pic sd-pic--scene"><img data-zoom src={scene.url} alt={t('Whole view of the camera')} />{#if scene.box && frameStyle(scene.box)}<span class="sd-box" style={frameStyle(scene.box)} aria-hidden="true"></span>{/if}</div><figcaption>{t('Whole view of the camera')}</figcaption></figure>
          {:else if looking}<div class="sd-pic sd-pic--scene"><LoaderCircle class="app-spin" /></div>
          {:else if shot}<figure><div class="sd-pic sd-pic--scene"><ViolationPicture violation={shot} box /></div><figcaption>{t('Whole view of the camera')}</figcaption></figure>
          {:else if s}<p class="sd-muted">{t('The whole view is kept only for the latest detections, until VNVR closes. Watch the recording to see this one.')}</p>{/if}
        {/if}
      </div>
      <div class="sd-info">
      <dl class="sd-facts">
        {#if plate}
          <div class="sd-wide"><dt>{t('Plate')}</dt><dd class="sd-plate">
            {#if plate.plateJpeg}<img data-zoom src={img(plate.plateJpeg)} alt={t('Plate')} />{/if}
            {#if plate.plate}<b class="vn-plate">{plate.display}</b><span class="sd-muted">{confidenceLabel(plate.confidence)}</span>{:else}<span class="sd-muted">{t('Unreadable')}</span>{/if}
          </dd></div>
          {#if plate.plate && (plate.className || (plate.color && plate.color !== 'unknown'))}<div><dt>{t('Plate type')}</dt><dd>{plate.className ? plateClassName(plate.className) : plateColorLabel(plate.color)}</dd></div>{/if}
          {#if vehicle}<div><dt>{t('Known vehicle')}</dt><dd>{[vehicle.name, vehicle.group].filter(Boolean).join(' · ') || t('On the list')}{#if vehicle.note}<span class="sd-muted sd-line">{vehicle.note}</span>{/if}</dd></div>{/if}
        {:else if noPlate}
          <div class="sd-wide"><dt>{t('Plate')}</dt><dd class="sd-noplate">{noPlate}{#if reads === false}<button class="vn-btn vn-btn--sm" onclick={turnOn}>{t('Turn on plate reading')}</button>{/if}</dd></div>
        {/if}
        {#if s?.person}<div><dt>{t('Known person')}</dt><dd>{s.person.name}</dd></div>{/if}
        <div><dt>{t('Kind')}</dt><dd class="sd-kind"><ClassIcon cls={detection.kind === 'violation' ? 'violation' : detection.cls || detection.event?.raw || detection.kind} />{kind}</dd></div>
        {#if s?.color}<div><dt>{t('Colour')}</dt><dd>{outfitLabel(s.kind, s.color, s.color2)}</dd></div>{/if}
      </dl>
      <dl class="sd-facts">
        <div><dt>{t('Camera')}</dt><dd>{camera}</dd></div>
        {#if cam?.device && cam.device.name !== camera}<div><dt>{t('Device')}</dt><dd>{cam.device.name}</dd></div>{/if}
        <div><dt>{detection.violation ? t('Time') : t('First seen')}</dt><dd class="sd-num">{fmt.format(detection.first)}</dd></div>
        {#if detection.live}<div><dt>{t('Last seen')}</dt><dd>{t('In view now')}</dd></div>
        {:else if detection.last}
          <div><dt>{t('Last seen')}</dt><dd class="sd-num">{fmt.format(detection.last)}</dd></div>
          <div><dt>{t('In view for')}</dt><dd>{formatDuration(Math.max(1, Math.round((detection.last - detection.first) / 1000)))}</dd></div>
        {/if}
        {#each s?.crossings ?? [] as c, i (i)}
          <div><dt>{t('Counting line')}</dt><dd>{[zoneName(c.line), dirLabel(c.dir)].filter(Boolean).join(' · ')}</dd></div>
        {/each}
        {#each breaks as v (v.id)}
          <div class="sd-wide"><dt>{t('Violation')}</dt><dd>
            <b class="sd-danger">{v.ruleName || ruleTypeLabel(v.ruleType)}</b>
            <span class="sd-muted sd-line">{[v.ruleName ? ruleTypeLabel(v.ruleType) : '', v.zone ? zoneName(v.zone) : '', violationDetail(v), violationStatusLabel(v.status)].filter(Boolean).join(' · ')}</span>
          </dd></div>
        {/each}
      </dl>
      </div>
    </div>
    {#if adding && plate}
      <form class="vn-card sd-add" onsubmit={(e) => { e.preventDefault(); void save(); }}>
        <b>{t('Add {plate} to the known vehicles', { plate: plate.display })}</b>
        <div class="sd-fields">
          <label><span>{t('Name')}</span><input class="vn-input" maxlength="60" bind:value={name} /></label>
          <label><span>{t('Group')}</span><input class="vn-input" maxlength="60" bind:value={group} /></label>
        </div>
        <p class="sd-muted">{t('Check the plate against the picture first: a wrong character would put another vehicle on the list.')}</p>
        {#if error}<div class="vn-banner vn-banner--danger" role="alert"><TriangleAlert /><div>{error}</div></div>{/if}
        <div class="sd-actions">
          <button type="button" class="vn-btn" onclick={() => (adding = false)}>{t('Cancel')}</button>
          <button type="submit" class="vn-btn vn-btn--primary" disabled={saving}>{t('Add vehicle')}</button>
        </div>
      </form>
    {/if}
    <p class="sd-muted sd-foot">{t('Found by the computer and may be wrong.')}</p>
  {/if}
  {#snippet footer()}
    {#if plate?.plate && !vehicle && !adding}<button class="vn-btn" onclick={() => (adding = true)}><CarFront size={15} />{t('Add to known vehicles')}</button>{/if}
    <span class="app-spacer"></span>
    {#if place > 0}
      <span class="sd-muted sd-num sd-place">{more ? t('{n} of {total}+', { n: place, total: count }) : t('{n} of {total}', { n: place, total: count })}</span>
      <button class="vn-btn vn-btn--icon" disabled={place <= 1} onclick={() => onstep(-1)} aria-label={t('Previous detection')} title={t('Previous detection (↑)')}><ChevronUp /></button>
      <button class="vn-btn vn-btn--icon" disabled={place >= count && !more} onclick={() => onstep(1)} aria-label={t('Next detection')} title={t('Next detection (↓)')}><ChevronDown /></button>
    {/if}
    <button class="vn-btn vn-btn--primary" onclick={() => detection && (quick = asEvent(detection))}><Video size={15} />{t('Watch the recording')}</button>
  {/snippet}
</Dialog>
<EventQuickView event={quick} onclose={() => (quick = null)} />

<style>
  .sd { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: var(--space-4); align-items: start; }
  .sd-pics { min-height: 230px; display: flex; flex-direction: column; gap: var(--space-3); min-width: 0; }
  .sd-pic { display: grid; place-items: center; border-radius: var(--radius-md); overflow: hidden; background: var(--bg-200); color: var(--ink-muted); }
  .sd-pic--crop { height: 230px; grid-template: 100% / 100%; }
  .sd-pic--crop img { width: 100%; height: 100%; object-fit: contain; }
  .sd-box { position: absolute; box-sizing: border-box; border: 2px solid #facc15; border-radius: 3px; box-shadow: 0 0 0 1px rgb(0 0 0 / .5); pointer-events: none; }
  .sd-kind { display: flex; align-items: center; gap: 6px; --ci: 20px; }
  .sd-pic--scene { position: relative; aspect-ratio: 16 / 9; }
  .sd-pic--scene > img { display: block; width: 100%; height: 100%; }
  .sd-pics p { margin: 0; }
  figure { margin: 0; }
  figcaption, .sd-muted { font-size: 12px; line-height: 17px; color: var(--ink-muted); }
  figcaption { margin-top: 4px; }
  .sd-info { display: flex; flex-direction: column; gap: var(--space-3); min-width: 0; }
  .sd-facts { margin: 0; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--space-3) var(--space-4); }
  .sd-wide { grid-column: 1 / -1; }
  dt { font-size: 12px; line-height: 18px; color: var(--ink-muted); }
  dd { margin: 0; font-size: 14px; line-height: 20px; overflow-wrap: anywhere; }
  .sd-noplate { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .sd-place { align-self: center; }
  .sd-num { font-variant-numeric: tabular-nums; }
  .sd-plate { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-2) var(--space-3); }
  .sd-plate img { max-width: 130px; max-height: 60px; border-radius: 4px; }
  .sd-plate b { font-size: 22px; line-height: 28px; }
  .sd-line { display: block; }
  .sd-danger { color: var(--danger); font-weight: 600; }
  .sd-add { margin-top: var(--space-4); gap: var(--space-3); }
  .sd-add p, .sd-foot { margin: 0; }
  .sd-foot { margin-top: var(--space-3); }
  .sd-fields { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-3); }
  .sd-fields label { display: flex; flex-direction: column; gap: 4px; font-size: 13px; }
  .sd-actions { display: flex; justify-content: flex-end; gap: var(--space-2); }
</style>
