<script lang="ts">
  // A question an online AI is asked about one camera. Saving it says exactly
  // what is sent, where, and how often, before anything leaves the computer.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { aiErrorText } from '../lib/ai-text.ts';
  import { answerLabel, EVERY, everyLabel, kindName, newCheckId, perDay, presets, serviceHost, type Preset } from '../lib/ai-cloud.ts';
  import { schedulePreset, scheduleLabel, SCHEDULES, type SchedulePreset } from '../lib/ai-rules.ts';
  import { areasOf } from '../lib/zones.ts';
  import type { AICloudAnswer, AICloudCheck, AICloudService, Zone } from '../core/index.ts';
  import Dialog from './Dialog.svelte';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  interface Props {
    open: boolean;
    deviceId: string;
    channel: number;
    camera: string;
    services: AICloudService[];
    /** The camera's checks now. */
    checks: AICloudCheck[];
    zones: Zone[];
    /** The zones the core knows: trying needs one of them. */
    savedZones: Zone[];
    /** The one to change; none: a new one. */
    check: AICloudCheck | null;
    /** What a new one starts from. */
    preset?: Preset | null;
    onclose: () => void;
    /** Agreed: it is kept with the camera's settings. */
    ondone: (c: AICloudCheck) => void;
    onservice: () => void;
  }
  let { open, deviceId, channel, camera, services, checks, zones, savedZones, check, preset = null, onclose, ondone, onservice }: Props = $props();

  const blank = (): AICloudCheck => ({ id: newCheckId(checks), service: services[0]?.id ?? '', name: preset?.name ?? '', question: preset?.question ?? '', every: 60, zone: '', schedule: '', enabled: true });
  let c = $state<AICloudCheck>({ id: 'c1', service: '', name: '', question: '', every: 60, enabled: true });
  let trying = $state(false);
  let answer = $state<AICloudAnswer | null>(null);
  let error = $state('');
  let confirm = $state(false);

  $effect(() => {
    if (!open) return;
    c = check ? { zone: '', schedule: '', ...$state.snapshot(check) } : blank();
    trying = confirm = false;
    answer = null;
    error = '';
  });

  const service = $derived(services.find((s) => s.id === c.service));
  const areas = $derived(areasOf(zones));
  const list = $derived(presets(service?.kind));
  const sched = $derived(schedulePreset(c.schedule));
  const day = $derived(perDay(c));
  const objects = $derived(service?.kind === 'gvision');
  const zoneGone = $derived(!!c.zone && !areas.some((z) => z.id === c.zone));
  const unsaved = $derived(!!c.zone && !savedZones.some((z) => z.id === c.zone));
  const ready = $derived(!!service && c.name.trim().length > 0 && c.question.trim().length >= 3 && !zoneGone);
  const zoneName = (id: string) => {
    const i = areas.findIndex((z) => z.id === id);
    return areas[i]?.name || t('Zone {n}', { n: i + 1 });
  };
  const clean = (): AICloudCheck => {
    const s = $state.snapshot(c);
    return { ...s, name: s.name.trim(), question: s.question.trim(), zone: s.zone || undefined, schedule: s.schedule || undefined };
  };

  async function tryNow() {
    if (!app.core || !ready) return;
    trying = true;
    answer = null;
    error = '';
    try {
      answer = await app.core.aiCloudTry(deviceId, channel, clean(), true);
    } catch (e) {
      error = aiErrorText(e);
    } finally {
      trying = false;
    }
  }

  function done() {
    confirm = false;
    ondone(clean());
  }
  /** Another kind of service asks in another way. */
  function setService(id: string) {
    const old = presets(service?.kind);
    c.service = id;
    const i = old.findIndex((p) => p.question === c.question);
    const same = i >= 0 ? presets(services.find((s) => s.id === id)?.kind).find((p) => p.id === old[i]!.id) : undefined;
    if (i >= 0) {
      c.question = same?.question ?? '';
      if (c.name === old[i]!.name) c.name = same?.name ?? c.name;
    }
  }
</script>

