<script lang="ts">
  // A model of the user's own, from one .onnx file: what the file says is
  // filled in, the rest is asked for, and it is tried on a picture first. A
  // wrong kind of model runs without an error and finds nothing, or nonsense:
  // only the picture shows it.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { aiErrorText } from '../lib/ai-text.ts';
  import { formatBytes } from '../lib/ai.ts';
  import { classLabel } from '../lib/event-labels.ts';
  import { parseLabels } from '../lib/labels-file.ts';
  import type { AIDetector, AIDraft, AIDraftTry, AIModelFormat, AIOwnModel } from '../core/index.ts';
  import AIAccept from './AIAccept.svelte';
  import BackHead from './BackHead.svelte';
  import Camera from '@lucide/svelte/icons/camera';
  import FileBox from '@lucide/svelte/icons/file-box';
  import FileText from '@lucide/svelte/icons/file-text';
  import ImagePlus from '@lucide/svelte/icons/image-plus';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';

  interface Props {
    draft: AIDraft;
    busy: boolean;
    onback: () => void;
    onadded: (d: AIDetector) => void;
  }
  let { draft, busy = $bindable(), onback, onadded }: Props = $props();

  const FORMATS: Record<AIModelFormat, string> = { yolov8: 'YOLOv8, YOLO11', yolov5: 'YOLOv5', yolox: 'YOLOX' };

  // svelte-ignore state_referenced_locally
  const d = draft;
  let name = $state(d.name ?? '');
  let format = $state<AIModelFormat>(d.formats[0]!);
  let width = $state(d.width ?? 640);
  let height = $state(d.height ?? 640);
  let text = $state((d.labels ?? []).join('\n'));
  let detect = $state<string[]>([...(d.labels ?? [])]);
  let editing = $state(!d.labels?.length);
  let color = $state<'' | 'rgb' | 'bgr'>('');
  let scale = $state<'' | '1' | '255'>('');
  let letterbox = $state<'' | 'center' | 'topleft'>('');
  let threshold = $state(0.35);
  let accept = $state(false);
  let error = $state('');

  const labels = $derived(parseLabels(text));
  const count = $derived(d.counts[format] || 0);
  const countBad = $derived(labels.length > 0 && count > 0 && labels.length !== count);
  const sizeBad = $derived([width, height].some((n) => !(Number.isInteger(n) && n >= 32 && n <= 1280 && n % 32 === 0)));
  const chosen = $derived(detect.filter((x) => labels.includes(x)));
  const usable = $derived(labels.length > 0 && !countBad && !sizeBad && (editing || chosen.length > 0));
  const yolox = $derived(format === 'yolox');

  const model = $derived<AIOwnModel>({
    draft: d.id, name: name.trim(), format, width, height, labels, threshold,
    ...(!editing && chosen.length < labels.length ? { detect: chosen } : {}),
    ...(color ? { color } : {}), ...(letterbox ? { letterbox } : {}), ...(scale ? { scale: Number(scale) } : {}),
  });

  function doneEditing() {
    detect = [...new Set(labels)];
    editing = false;
  }
  function toggle(l: string) {
    detect = detect.includes(l) ? detect.filter((x) => x !== l) : [...detect, l];
  }
  async function labelsFile(e: Event & { currentTarget: HTMLInputElement }) {
    const f = e.currentTarget.files?.[0];
    e.currentTarget.value = '';
    if (!f || f.size > 1_000_000) return;
    text = parseLabels(await f.text()).join('\n');
  }

  // ---- the trial ----
  const cameras = $derived(app.devices.flatMap((x) => x.channels.map((c) => ({ key: `${x.id}/${c.index}`, id: x.id, ch: c.index, name: x.channels.length > 1 ? `${x.name} · ${c.name}` : x.name }))));
  let camera = $state('');
  let tried = $state.raw<AIDraftTry | null>(null);
  let triedWith = $state('');
  let trying = $state(false);
  /** What changes the result; the confidence only filters it. */
  const setup = $derived(JSON.stringify({ ...model, name: '', threshold: 0 }));
  const stale = $derived(!!tried && triedWith !== setup);
  const seen = $derived((tried?.seen ?? []).filter((s) => s.score >= threshold));
  /** Where a name goes: under the box when another one is already there. */
  function labelAt(i: number): string {
    const b = seen[i]!.box;
    const taken = seen.slice(0, i).some((s) => Math.abs(s.box[1] - b[1]) < 0.05 && Math.abs(s.box[0] - b[0]) < 0.2);
    if (taken) return b[3] > 0.93 ? 'own-in-end' : 'own-under';
    return b[1] < 0.06 ? 'own-in' : '';
  }
  const picture = $derived(tried ? `data:image/jpeg;base64,${tried.picture}` : '');
  $effect(() => {
    if (!camera && cameras.length) camera = cameras[0]!.key;
  });

  async function run(from: { picture: string } | 'camera') {
    if (!app.core || busy || !usable) return;
    const cam = cameras.find((c) => c.key === camera);
    if (from === 'camera' && !cam) return;
    busy = trying = true;
    error = '';
    const as = setup;
    try {
      tried = await app.core.aiDraftTry({ model, ...(from === 'camera' ? { deviceId: cam!.id, channel: cam!.ch } : { picture: from.picture }) });
      triedWith = as;
    } catch (e) {
      error = aiErrorText(e);
    } finally {
      busy = trying = false;
    }
  }
  async function pictureFile(e: Event & { currentTarget: HTMLInputElement }) {
    const f = e.currentTarget.files?.[0];
    e.currentTarget.value = '';
    if (!f) return;
    if (f.size > 10_000_000) {
      error = t('This picture is larger than 10 MB. Choose a smaller one.');
      return;
    }
    const url = await new Promise<string>((ok, no) => {
      const r = new FileReader();
      r.onload = () => ok(String(r.result));
      r.onerror = () => no(r.error);
      r.readAsDataURL(f);
    }).catch(() => '');
    if (url) await run({ picture: url.slice(url.indexOf(',') + 1) });
  }

  async function add() {
    if (!app.core || busy) return;
    busy = true;
    error = '';
    try {
      onadded(await app.core.aiDraftAdd(model, accept));
    } catch (e) {
      error = aiErrorText(e);
    } finally {
      busy = false;
    }
  }
