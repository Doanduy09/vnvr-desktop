<script lang="ts">
  // VNVR AI settings of one camera, in tabs: what it detects (people and
  // vehicles until the user adds more), zones and counting lines, and rules. Opened from the AI
  // page rows and the camera's right panel.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { errorText } from '../lib/errors.ts';
  import { linesOf } from '../lib/zones.ts';
  import { cooldownLabel, sensitivityLabel } from '../lib/alert-text.ts';
  import type { AIChannelConfig, AISensitivity } from '../core/index.ts';
  import Dialog from './Dialog.svelte';
  import ZoneEditor from './ZoneEditor.svelte';
  import AIRulesEditor from './AIRulesEditor.svelte';
  import AIDetections from './AIDetections.svelte';
  import AIDetectPicker from './AIDetectPicker.svelte';
  import AICheckDialog from './AICheckDialog.svelte';
  import AIAddModelDialog, { type AddFrom } from './AIAddModelDialog.svelte';
  import { classesOf, MAX_MODELS, pruneModels } from '../lib/ai-models.ts';
  import { addThing, kindsOf, withModels, type Chosen, type Thing } from '../lib/ai-detect.ts';
  import type { Preset } from '../lib/ai-cloud.ts';
  import type { AICloud, AICloudCheck, AICloudCheckState, AIDetector } from '../core/index.ts';
  import { pruneRules, ruleProblems } from '../lib/ai-rules.ts';
  import type { AIRule, AIRuleType } from '../core/index.ts';
  import type { AISetupPart } from '../lib/ai-cams.svelte.ts';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import ScanSearch from '@lucide/svelte/icons/scan-search';
  import BellRing from '@lucide/svelte/icons/bell-ring';
  import Workflow from '@lucide/svelte/icons/workflow';
  import Spline from '@lucide/svelte/icons/spline';

  interface Props {
    open: boolean;
    deviceId: string;
    channel: number;
    /** What to open on; `plates` goes on to the question before plates are read. */
    start?: AISetupPart;
    onclose: () => void;
    /** After a save (the AI page refreshes its rows). */
    onsaved?: () => void;
  }
  let { open, deviceId, channel, start = 'detect', onclose, onsaved }: Props = $props();

  const SENS: AISensitivity[] = ['low', 'medium', 'high'];
  const COOLDOWNS = [0, 10, 30, 60, 300];

  let enabled = $state(false);
  let cfg = $state<AIChannelConfig>({ kinds: [], sensitivity: 'medium', zones: [], cooldownSec: 0 });
  let classes = $state<string[]>([]);
  let detectors = $state<AIDetector[]>([]);
  let active = $state('builtin');
  let model = $state<string>();
  /** Models dropped because their zones were removed, until the next save. */
  let droppedModels = $state(0);
  let picture = $state('');
  let taking = $state(false);
  let loaded = $state(false);
  let busy = $state(false);
  let error = $state('');
  /** Counting lines when the dialog opened: adding the first one asks first (10 fps). */
  let savedLines = $state(0);
  /** Rule types (ai.rules.types) and the rules as saved (turning a running one off asks first). */
  let ruleTypes = $state<AIRuleType[]>([]);
  let savedRules = $state<AIRule[]>([]);
  /** Rules dropped because their zone was removed, until the next save. */
  let droppedRules = $state(0);
  let confirmCount = $state(false);
  /** Adding a model or an AI provider from here. */
  let adding = $state<{ from: AddFrom; model?: string } | null>(null);
  let picking = $state(false);
  let tab = $state<'detect' | 'zones' | 'rules'>('detect');
  /** The thing a library model is installed for. */
  let wanted = '';
  /** AI providers: null with a core that does not have it. */
  let cloud = $state<AICloud | null>(null);
  let checks = $state<AICloudCheck[]>([]);
  let asking = $state<{ check: AICloudCheck | null; preset: Preset | null } | null>(null);
  /** The question to go on with once a service was added. */
  let pending: { preset: Preset | null } | null = null;
  /** Scenarios with this camera. */
  let used = $state.raw<{ name: string; on: boolean }[]>([]);
  let savedZones = $state<AIChannelConfig['zones']>([]);
  /** Turning plate reading on asks first: it costs much more CPU. */
  let confirmPlates = $state(false);

  const device = $derived(app.devices.find((d) => d.id === deviceId));
  const name = $derived(device?.channels.find((c) => c.index === channel)?.name || t('Channel {n}', { n: channel }));
  const chosen = $derived<Chosen>({ models: cfg.models ?? [], kinds: cfg.kinds });
  const savedChecks = $derived((cloud?.checks ?? []).filter((c) => c.deviceId === deviceId && c.channel === channel));
  const bare = (c: AICloudCheck | AICloudCheckState): AICloudCheck => ({ id: c.id, service: c.service, name: c.name, question: c.question, every: c.every, zone: c.zone, schedule: c.schedule, enabled: c.enabled });

  $effect(() => {
    if (!open || !app.core) return;
    const core = app.core;
    let gone = false;
    loaded = false;
    error = '';
    picture = '';
    taking = true;
    adding = null;
    asking = null;
    picking = false;
    pending = null;
    tab = start === 'plates' ? 'detect' : start;
    confirmPlates = false;
    cloud = null;
    checks = [];
    core.getAISettings(deviceId, channel).then(
      (s) => {
        if (gone) return;
        enabled = s.enabled;
        cfg = structuredClone(s.config ?? { kinds: [], sensitivity: 'medium', zones: [], cooldownSec: 0 });
        savedLines = linesOf(cfg.zones).length;
        savedZones = structuredClone(s.config?.zones ?? []);
        cfg.rules ??= [];
        cfg.models ??= [];
        droppedModels = 0;
        model = s.model;
        savedRules = $state.snapshot(cfg.rules);
        droppedRules = 0;
        classes = s.classes ?? [];
        loaded = true;
        if (start === 'plates' && !cfg.plates) confirmPlates = true;
      },
      (e) => { if (!gone) error = errorText(e); },
    );
    core.snapshot(deviceId, channel).then(
      (s) => { if (!gone) { picture = `data:${s.mime};base64,${s.data}`; taking = false; } },
      () => { if (!gone) taking = false; },
    );
    core.aiDetectors().then((r) => { if (!gone) { detectors = r.detectors ?? []; active = r.active; } }, () => {});
    // Answers go on arriving while the window is open; the questions are read once.
    let first = true;
    const read = () => core.aiCloud().then((c) => {
      if (gone) return;
      cloud = c;
      if (first) checks = c.checks.filter((x) => x.deviceId === deviceId && x.channel === channel).map(bare);
      first = false;
    }, () => {});
    void read();
    const timer = setInterval(() => void read(), 10_000);
    used = [];
    core.flows().then((r) => { if (!gone) used = r.flows.filter((f) => f.nodes.some((n) => n.type === 'start' && n.cfg.cams?.some((c) => c.device === deviceId && c.channel === channel))).map(({ name, on }) => ({ name, on })); }, () => {});
    core.aiRuleTypes().then((x) => { if (!gone) ruleTypes = x; }, () => {});
    return () => { gone = true; clearInterval(timer); };
  });

  /** Counting needs AI at 10 frames a second on this camera instead of 5: say so before the first line is saved. */
  function askSave() {
    if (enabled && savedLines === 0 && linesOf(cfg.zones).length > 0) confirmCount = true;
    else void save();
  }

  async function save() {
    confirmCount = false;
    if (!app.core) return;
    busy = true;
    error = '';
    try {
      // Turned off with a half-made rule, which nobody sees any more: only turn it off.
      await app.core.patchAISettings({ deviceId, channel, enabled, ...(badRules ? {} : $state.snapshot(cfg)) });
      // After the zones: a question may be about a new one. Sending pictures was agreed to in the question's own window.
      const now = $state.snapshot(checks);
      if (cloud && JSON.stringify(now) !== JSON.stringify($state.snapshot(savedChecks).map(bare))) cloud = await app.core.aiCloudChecks(deviceId, channel, now, now.length > 0);
      onsaved?.();
      onclose();
    } catch (e) {
      error = errorText(e);
    } finally {
      busy = false;
    }
  }

  const badRules = $derived((cfg.rules ?? []).some((r) => ruleProblems(r, ruleTypes, cfg.zones).length > 0));

  /** New zones from the editor; rules whose zone is gone go with it (the core does the same). */
  function setZones(z: typeof cfg.zones) {
    cfg.zones = z;
    const kept = pruneRules(cfg.rules ?? [], z);
    droppedRules += (cfg.rules?.length ?? 0) - kept.length;
    cfg.rules = kept;
    const models = pruneModels(cfg.models ?? [], z);
    droppedModels += (cfg.models?.length ?? 0) - models.length;
    if (models.length !== (cfg.models?.length ?? 0)) set(withModels(chosen, models, active, detectors));
    else cfg.models = models;
  }

  function set(c: Chosen) {
    cfg.models = c.models;
    cfg.kinds = c.kinds;
    if (detectors.length) classes = classesOf(c.models, active, detectors);
  }

  /** A model that is on this computer finds it, or one of the library once installed. */
  function addWanted(x: Thing) {
    if (!x.detector) {
      wanted = x.cls;
      adding = { from: 'market', model: x.market!.id };
      return;
    }
    set(addThing(chosen, x.cls, x.detector.id, active, cfg.zones, detectors));
    enabled = true;
    picking = false;
  }

  async function modelAdded(d: AIDetector) {
    adding = null;
    picking = false;
    const r = await app.core?.aiDetectors().catch(() => null);
    if (r) detectors = r.detectors ?? [];
    const only = wanted && d.classes.includes(wanted) ? [wanted] : kindsOf(d);
    wanted = '';
    let c = chosen;
    for (const k of only) c = addThing(c, k, d.id, active, cfg.zones, detectors);
    set(c);
    enabled = true;
  }

  /** Ask an AI provider; without an account anywhere, add one first. */
  function ask(preset: Preset | null) {
    if (cloud?.services.length) asking = { check: null, preset };
    else {
      pending = { preset };
      adding = { from: 'service' };
    }
  }
  function closeAdding() {
    adding = null;
    wanted = '';
    if (pending && cloud?.services.length) asking = { check: null, preset: pending.preset };
    pending = null;
  }
  function putCheck(c: AICloudCheck) {
    checks = checks.some((x) => x.id === c.id) ? checks.map((x) => (x.id === c.id ? c : x)) : [...checks, c];
    asking = null;
    picking = false;
  }

  const TABS = $derived([
    { id: 'detect' as const, label: t('What to detect'), icon: ScanSearch, n: 0 },
    { id: 'zones' as const, label: t('Zones and counting lines'), icon: Spline, n: cfg.zones.length },
    ...(ruleTypes.length ? [{ id: 'rules' as const, label: t('Rules'), icon: BellRing, n: cfg.rules?.length ?? 0 }] : []),
  ]);
  function onKey(e: KeyboardEvent) {
    const step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
    if (!step) return;
    e.preventDefault();
    tab = TABS[(TABS.findIndex((x) => x.id === tab) + step + TABS.length) % TABS.length]!.id;
    requestAnimationFrame(() => document.getElementById(`aich-${tab}`)?.focus());
  }