<Dialog {open} title={check ? t('Change the question') : t('Ask an online AI about {name}', { name: camera })} {onclose}>
  <div class="ck">
    <div class="vn-field">
      <label for="ck-service">{t('Service')}</label>
      <select id="ck-service" class="vn-input" value={c.service} onchange={(e) => { if (e.currentTarget.value) setService(e.currentTarget.value); else onservice(); }}>{#each services as s (s.id)}<option value={s.id}>{s.name}{s.model ? ` · ${s.model}` : ''}</option>{/each}<option value="">{t('Add another service…')}</option></select>
    </div>
    <div class="ck-presets" role="group" aria-label={t('Start from')}>
      {#each list as p (p.id)}<button type="button" class="ck-pill" aria-pressed={c.question === p.question} onclick={() => { c.name = p.name; c.question = p.question; }}>{p.name}</button>{/each}
    </div>
    <div class="vn-field">
      <label for="ck-q">{objects ? t('Objects to look for') : t('Question')}</label>
      <textarea id="ck-q" class="vn-input ck-q" rows="2" maxlength="500" bind:value={c.question} placeholder={objects ? 'Dog, Cat' : t('Is someone holding or looking at a phone?')}></textarea>
      <span class="vn-field__help">{objects ? t('English names, separated by commas.') : t('Ask so that “yes” is what you want to hear about, and only about what one picture shows.')}</span>
    </div>
    <div class="ck-row">
      <div class="vn-field">
        <label for="ck-name">{t('Name of the event')}</label>
        <input id="ck-name" class="vn-input" maxlength="40" bind:value={c.name} placeholder={t('Using a phone')} />
      </div>
      <div class="vn-field">
        <label for="ck-every">{t('How often')}</label>
        <select id="ck-every" class="vn-input" bind:value={c.every}>
          {#each EVERY as s (s)}<option value={s}>{everyLabel(s)}</option>{/each}
          {#if !(EVERY as readonly number[]).includes(c.every)}<option value={c.every}>{everyLabel(c.every)}</option>{/if}
        </select>
      </div>
      <div class="vn-field">
        <label for="ck-when">{t('When')}</label>
        <select id="ck-when" class="vn-input" value={sched} onchange={(e) => { const v = e.currentTarget.value as SchedulePreset; if (v !== 'custom') c.schedule = SCHEDULES[v]; }}>
          {#each Object.keys(SCHEDULES) as p (p)}<option value={p}>{scheduleLabel(p as SchedulePreset)}</option>{/each}
          {#if sched === 'custom'}<option value="custom">{scheduleLabel('custom')}</option>{/if}
        </select>
      </div>
      <div class="vn-field">
        <label for="ck-zone">{t('What is sent')}</label>
        <select id="ck-zone" class="vn-input" bind:value={c.zone}>
          <option value="">{t('Whole picture')}</option>
          {#each areas as z (z.id)}<option value={z.id}>{t('Only {zone}', { zone: zoneName(z.id) })}</option>{/each}
          {#if zoneGone}<option value={c.zone}>{t('A zone that is gone')}</option>{/if}
        </select>
      </div>
    </div>
    <p class="app-ai-small">{t('About {n} pictures a day.', { n: day.toLocaleString() })}
      {#if service && day > service.dailyMax}<b>{t('{name} stops at {max} a day for all cameras together.', { name: service.name, max: service.dailyMax.toLocaleString() })}</b>{/if}</p>
    {#if zoneGone}<div class="vn-banner vn-banner--warn" role="note"><TriangleAlert /><div>{t('The zone of this check is gone. Nothing is sent.')}</div></div>{/if}
    <div class="ck-try">
      <button type="button" class="vn-btn vn-btn--soft" disabled={!ready || trying || unsaved} onclick={() => void tryNow()}>{#if trying}<LoaderCircle class="app-spin" />{t('Asking…')}{:else}{t('Send one picture and try')}{/if}</button>
      {#if unsaved}<span class="app-ai-small">{t('Save the camera’s settings first to try with a new zone.')}</span>{/if}
      {#if answer}<span class="ck-answer" role="status"><b>{answerLabel(answer.answer)}</b>{answer.reason ? ` · ${answer.reason}` : ''} <span class="app-ai-muted">({(answer.ms / 1000).toFixed(1)} s)</span></span>{/if}
    </div>
    {#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
  </div>
  {#snippet footer()}
    <button class="vn-btn vn-btn--ghost" onclick={onclose}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" disabled={!ready} onclick={() => (confirm = true)}>{t('Continue')}</button>
  {/snippet}
</Dialog>

<Dialog open={open && confirm} size="sm" title={t('Send pictures of {name}?', { name: camera })} onclose={() => (confirm = false)}>
  {#if service}
    <ul class="ck-sum">
      <li>{c.zone ? t('Sent: only {zone}, as a still picture.', { zone: zoneName(c.zone) }) : t('Sent: the whole picture of this camera, as a still picture.')}</li>
      <li>{t('To: {name} ({host}).', { name: service.name === kindName(service.kind) ? service.name : `${service.name}, ${kindName(service.kind)}`, host: serviceHost(service) })}</li>
      <li>{everyLabel(c.every)} · {scheduleLabel(sched)} · {t('at most {n} a day.', { n: Math.min(day, service.dailyMax).toLocaleString() })}</li>
    </ul>
    <div class="vn-banner vn-banner--warn" role="note"><TriangleAlert /><div>{t('People on camera can be seen there, and the service can charge for each picture. The answers can be wrong: do not rely on them for safety. Tell the people who are filmed where the law asks for it.')}</div></div>
    <p class="app-ai-small">{t('Pictures are sent once you save the camera’s AI settings.')}</p>
  {/if}
  {#snippet footer()}
    <button class="vn-btn vn-btn--ghost" onclick={() => (confirm = false)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" onclick={done}>{t('Agree')}</button>
  {/snippet}
</Dialog>

<style>
  .ck { display: flex; flex-direction: column; gap: var(--space-4); }
  .ck-presets { display: flex; flex-wrap: wrap; gap: var(--space-2); }
  .ck-pill { height: 32px; padding: 0 var(--space-3); border: 1px solid var(--line-200); border-radius: var(--radius-full); background: none; color: var(--ink); font: inherit; font-size: 13px; cursor: pointer; }
  .ck-pill:hover { background: var(--bg-200); }
  .ck-pill[aria-pressed='true'] { border-color: var(--brand); background: var(--brand-soft); color: var(--brand); }
  .ck-q { height: auto; padding-block: var(--space-2); resize: vertical; line-height: 20px; }
  .ck-row { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--space-3); }
  .ck-try { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); }
  .ck-answer { font-size: 14px; }
  .ck-sum { margin: 0; padding-left: 18px; display: flex; flex-direction: column; gap: var(--space-2); font-size: 14px; }
</style>