</script>

<BackHead title={t('Model details')} back={t('Choose another file')} disabled={busy} {onback} />
<section class="vn-card own-card">
<div class="own-file"><FileBox /><div><b>{d.file}</b><span>{formatBytes(d.bytes)}{#if d.labels?.length}{' · '}{t('{count, plural, one {# class name} other {# class names}} read from the file', { count: d.labels.length })}{/if}</span></div></div>

<div class="own-row">
  <div class="vn-field">
    <label for="own-name">{t('Name')}</label>
    <input id="own-name" class="vn-input" bind:value={name} maxlength="64" placeholder={t('For example: Safety helmets')} disabled={busy} />
  </div>
  <div class="vn-field">
    <label for="own-format">{t('Kind of model')}</label>
    <select id="own-format" class="vn-input" bind:value={format} disabled={busy || d.formats.length < 2}>
      {#each d.formats as f (f)}<option value={f}>{FORMATS[f]}</option>{/each}
    </select>
  </div>
  {#if !d.fixed}
    <div class="vn-field" class:vn-field--error={sizeBad}>
      <label for="own-w">{t('Picture size (width × height)')}</label>
      <div class="own-size"><input id="own-w" class="vn-input" type="number" step="32" min="32" max="1280" bind:value={width} disabled={busy} /><span>×</span><input class="vn-input" type="number" step="32" min="32" max="1280" aria-label={t('Height')} bind:value={height} disabled={busy} /></div>
      {#if sizeBad}<span class="vn-field__help">{t('The picture size must be 32 to 1280 and divisible by 32.')}</span>{/if}
    </div>
  {/if}
</div>
</section>

<section class="vn-card own-card">
{#if editing}
  <div class="vn-field" class:vn-field--error={countBad}>
    <div class="own-head"><label for="own-labels">{t('Class names, one per line, in the order used for training')}</label>
      <label class="vn-btn vn-btn--ghost own-pick"><FileText />{t('Read from a .txt or .yaml file')}<input type="file" accept=".txt,.names,.yaml,.yml" disabled={busy} onchange={(e) => void labelsFile(e)} /></label></div>
    <textarea id="own-labels" class="vn-input own-labels" rows="6" bind:value={text} spellcheck="false" disabled={busy} placeholder={'helmet\nno helmet'}></textarea>
    <span class="vn-field__help">{countBad ? t('This model has {count} classes, and {n} names are given.', { count, n: labels.length }) : count ? t('This model has {count} classes.', { count }) : t('The file does not say which classes the model has.')}</span>
  </div>
  <div><button type="button" class="vn-btn vn-btn--soft" disabled={busy || !labels.length || countBad} onclick={doneEditing}>{t('Use these names')}</button></div>
{:else}
  <div class="vn-field">
    <div class="own-head"><span class="own-label" id="own-detect">{t('What to detect ({n} of {count})', { n: chosen.length, count: new Set(labels).size })}</span>
      <span class="own-links">
        <button type="button" class="vn-btn vn-btn--ghost" disabled={busy} onclick={() => (detect = [...new Set(labels)])}>{t('All')}</button>
        <button type="button" class="vn-btn vn-btn--ghost" disabled={busy} onclick={() => (detect = [])}>{t('Clear selection')}</button>
        <button type="button" class="vn-btn vn-btn--ghost" disabled={busy} onclick={() => (editing = true)}>{t('Change the names')}</button>
      </span></div>
    <div class="own-chips" role="group" aria-labelledby="own-detect">
      {#each new Set(labels) as l (l)}<button type="button" class="own-chip" aria-pressed={detect.includes(l)} disabled={busy} onclick={() => toggle(l)}>{l}</button>{/each}
    </div>
    {#if !chosen.length}<span class="own-bad">{t('Choose at least one thing to detect.')}</span>{/if}
  </div>
{/if}

<details class="own-more">
  <summary>{t('Advanced')}</summary>
  <p class="app-ai-small">{t('Change these only when the model was exported in an unusual way.')}</p>
  <div class="own-row">
    <div class="vn-field"><label for="own-color">{t('Colour order')}</label>
      <select id="own-color" class="vn-input" bind:value={color} disabled={busy}><option value="">{t('Usual for this kind ({value})', { value: yolox ? 'BGR' : 'RGB' })}</option><option value="rgb">RGB</option><option value="bgr">BGR</option></select></div>
    <div class="vn-field"><label for="own-scale">{t('Pixel values')}</label>
      <select id="own-scale" class="vn-input" bind:value={scale} disabled={busy}><option value="">{t('Usual for this kind ({value})', { value: yolox ? '0–255' : '0–1' })}</option><option value="255">0–1</option><option value="1">0–255</option></select></div>
    <div class="vn-field"><label for="own-fit">{t('Picture placed')}</label>
      <select id="own-fit" class="vn-input" bind:value={letterbox} disabled={busy}><option value="">{t('Usual for this kind ({value})', { value: yolox ? t('top left') : t('centre') })}</option><option value="center">{t('In the centre')}</option><option value="topleft">{t('At the top left')}</option></select></div>
  </div>
</details>
</section>

<section class="vn-card own-try" aria-label={t('Try it on a picture')}>
  <h3>{t('Try it on a picture')}</h3>
  <div class="own-from">
    {#if cameras.length}
      <select class="vn-input" aria-label={t('Camera')} bind:value={camera} disabled={busy}>{#each cameras as c (c.key)}<option value={c.key}>{c.name}</option>{/each}</select>
      <button type="button" class="vn-btn vn-btn--secondary" disabled={busy || !usable} onclick={() => void run('camera')}><Camera />{t('Try on this camera')}</button>
    {/if}
    <label class="vn-btn vn-btn--secondary own-pick" class:own-pick--off={busy || !usable}><ImagePlus />{t('Choose a picture')}<input type="file" accept="image/jpeg,image/png" disabled={busy || !usable} onchange={(e) => void pictureFile(e)} /></label>
    {#if trying}<span class="app-inline" role="status"><LoaderCircle class="app-spin" />{t('Trying the model…')}</span>{/if}
  </div>
  {#if tried}
    <div class="own-pic" class:own-pic--old={stale}>
      <img src={picture} alt={t('The picture the model was tried on')} />
      {#if !stale}
        {#each seen as s, i (i)}
          <span class="own-box" style:left="{s.box[0] * 100}%" style:top="{s.box[1] * 100}%" style:width="{(s.box[2] - s.box[0]) * 100}%" style:height="{(s.box[3] - s.box[1]) * 100}%"><b class={labelAt(i)}>{classLabel(s.class)} {Math.round(s.score * 100)}%</b></span>
        {/each}
      {/if}
    </div>
    {#if stale}
      <div class="own-from"><span>{t('The settings changed since this trial.')}</span><button type="button" class="vn-btn vn-btn--soft" disabled={busy || !usable} onclick={() => void run({ picture: tried!.picture })}><RefreshCw />{t('Try again on this picture')}</button></div>
    {:else}
      <div class="own-conf"><label for="own-conf">{t('Lowest confidence')}</label><input id="own-conf" type="range" min="0.05" max="0.95" step="0.05" bind:value={threshold} disabled={busy} /><output for="own-conf">{Math.round(threshold * 100)}%</output></div>
      <p class="app-ai-small" role="status">
        {#if seen.length}{t('{count, plural, one {# object found} other {# objects found}} in {ms} ms. If the boxes do not fit the objects, choose another kind of model and try again.', { count: seen.length, ms: Math.round(tried.ms) })}
        {:else if tried.seen.length}{t('Nothing at this confidence. Lower it to see weaker finds.')}
        {:else}{t('Nothing found. If something it knows is in the picture, choose another kind of model, or look at Advanced, and try again.')}{/if}
      </p>
    {/if}
  {:else}
    <p class="app-ai-small">{t('A model with the wrong kind chosen still runs, but finds nothing or draws boxes in the wrong places. The picture shows it at once. It stays on this computer.')}</p>
  {/if}
</section>

<AIAccept bind:checked={accept} disabled={busy} />
{#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
<div class="own-end">
  {#if !tried || stale}<span class="app-ai-small">{t('Not tried on a picture yet.')}</span>{/if}
  <button type="button" class="vn-btn {tried && !stale ? 'vn-btn--primary' : ''}" disabled={busy || !accept || !usable || !name.trim()} onclick={() => void add()}>
    {#if busy && !trying}<LoaderCircle class="app-spin" />{t('Checking…')}{:else if tried && !stale}{t('Add this model')}{:else}{t('Add without trying')}{/if}
  </button>
</div>

<style>
  .own-card, .own-try { padding: var(--space-4); }
  .own-file { display: flex; align-items: center; gap: var(--space-3); padding-bottom: var(--space-4); border-bottom: 1px solid var(--line-100); }
  .own-file > :global(svg) { flex: none; width: 24px; height: 24px; color: var(--brand); }
  .own-file b { display: block; font-size: 15px; font-weight: 600; overflow-wrap: anywhere; }
  .own-file span { font-size: 13px; color: var(--ink-muted); }
  .own-row { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(0, 1fr); gap: var(--space-3); }
  .own-size { display: grid; grid-template-columns: 1fr auto 1fr; align-items: center; gap: var(--space-2); }
  .own-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 var(--space-3); }
  .own-label { font-size: 14px; font-weight: 500; }
  .own-links { display: inline-flex; flex-wrap: wrap; margin-right: calc(-1 * var(--space-4)); }
  .own-labels { height: auto; min-height: 132px; padding: var(--space-2) var(--space-3); line-height: 20px; resize: vertical; }
  .own-pick { position: relative; cursor: pointer; }
  .own-pick:focus-within { outline: 2px solid var(--focus); outline-offset: 2px; }
  .own-pick--off { opacity: .5; cursor: default; }
  .own-pick input { position: absolute; width: 1px; height: 1px; opacity: 0; pointer-events: none; }
  .own-chips { display: flex; flex-wrap: wrap; gap: var(--space-2); max-height: 168px; overflow-y: auto; }
  .own-chip { padding: 5px 12px; border: 1px solid var(--line-200); border-radius: var(--radius-full); background: none; color: var(--ink-muted); font: inherit; font-size: 13px; line-height: 18px; cursor: pointer; }
  .own-chip:hover { background: var(--bg-200); }
  .own-chip:focus-visible { outline: 2px solid var(--focus); outline-offset: -2px; }
  .own-chip[aria-pressed='true'] { border-color: var(--brand); background: var(--brand-soft); color: var(--ink); }
  .own-bad { font-size: 13px; color: var(--danger); }
  .own-more summary { width: fit-content; font-size: 14px; font-weight: 500; cursor: pointer; }
  .own-more p { margin: var(--space-2) 0; }
  .own-try { gap: var(--space-3); }
  .own-try h3 { margin: 0; font-size: 15px; font-weight: 600; }
  .own-try p { margin: 0; }
  .own-from { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); font-size: 14px; }
  .own-from select { width: auto; flex: 1 1 200px; height: var(--control-md); }
  .own-pic { position: relative; align-self: center; max-width: 100%; overflow: hidden; border-radius: var(--radius-sm); background: var(--bg-200); }
  .own-pic img { display: block; max-width: 100%; max-height: 420px; }
  .own-pic--old { opacity: .5; }
  .own-box { position: absolute; box-sizing: border-box; border: 2px solid #2ff3e6; border-radius: 3px; }
  .own-box b { position: absolute; left: -2px; bottom: 100%; padding: 1px 6px; border-radius: 3px 3px 0 0; background: #2ff3e6; color: #04201e; font-size: 12px; font-weight: 600; line-height: 16px; white-space: nowrap; }
  .own-box b.own-in { bottom: auto; top: 0; }
  .own-box b.own-under { bottom: auto; top: 100%; border-radius: 0 0 3px 3px; }
  .own-box b.own-in-end { bottom: 0; }
  .own-conf { display: flex; align-items: center; gap: var(--space-3); font-size: 14px; }
  .own-conf input { flex: 1; min-width: 0; accent-color: var(--brand); }
  .own-conf output { width: 4ch; text-align: right; font-variant-numeric: tabular-nums; }
  .own-end { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--space-2) var(--space-4); }
  @media (max-width: 720px) { .own-row { grid-auto-flow: row; } }
</style>