</script>

{#snippet scenarios()}
      {#if used.length}
        <section class="app-aich__alert">
          <Workflow />
          <div>
            <b>{t('Scenarios that use this camera')}</b>
            <span>{used.map((x) => (x.on ? x.name : t('{name} (off)', { name: x.name }))).join(', ')}</span>
            <span>{enabled ? t('They start from what is detected here. Take a thing away and they no longer see it.') : t('With detection off, they start only from camera reports and timers.')}</span>
          </div>
        </section>
      {/if}
{/snippet}

<Dialog {open} size="lg" title={t('AI settings: {name}', { name })} {onclose}>
  {#snippet tabs()}
    {#if loaded}
      <label class="vn-switch app-aich__main">
        <span><b>{t('Detect with VNVR AI on this camera')}</b></span>
        <input type="checkbox" role="switch" bind:checked={enabled} /><span class="vn-switch__track"></span>
      </label>
    {/if}
    {#if loaded && enabled}
    <div class="vn-tabs app-aich__tabs" role="tablist" aria-label={t('AI settings: {name}', { name })}>
      {#each TABS as x (x.id)}<button type="button" role="tab" id="aich-{x.id}" aria-controls="aich-panel" aria-selected={tab === x.id} tabindex={tab === x.id ? 0 : -1} onclick={() => (tab = x.id)} onkeydown={onKey}><x.icon />{x.label}{#if x.n}<span class="vn-badge">{x.n}</span>{/if}</button>{/each}
    </div>
    {/if}
  {/snippet}
  {#if loaded && !enabled}
    <div class="app-aich">
      <p class="app-aich__note">{t('This camera is not analysed, and its questions are not sent to an AI provider. What you set up before is kept for when you turn this on again.')}</p>
      {@render scenarios()}
    </div>
  {:else if loaded}
    <div class="app-aich app-aich--page" id="aich-panel" role="tabpanel" aria-labelledby="aich-{tab}">
      {#if tab === 'detect'}
      <AIDetections {chosen} zones={cfg.zones} {detectors} {active} {model} plates={!!cfg.plates} {checks} {cloud} saved={savedChecks}
        onchange={set} onplates={() => (cfg.plates = false)} onchecks={(c) => (checks = c)} onedit={(c) => (asking = { check: c, preset: null })} onadd={() => (picking = true)} onzones={() => (tab = 'zones')} />

      <div class="app-aich__row">
        <div class="app-aich__set">
          <span class="app-aich__label" id="aich-sens">{t('Sensitivity')}</span>
          <div class="vn-seg" role="group" aria-labelledby="aich-sens">
            {#each SENS as s (s)}
              <button type="button" aria-pressed={cfg.sensitivity === s} onclick={() => (cfg.sensitivity = s)}>{sensitivityLabel(s)}</button>
            {/each}
          </div>
          <span class="app-aich__note">
            {cfg.sensitivity === 'low'
              ? t('Fewer false alarms; may miss people far away or in the dark.')
              : cfg.sensitivity === 'high'
                ? t('Catches more, also far away or in the dark; more false alarms.')
                : t('A balance for most cameras.')}
          </span>
        </div>
        <div class="app-aich__set">
          <label class="app-aich__label" for="aich-cool">{t('Wait between detections')}</label>
          <select id="aich-cool" class="vn-input" bind:value={cfg.cooldownSec}>
            {#each COOLDOWNS as s (s)}<option value={s}>{cooldownLabel(s)}</option>{/each}
          </select>
        </div>
      </div>

      <section class="app-aich__alert">
        <ScanSearch />
        <div>
          <b>{t('Look for small things')}</b>
          <span>{cfg.plates ? t('Already on: reading plates uses the sharp picture.') : t('Uses the camera’s sharp main stream, for a phone in a hand or something far away. Needs more CPU and network.')}</span>
        </div>
        <label class="vn-switch">
          <span>{t('Sharp picture')}</span>
          <input type="checkbox" role="switch" checked={!!cfg.detail || !!cfg.plates} disabled={!!cfg.plates} onchange={(e) => (cfg.detail = e.currentTarget.checked)} /><span class="vn-switch__track"></span>
        </label>
      </section>

      {@render scenarios()}
      <p class="app-aich__note">{t('Alerts are set on each kind of monitoring, under Vehicle management and People.')}</p>
      {:else if tab === 'zones'}
      <section class="app-aich__set">
        <ZoneEditor zones={cfg.zones} {picture} loading={taking} onchange={setZones} />
        {#if droppedModels}<div class="vn-banner vn-banner--warn" role="note"><TriangleAlert /><div>{t('{count, plural, one {# model was removed} other {# models were removed}} from this camera with the zone it worked in.', { count: droppedModels })}</div></div>{/if}
      </section>
      {:else}
        <AIRulesEditor rules={cfg.rules ?? []} zones={cfg.zones} types={ruleTypes} {classes} camera={name} saved={savedRules} onchange={(r) => (cfg.rules = r)} />
        {#if droppedRules}<div class="vn-banner vn-banner--warn" role="note"><TriangleAlert /><div>{t('{count, plural, one {# rule was removed} other {# rules were removed}} with the zone or line it used.', { count: droppedRules })}</div></div>{/if}
      {/if}
    </div>
  {:else if !error}
    <p>{t('Loading…')}</p>
  {/if}
  {#if error}<div class="vn-banner vn-banner--danger" role="alert"><TriangleAlert /><div>{error}</div></div>{/if}

  {#snippet footer()}
    <button class="vn-btn vn-btn--ghost" onclick={onclose}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" disabled={busy || !loaded || (enabled && badRules)} title={enabled && badRules ? t('A rule needs fixing first.') : undefined} onclick={askSave}>{t('Save')}</button>
  {/snippet}
</Dialog>

<AIDetectPicker open={open && picking} camera={name} {chosen} zones={cfg.zones} {detectors} {active} {model} plates={!!cfg.plates} asked={checks.length} online={!!cloud} full={(cfg.models?.length ?? 0) >= MAX_MODELS}
  onclose={() => (picking = false)} onthing={addWanted} onplates={() => { picking = false; confirmPlates = true; }} onask={ask} onown={() => (adding = { from: 'local' })} />
<AIAddModelDialog open={open && !!adding} from={adding?.from ?? 'market'} model={adding?.model} camera={name} onclose={closeAdding} onadded={(d) => void modelAdded(d)} onservice={(c) => (cloud = c)} />
{#if cloud}
  <AICheckDialog open={open && !!asking} {deviceId} {channel} camera={name} services={cloud.services} {checks} zones={cfg.zones} {savedZones} check={asking?.check ?? null} preset={asking?.preset ?? null} onclose={() => (asking = null)} ondone={putCheck} onservice={() => { pending = { preset: asking?.preset ?? null }; asking = null; adding = { from: 'service' }; }} />
{/if}

<Dialog open={confirmCount} title={t('Start counting on {name}?', { name })} onclose={() => (confirmCount = false)}>
  <div class="app-aich">
    <p>{t('Counting lines on this camera: {count}. People and vehicles crossing them are counted in or out, every hour. Counting starts when you save; earlier video is not counted.', { count: linesOf(cfg.zones).length })}</p>
    <div class="vn-banner vn-banner--warn" role="note"><TriangleAlert /><div>
      {t('To catch fast motorbikes, VNVR AI checks this camera 10 times a second instead of 5: about twice the processor or graphics work for this camera. With many counting cameras this computer may fall behind; the Monitoring page shows when it does.')}
    </div></div>
    <p class="app-aich__note">{t('The counts are kept for 400 days on this computer and are shown on the Monitoring page under Counting.')}</p>
  </div>
  {#snippet footer()}
    <button class="vn-btn vn-btn--ghost" onclick={() => (confirmCount = false)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" disabled={busy} onclick={() => void save()}>{t('Save and start counting')}</button>
  {/snippet}
</Dialog>

<Dialog open={confirmPlates} title={t('Read licence plates on {name}?', { name })} onclose={() => (confirmPlates = false)}>
  <div class="app-aich">
    <p>{t('VNVR AI will look for the plate of every car, motorbike, bus and truck on this camera, read it up to 8 times while the vehicle is in view, and keep the plate, a picture of it and of the vehicle for 30 days on this computer.')}</p>
    <div class="vn-banner vn-banner--warn" role="note"><TriangleAlert /><div>
      {t('This camera will be analysed on its main stream at up to 1920 pixels instead of the small sub stream. On the test computer each plate looked at took about {ms} ms on two processor cores, and on a busy street this camera needed about {x} times the work of detection alone. Turn it on for one or two cameras at the gate or the road, not every camera.', { ms: 40, x: 3 })}
    </div></div>
    <p class="app-aich__note">{t('A plate is only shown when it was read clearly; otherwise the result says it needs checking. Plates too small, at an angle or blurred are not read: the plate search then says this camera cannot read plates.')}</p>
  </div>
  {#snippet footer()}
    <button class="vn-btn vn-btn--ghost" onclick={() => (confirmPlates = false)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" onclick={() => { cfg.plates = true; enabled = true; confirmPlates = false; }}>{t('Read plates')}</button>
  {/snippet}
</Dialog>


<style>
  .app-aich { display: flex; flex-direction: column; gap: var(--space-4); }
  .app-aich--page { min-height: 440px; }
  .app-aich__tabs button { display: inline-flex; align-items: center; gap: var(--space-2); }
  .app-aich__tabs button :global(svg) { width: 17px; height: 17px; }
  .app-aich__main { justify-content: space-between; padding: var(--space-3) var(--space-5); }
  .app-aich__main b { font-weight: 500; }
  .app-aich__set { border: 0; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--space-2); }
  .app-aich__label { font-size: 14px; font-weight: 500; padding: 0; }
  .app-aich__set .vn-seg { align-self: flex-start; }
  .app-aich__row { display: grid; grid-template-columns: 1fr auto; gap: var(--space-4); }
  @media (max-width: 560px) { .app-aich__row { grid-template-columns: minmax(0, 1fr); } }
  .app-aich__note { font-size: 13px; color: var(--ink-muted); margin: 0; }
  .app-aich__alert { display: grid; grid-template-columns: 20px 1fr auto; align-items: center; gap: var(--space-3); padding: var(--space-3); border: 1px solid var(--line-100); border-radius: var(--radius-md); }
  .app-aich__alert div { display: flex; flex-direction: column; gap: 2px; font-size: 13px; color: var(--ink-muted); }
  .app-aich__alert b { font-size: 14px; font-weight: 500; color: var(--ink); }
  .app-aich__alert :global(svg) { width: 20px; height: 20px; }
</style>
