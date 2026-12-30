<script lang="ts">
  // One scenario: blocks on the left, the drawing, and what is chosen on the right.
  import { untrack } from 'svelte';
  import type { FlowCam, FlowNode, FlowRun, FlowState, FlowStep } from '../../core/index.ts';
  import { t, currentLanguage } from '../../lib/i18n.svelte.ts';
  import { app } from '../../lib/app.svelte.ts';
  import { aiErrorText } from '../../lib/ai-text.ts';
  import { clockLabel, dayLabel } from '../../lib/dates.ts';
  import { toast } from '../../lib/toast.svelte.ts';
  import { flows, didActions } from '../../lib/flows/flows.svelte.ts';
  import { newKey } from '../../lib/flows/call.ts';
  import { alarmOf, callsIn, isFirst, nextSpot, nodeOf, portsOf, problems, sendsOf, startOf, usesPlate, type Spot } from '../../lib/flows/graph.ts';
  import { answered, camKey, camName, iconOf, phrase, portText, problemText, story, titleOf, toneOf, usedVoice, type Line } from '../../lib/flows/blocks.ts';
  import { INSP, PAL, panes, paneWidth, roomFor, setPane } from '../../lib/flows/panes.svelte.ts';
  import Dialog from '../Dialog.svelte';
  import Resizer from '../Resizer.svelte';
  import AIChannelDialog from '../AIChannelDialog.svelte';
  import FlowBlockForm from './FlowBlockForm.svelte';
  import FlowCanvas from './FlowCanvas.svelte';
  import FlowIcon from './FlowIcon.svelte';
  import FlowPalette, { type Pick } from './FlowPalette.svelte';
  import FlowTurnOn from './FlowTurnOn.svelte';
  import FlowStepData from './FlowStepData.svelte';
  import FlowShare from './FlowShare.svelte';
  import Share from '@lucide/svelte/icons/share-2';
  import ArrowLeft from '@lucide/svelte/icons/arrow-left';
  import Undo from '@lucide/svelte/icons/undo-2';
  import Redo from '@lucide/svelte/icons/redo-2';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import Play from '@lucide/svelte/icons/play';
  import Save from '@lucide/svelte/icons/save';
  import Plus from '@lucide/svelte/icons/plus';
  import X from '@lucide/svelte/icons/x';
  import Copy from '@lucide/svelte/icons/copy';
  import Trash from '@lucide/svelte/icons/trash';
  import Flag from '@lucide/svelte/icons/flag';
  import CirclePause from '@lucide/svelte/icons/circle-pause';
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  let canvas = $state<FlowCanvas>();
  let rowW = $state(0), palW = $state(0), inspW = $state(0);
  const inspSet = $derived(panes.insp && rowW ? `${paneWidth('insp', panes.insp, rowW, PAL.min)}px` : undefined);
  const palSet = $derived(panes.pal && rowW ? `${paneWidth('pal', panes.pal, rowW, inspW)}px` : undefined);
  const f = $derived(flows.flow!);
  const d = $derived(flows.data);
  const all = $derived(problems(f));
  const errors = $derived(all.filter((p) => !p.warning));
  const node = $derived(flows.sel ? nodeOf(f, flows.sel) : undefined);
  /** What the chosen block did in the run on the drawing; a simulation carries no data. */
  const ranStep = $derived(node && (flows.runId !== null || flows.live?.kind === 'real') ? flows.steps?.find((s) => s.node === node.id) : undefined);
  const mine = $derived(node ? all.filter((p) => p.node === node.id) : []);
  /** On a narrow window the side panels come up one at a time. */
  let sheet = $state<'' | 'pal' | 'insp'>('');
  $effect(() => {
    if (flows.sel) sheet = 'insp';
  });

  // ---- adding ----
  let spot = $state<Spot | null>(null);
  const place = $derived(spot && 'from' in spot ? (spot.from === startOf(f).id ? 'first' : 'later') : 'later');
  function open(s: Spot) {
    // A block between Start and its event would not be an event.
    if ('edge' in s && f.edges.find((e) => e.id === s.edge)?.from === startOf(f).id) return toast(t('What starts the scenario comes right after Start. Put this block further down.'), { kind: 'danger' });
    spot = s;
  }
  function add(p: Pick) {
    if (!spot) return;
    flows.add(p.type, p.cfg, spot);
    spot = null;
  }
  function duplicate(n: FlowNode) {
    // Each address starts one block only.
    flows.add(n.type, { ...$state.snapshot(n.cfg), ...(n.type === 'call' ? { key: newKey() } : {}) }, nextSpot(f, n.id));
  }

  // ---- saving ----
  let busy = $state(false);
  let error = $state('');
  let go = $state.raw<{ flow: FlowState; mode: 'on' | 'save' | 'fix' | 'run' } | null>(null);
  let stopping = $state(false);
  let leaving = $state(false);
  let sharing = $state(false);
  let after: (() => void) | null = null;

  const copy = (on: boolean) => ({ ...$state.snapshot(f), name: f.name.trim() || t('New scenario'), on });
  async function store(on: boolean): Promise<FlowState | null> {
    if (!app.core) return null;
    busy = true;
    error = '';
    try {
      const s = await app.core.saveFlow(copy(on), false);
      f.name = s.name;
      flows.settled(s);
      return s;
    } catch (e) {
      error = aiErrorText(e);
      return null;
    } finally {
      busy = false;
    }
  }
  async function save() {
    if (f.on && errors.length) return void (stopping = true);
    if (f.on && (sendsOf(f, usedVoice(flows.data)).length || callsIn(f).length || alarmOf(f))) return void (go = { flow: { ...copy(true), problems: [], needs: [], sends: [] }, mode: 'save' });
    const s = await store(f.on);
    if (!s) return;
    toast(t('Saved.'));
    saved(s);
  }
  function saved(s: FlowState) {
    if (s.on && s.needs.length) return void (go = { flow: s, mode: 'fix' });
    after?.();
    after = null;
  }
  function done(s: FlowState) {
    const mode = go?.mode;
    go = null;
    f.name = s.name;
    flows.settled(s);
    if (mode === 'save') saved(s);
    else {
      after?.();
      after = null;
    }
  }
  async function toggle() {
    if (f.on) {
      // Off at once; changes not saved yet stay in the editor.
      try {
        await app.core!.turnFlow(f.id, false);
        f.on = false;
        void flows.load();
        toast(t('{name} is off.', { name: f.name }));
      } catch (e) {
        error = aiErrorText(e);
      }
      return;
    }
    if (errors.length) return summary();
    const s = await store(false);
    if (s) go = { flow: s, mode: 'on' };
  }
  function summary() {
    flows.sel = flows.wire = null;
    flows.tab = 'block';
    flows.clearRun();
    sheet = 'insp';
  }
  function back() {
    if (flows.dirty) leaving = true;
    else flows.close();
  }

  // ---- trying ----
  const firsts = $derived(f.edges.filter((e) => e.from === startOf(f).id).map((e) => nodeOf(f, e.to)!).filter((n) => !n.off));
  let event = $state('');
  let answers = $state<Record<string, string>>({});
  /** 'real' does the work once; 'sim' only shows the way. */
  let mode = $state<'real' | 'sim'>('real');
  let camPick = $state('');
  /** Do not look: go on as if the camera had seen it. */
  let assume = $state(false);
  let plate = $state('51A12345');
  const cams = $derived(startOf(f).cfg.cams ?? []);
  const runCam = $derived<FlowCam | undefined>(cams.find((c) => camKey(c) === camPick) ?? cams[0]);
  let tried = $state.raw<FlowStep[]>([]);
  let tryError = $state('');
  const from = $derived(firsts.some((n) => n.id === event) ? event : (firsts[0]?.id ?? ''));
  const looks = $derived(nodeOf(f, from)?.type === 'see');
  let seq = 0;
  $effect(() => {
    if (flows.tab !== 'try' || mode !== 'sim' || !from || !app.core) return;
    const n = ++seq;
    app.core.tryFlow($state.snapshot(f), from, $state.snapshot(answers)).then(
      (l) => {
        if (n !== seq || flows.tab !== 'try') return;
        tried = l;
        // A changed answer shows its way at once; Run plays it.
        if (!untrack(() => flows.live)) {
          flows.steps = l;
          flows.runId = null;
        }
        tryError = '';
      },
      (e) => (tryError = aiErrorText(e)),
    );
  });

  function tryIt(k: 'real' | 'sim' = mode) {
    if (errors.length) {
      toast(t('Fix what is marked first, then try it.'), { kind: 'danger' });
      return summary();
    }
    if (k === 'real' && sendsOf(f, usedVoice(flows.data)).length) return void (go = { flow: { ...copy(true), problems: [], needs: [], sends: [] }, mode: 'run' });
    void begin(k, false);
  }
  async function begin(k: 'real' | 'sim', accept: boolean) {
    go = null;
    if (!app.core || !from) return;
    flows.clearRun();
    mode = k;
    flows.tab = 'try';
    if (k === 'real') return flows.run(from, runCam, f.nodes.some(usesPlate) ? plate.trim() : '', accept, assume, nodeOf(f, from)?.type === 'call' ? flows.sampleOf(from) : '');
    try {
      await flows.simulate(await app.core.tryFlow($state.snapshot(f), from, $state.snapshot(answers)));
    } catch (e) {
      tryError = aiErrorText(e);
    }
  }
  function setMode(k: 'real' | 'sim') {
    flows.clearRun();
    mode = k;
  }

  // ---- the cameras' own AI ----
  let aiCam = $state.raw<FlowCam | null>(null);
  async function resume() {
    try {
      await app.core!.aiPause(false);
      toast(t('Monitoring is running again.'));
      await flows.load();
    } catch (e) {
      error = aiErrorText(e);
    }
  }

  // ---- past runs ----
  let runs = $state.raw<FlowRun[] | null>(null);
  $effect(() => {
    const core = app.core, id = f.id;
    if (flows.tab !== 'runs' || !core || !id) return;
    const load = () => core.flowRuns(id).then((l) => (runs = l), () => (runs ??= []));
    void load();
    return core.onFlows((x) => x === id && void load());
  });
  function show(r: FlowRun) {
    flows.learn(r.steps, false);
    const off = flows.runId === r.id;
    flows.clearRun();
    if (off) return;
    flows.steps = r.steps;
    flows.runId = r.id;
  }
  function tab(k: 'block' | 'try' | 'runs') {
    // The run on the drawing stays while its blocks are looked at.
    const keep = flows.runId !== null ? k !== 'try' : flows.live?.kind === 'real' && k !== 'runs';
    if (!keep) flows.clearRun();
    flows.tab = k;
  }
  const result = (r: FlowRun) => {
    if (!r.done) return t('Stopped');
    const l = didActions(f, r).map((n) => phrase(n, d));
    return l.length ? l.join('; ') : t('Nothing had to be done');
  };
  const failed = (r: FlowRun) => r.steps.filter((s) => s.error).length;
  const secs = (ms: number) => t('{n} s', { n: (ms / 1000).toLocaleString(currentLanguage(), { maximumFractionDigits: 1 }) });
</script>

{#snippet lines(l: Line[])}
  <ul class="story">
    {#each l as x, i (i)}
      <li><span class:strong={x.strong} class:quiet={x.quiet}>{x.text}</span>{#if x.sub}{@render lines(x.sub)}{/if}</li>
    {/each}
  </ul>
{/snippet}
{#snippet log(l: readonly FlowStep[], times: boolean)}
  <ol class="log">
    {#each l as s (s.node)}
      {@const n = nodeOf(f, s.node)}
      {#if n}
        <li>
          <FlowIcon icon={iconOf(n)} tone={toneOf(n.type)} small />
          {#snippet what()}<b>{s.port && !s.skip && portsOf(f, n).length > 1 ? answered(n, s.port, isFirst(f, n.id), d) : titleOf(n, isFirst(f, n.id), d)}</b>
            {#if s.skip}<span>{t('Off: passed over')}</span>{/if}{#if s.note}<span>{s.note}</span>{/if}{#if s.error}<span class="bad">{t(s.error)}</span>{/if}{/snippet}
          {#if times}<button type="button" title={t('See its data')} onclick={() => flows.select(n.id)}>{@render what()}</button>{:else}<div>{@render what()}</div>{/if}
          {#if times}<time>{secs(s.ms)}</time>{/if}
        </li>
      {/if}
    {/each}
  </ol>
{/snippet}

<div class="ed" data-sheet={sheet}>
  <header class="bar">
    <button class="vn-btn vn-btn--soft vn-btn--icon" aria-label={t('All scenarios')} title={t('All scenarios')} onclick={back}><ArrowLeft /></button>
    <input class="vn-input bar__name" maxlength="80" aria-label={t('Name of the scenario')} bind:value={f.name} />
    <button class="vn-btn vn-btn--ghost vn-btn--icon" disabled={!flows.past.length} aria-label={t('Undo')} title={t('Undo')} onclick={() => flows.undo()}><Undo /></button>
    <button class="vn-btn vn-btn--ghost vn-btn--icon" disabled={!flows.future.length} aria-label={t('Redo')} title={t('Redo')} onclick={() => flows.redo()}><Redo /></button>
    <button class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Share')} title={t('Share')} onclick={() => (sharing = true)}><Share /></button>
    <span class="bar__gap"></span>
    <button class="bar__state" class:bar__state--bad={errors.length} onclick={summary}>{#if errors.length}<TriangleAlert />{t('{count, plural, one {# thing to fix} other {# things to fix}}', { count: errors.length })}{:else}<CircleCheck />{t('Ready to run')}{/if}</button>
    <button class="vn-btn" disabled={!firsts.length || flows.live?.state === 'running'} onclick={() => tryIt()}>{#if flows.live?.state === 'running'}<LoaderCircle class="app-spin" />{:else}<Play />{/if}{t('Try it')}</button>
    <button class="vn-btn vn-btn--primary" disabled={busy || (!flows.dirty && !!f.id)} onclick={() => void save()}><Save />{!flows.dirty && f.id ? t('Saved') : t('Save')}</button>
    <label class="vn-switch bar__on"><input type="checkbox" role="switch" checked={f.on} disabled={busy} onclick={(e) => { e.preventDefault(); void toggle(); }} /><span class="vn-switch__track"></span><span>{f.on ? t('Scenario is on') : t('Scenario is off')}</span></label>
  </header>
  {#if error}<div class="vn-banner vn-banner--danger ed__error" role="alert"><TriangleAlert /><div>{error}</div><button class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Close')} onclick={() => (error = '')}><X /></button></div>{/if}
  {#if flows.paused}<div class="vn-banner vn-banner--warn ed__error"><CirclePause /><div>{t('AI monitoring is paused, so no scenario starts by itself.')}</div><button class="vn-btn" onclick={() => void resume()}><Play />{t('Resume')}</button></div>{/if}
  <div class="ed__body" bind:clientWidth={rowW} style:--pal-w={palSet} style:--insp-w={inspSet}>
    <aside class="pal" bind:offsetWidth={palW} aria-label={t('Blocks')}>
      <div class="pal__head"><h3>{t('Blocks')}</h3><button class="vn-btn vn-btn--ghost vn-btn--icon only-sm" aria-label={t('Close')} onclick={() => (sheet = '')}><X /></button></div>
      <p class="pal__hint">{t('Drag onto a wire or the ground, or click to add below.')}</p>
      <FlowPalette ondown={(p, e) => canvas?.take(p, e)} onpick={(p) => canvas?.addSmart(p)} />
    </aside>
    <Resizer label={t('Width of the block list')} width={palW} min={PAL.min} max={roomFor('pal', rowW, inspW)} onwidth={(w) => setPane('pal', w)} onreset={() => setPane('pal', undefined)} />
    <FlowCanvas bind:this={canvas} onpicker={open} onrerun={() => tryIt(flows.live?.kind)} />
    <button class="vn-btn vn-btn--primary add-sm only-sm" onclick={() => (sheet = 'pal')}><Plus />{t('Add a block')}</button>
    <Resizer right label={t('Width of the details')} width={inspW} min={INSP.min} max={roomFor('insp', rowW, palW)} onwidth={(w) => setPane('insp', w)} onreset={() => setPane('insp', undefined)} />
    <aside class="insp" bind:offsetWidth={inspW} aria-label={t('Details')}>
      <div class="vn-tabs" role="tablist">
        <button role="tab" aria-selected={flows.tab === 'block'} onclick={() => tab('block')}>{node ? t('This block') : t('Summary')}</button>
        <button role="tab" aria-selected={flows.tab === 'try'} disabled={!firsts.length} onclick={() => tab('try')}>{t('Try it')}</button>
        <button role="tab" aria-selected={flows.tab === 'runs'} onclick={() => tab('runs')}>{t('Past runs')}</button>
        <button class="vn-btn vn-btn--ghost vn-btn--icon only-sm" aria-label={t('Close')} onclick={() => (sheet = '')}><X /></button>
      </div>
      <div class="insp__body">
        {#if flows.tab === 'try'}
          <div class="vn-seg" role="group" aria-label={t('Try it')}>
            <button aria-pressed={mode === 'real'} onclick={() => setMode('real')}>{t('Run for real')}</button>
            <button aria-pressed={mode === 'sim'} onclick={() => setMode('sim')}>{t('Simulate')}</button>
          </div>
          <p class="muted">{mode === 'real' ? looks && !assume ? t('VNVR looks through the camera now and goes on only when it sees this. Every block then does its work once: the speaker plays, messages are sent. Hours, time in view and rest do not count here.') : t('As if it had just happened: every block does its work once, the speaker plays and messages are sent. The scenario need not be on.') : t('Choose what each block finds and see which way it goes. Nothing is sent, played or saved.')}</p>
          {#if firsts.length > 1}
            <div class="vn-field"><label for="flow-try">{t('Started by')}</label>
              <select id="flow-try" class="vn-input" value={from} onchange={(e) => (event = e.currentTarget.value)}>{#each firsts as n (n.id)}<option value={n.id}>{titleOf(n, true, d)}</option>{/each}</select></div>
          {/if}
          {#if tryError}<div class="vn-banner vn-banner--danger" role="alert"><div>{tryError}</div></div>{/if}
          {#if mode === 'real'}
            {#if cams.length > 1}
              <div class="vn-field"><label for="flow-try-cam">{t('Camera')}</label>
                <select id="flow-try-cam" class="vn-input" value={runCam ? camKey(runCam) : ''} onchange={(e) => (camPick = e.currentTarget.value)}>{#each cams as c (camKey(c))}<option value={camKey(c)}>{camName(d, c)}</option>{/each}</select></div>
            {/if}
            {#if looks}
              <label class="vn-switch use"><span><b>{t('Take it as seen')}</b><small>{t('Goes on without looking, to try the blocks that follow')}</small></span><input type="checkbox" role="switch" aria-label={t('Take it as seen')} bind:checked={assume} /><span class="vn-switch__track"></span></label>
            {/if}
            {#if nodeOf(f, from)?.type === 'call'}<p class="muted">{flows.sampleOf(from) ? t('Runs with the data last received or pasted in “{name}”.', { name: titleOf(nodeOf(f, from)!, true, d) }) : t('Runs without data. To try it with some, get or paste a sample in “{name}” first.', { name: titleOf(nodeOf(f, from)!, true, d) })}</p>{/if}
            {#if f.nodes.some(usesPlate)}
              <div class="vn-field"><label for="flow-try-plate">{t('Plate')}</label><input id="flow-try-plate" class="vn-input" maxlength="20" bind:value={plate} /><span class="vn-field__help">{t('Stands for the plate the camera would read.')}</span></div>
            {/if}
          {/if}
          <button class="vn-btn vn-btn--primary" disabled={flows.live?.state === 'running'} onclick={() => tryIt()}>{#if flows.live?.state === 'running'}<LoaderCircle class="app-spin" />{t('Running')}{:else}<Play />{mode === 'real' ? t('Run once') : t('Play the simulation')}{/if}</button>
          {#if mode === 'real'}
            {#if flows.steps?.length}<h4>{t('What it did')}</h4><p class="muted">{t('Choose a block to see the data it took in and passed on.')}</p>{@render log(flows.steps, true)}{/if}
          {:else}
          {#each tried as s (s.node)}
            {@const n = nodeOf(f, s.node)}
            {#if n && !n.off && portsOf(f, n).length > 1}
              <div class="ask"><b>{titleOf(n, isFirst(f, n.id), d)}</b>
                <div class="vn-seg" role="group" aria-label={titleOf(n, false, d)}>
                  {#each portsOf(f, n) as p (p)}<button aria-pressed={s.port === p} onclick={() => (answers = { ...answers, [n.id]: p })}>{portText(n, p)}</button>{/each}
                </div></div>
            {/if}
          {/each}
          <h4>{t('It would go this way')}</h4>
          {@render log(tried, false)}
          {/if}
        {:else if flows.tab === 'runs'}
          {#if !f.id || runs?.length === 0}
            <p class="muted">{t('It has not run yet. Runs appear here, newest first, and stay for looking back.')}</p>
          {:else if runs}
            <p class="muted">{t('Choose a run to see the way it took, then a block to see its data.')}</p>
            {#each runs as r (r.id)}
              <div class="run" class:run--sel={flows.runId === r.id}>
                <button aria-pressed={flows.runId === r.id} onclick={() => show(r)}>
                  <b>{clockLabel(r.at, currentLanguage(), true)} · {dayLabel(r.at, currentLanguage())}{#if r.test}{' '}<span class="vn-badge">{t('Test run')}</span>{/if}</b><span>{camName(d, r.cam)}</span><span>{result(r)}</span>
                  {#if failed(r)}<span class="bad">{t('{count, plural, one {# block failed} other {# blocks failed}}', { count: failed(r) })}</span>{/if}
                </button>
                {#if flows.runId === r.id}{@render log(r.steps, true)}{/if}
              </div>
            {/each}
          {/if}
        {:else if node}
          <div class="head"><FlowIcon icon={iconOf(node)} tone={toneOf(node.type)} /><h3>{titleOf(node, isFirst(f, node.id), d)}</h3></div>
          {#if ranStep}{#key node.id}<FlowStepData {node} step={ranStep} />{/key}{/if}
          {#if node.type !== 'start' && node.type !== 'end'}
            <label class="vn-switch use"><span><b>{t('Use this block')}</b><small>{!node.off ? t('Does its work when a run gets here') : isFirst(f, node.id) ? t('Off: does not start it') : t('Off: passed over')}</small></span><input type="checkbox" role="switch" aria-label={t('Use this block')} checked={!node.off} onchange={() => flows.flip(node.id)} /><span class="vn-switch__track"></span></label>
          {/if}
          {#each mine as p (p.code + (p.port ?? '') + (p.field ?? ''))}
            <div class="vn-banner vn-banner--warn"><TriangleAlert /><div>{problemText(f, p, d)}</div></div>
          {/each}
          {#key node.id}<FlowBlockForm {node} onai={(c) => (aiCam = c)} />{/key}
          {#if node.type !== 'start'}
            <div class="foot">
              {#if node.type !== 'end'}<button class="vn-btn" disabled={flows.full} onclick={() => duplicate(node)}><Copy />{t('Duplicate')}</button>{/if}
              <button class="vn-btn vn-btn--ghost" onclick={() => canvas?.removeSel()}><Trash />{t('Remove')}</button>
            </div>
          {/if}
        {:else}
          {#if all.length}
            <div class="issues">
              {#each all as p, i (i)}
                <button class:issue--soft={p.warning} disabled={!p.node} onclick={() => p.node && flows.select(p.node)}><TriangleAlert />{problemText(f, p, d)}</button>
              {/each}
            </div>
            {#if all.some((p) => p.code === 'open_branch')}<button class="vn-btn" onclick={() => canvas?.endBranches()}><Flag />{t('End the open ways')}</button>{/if}
          {/if}
          <h4>{t('In words')}</h4>
          {@render lines(story(f, d))}
        {/if}
      </div>
    </aside>
  </div>
</div>

<Dialog open={!!spot} title={t('Choose a block')} onclose={() => (spot = null)}>
  {#if spot}<FlowPalette {place} onpick={add} />{/if}
</Dialog>
<FlowShare flow={sharing ? { ...copy(false) } : null} onclose={() => (sharing = false)} />
<FlowTurnOn {go} onclose={() => { go = null; after = null; }} ondone={done} onrun={() => void begin('real', true)} onsim={() => void begin('sim', false)} />
{#if aiCam}<AIChannelDialog open deviceId={aiCam.device} channel={aiCam.channel} onclose={() => (aiCam = null)} onsaved={() => void flows.loadZones()} />{/if}

<Dialog open={stopping} size="sm" title={t('Save and turn it off?')} onclose={() => { stopping = false; after = null; }}>
  <p>{t('This scenario is on, but something in it still has to be fixed. Saved like this it is turned off, and does nothing until you turn it on again.')}</p>
  {#snippet footer()}
    <button class="vn-btn" onclick={() => { stopping = false; after = null; }}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--danger" onclick={async () => { stopping = false; const s = await store(false); if (s) { toast(t('Saved and turned off.')); saved(s); } }}>{t('Save and turn off')}</button>
  {/snippet}
</Dialog>
<Dialog open={leaving} size="sm" title={t('Save the changes?')} onclose={() => (leaving = false)}>
  <p>{f.on ? t('The scenario that is on still works the old way until you save.') : t('Changes that are not saved are lost.')}</p>
  {#snippet footer()}
    <button class="vn-btn vn-btn--ghost" onclick={() => { leaving = false; flows.close(); }}>{t('Do not save')}</button>
    <button class="vn-btn" onclick={() => (leaving = false)}>{t('Keep editing')}</button>
    <button class="vn-btn vn-btn--primary" onclick={() => { leaving = false; after = () => flows.close(); void save(); }}>{t('Save')}</button>
  {/snippet}
</Dialog>

<style>
  .ed { flex: 1; min-height: 0; display: flex; flex-direction: column; position: relative; }
  .bar { display: flex; align-items: center; flex-wrap: wrap; gap: var(--space-2); padding: var(--space-2) var(--space-4); border-bottom: 1px solid var(--line-100); background: var(--bg-100); }
  .bar__name { width: auto; flex: 0 1 300px; min-width: 160px; height: 36px; font-weight: 600; }
  .bar__gap { flex: 1; }
  .bar__state { display: inline-flex; align-items: center; gap: 6px; padding: 6px 10px; border: 0; border-radius: var(--radius-md); background: none; color: var(--ok); font: inherit; font-size: 13px; font-weight: 600; cursor: pointer; }
  .bar__state:hover { background: var(--bg-200); }
  .bar__state--bad { color: var(--warn); }
  .bar__state :global(svg) { width: 16px; height: 16px; }
  .bar__on { margin-left: var(--space-2); gap: var(--space-2); font-weight: 600; white-space: nowrap; }
  .use { justify-content: space-between; padding: 10px 12px; border: 1px solid var(--line-100); border-radius: var(--radius-md); }
  .use > span:first-child { min-width: 0; }
  .use b, .use small { display: block; font-size: 13px; line-height: 18px; }
  .use b { font-weight: 600; }
  .use small { color: var(--ink-muted); }
  .ed__error { align-items: center; margin: var(--space-2) var(--space-4); }
  .ed__error div { flex: 1; }
  .ed__body { flex: 1; min-height: 0; display: flex; position: relative; }
  /* Over the column's border, so it takes no room of its own. */
  .ed__body > :global(.app-resizer) { position: relative; z-index: 3; width: 8px; margin: 0 -4px; background: none; }
  .ed__body > :global(.app-resizer)::after { content: ""; position: absolute; inset: 0 3px; }
  .ed__body > :global(.app-resizer:hover)::after, .ed__body > :global(.app-resizer:focus-visible)::after, .ed__body > :global(.app-resizer--on)::after { background: var(--brand); }
  .pal { box-sizing: border-box; width: var(--pal-w, 260px); flex: none; min-height: 0; display: flex; flex-direction: column; gap: var(--space-2); padding: var(--space-3) var(--space-3) 0; background: var(--bg-100); border-right: 1px solid var(--line-100); }
  .pal__head { display: flex; align-items: center; justify-content: space-between; }
  .pal__hint { margin: 0; font-size: 12px; line-height: 17px; color: var(--ink-muted); }
  h3 { margin: 0; font-size: 15px; line-height: 20px; font-weight: 600; }
  h4 { margin: 0; font-size: 13px; line-height: 18px; font-weight: 600; }
  .insp { box-sizing: border-box; width: var(--insp-w, 333px); flex: none; min-height: 0; overflow: auto; background: var(--bg-100); border-left: 1px solid var(--line-100); }
  .insp .vn-tabs { position: sticky; top: 0; z-index: 2; align-items: center; gap: var(--space-4); padding: 0 var(--space-4); background: var(--bg-100); }
  .insp .vn-tabs [role='tab'] { font-size: 14px; padding: 10px 0; white-space: nowrap; }
  .insp .vn-tabs [role='tab']:disabled { opacity: .5; cursor: default; }
  .insp__body { display: flex; flex-direction: column; gap: var(--space-4); padding: var(--space-4); }
  .insp .vn-field label { font-size: 13px; font-weight: 600; }
  .insp .vn-seg { align-self: flex-start; }
  .insp__body > .vn-btn { align-self: flex-start; }
  .muted { margin: 0; font-size: 13px; line-height: 19px; color: var(--ink-muted); }
  .head { display: flex; align-items: center; gap: var(--space-3); }
  .head h3 { overflow-wrap: anywhere; }
  .foot { display: flex; gap: var(--space-2); padding-top: var(--space-4); border-top: 1px solid var(--line-100); }
  .issues { display: flex; flex-direction: column; gap: 6px; }
  .issues button { display: flex; align-items: center; gap: 10px; padding: 9px 12px; border: 0; border-radius: var(--radius-md); background: var(--warn-soft); color: var(--ink); font: inherit; font-size: 13px; line-height: 18px; text-align: left; cursor: pointer; }
  .issues button:disabled { cursor: default; }
  .issues .issue--soft { background: var(--bg-200); }
  .issues :global(svg) { width: 16px; height: 16px; flex: none; color: var(--warn); }
  .issues .issue--soft :global(svg) { color: var(--ink-muted); }
  .story { list-style: none; margin: 0; padding: 0; font-size: 13px; line-height: 20px; }
  .story .story { margin: 2px 0 4px 4px; padding-left: 12px; border-left: 2px solid var(--line-200); }
  .story li { padding: 2px 0; overflow-wrap: anywhere; }
  .story .strong { font-weight: 600; }
  .story .quiet { color: var(--ink-muted); }
  .ask { display: flex; flex-direction: column; gap: 6px; font-size: 13px; line-height: 18px; }
  .log { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 10px; }
  .log li { display: flex; align-items: center; gap: 10px; font-size: 13px; line-height: 18px; }
  .log div, .log button { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .log button { margin: -4px; padding: 4px; border: 0; border-radius: var(--radius-md); background: none; color: inherit; font: inherit; text-align: left; cursor: pointer; }
  .log button:hover { background: var(--bg-300); }
  .log b { font-weight: 600; }
  .log div span, .log button span { display: block; color: var(--ink-muted); }
  .log time { flex: none; font-size: 12px; color: var(--ink-muted); }
  .bad, .log div .bad, .log button .bad { color: var(--danger); }
  .run { border: 1px solid var(--line-100); border-radius: var(--radius-lg); background: var(--bg-200); }
  .run--sel { border-color: var(--ok); }
  .run > button { display: flex; flex-direction: column; gap: 2px; width: 100%; padding: 10px 12px; border: 0; background: none; color: inherit; font: inherit; font-size: 13px; line-height: 18px; text-align: left; cursor: pointer; }
  .run > button span { color: var(--ink-muted); overflow-wrap: anywhere; }
  .run > button .bad { color: var(--danger); }
  .run .log { padding: 4px 12px 12px; }
  .only-sm { display: none; }
  .add-sm { position: absolute; right: 12px; bottom: 12px; }
  @media (max-width: 1180px) { .bar__name { flex: 1 1 160px; } .bar__gap { display: none; } .pal { width: var(--pal-w, 236px); } .insp { width: var(--insp-w, 301px); } }
  @media (max-width: 900px) {
    .only-sm { display: inline-flex; }
    .ed__body > :global(.app-resizer) { display: none; }
    .insp .only-sm { margin-left: auto; }
    .pal, .insp { display: none; position: absolute; left: 0; right: 0; bottom: 0; width: auto; max-height: 78%; z-index: 20; border: 0; border-top: 1px solid var(--line-200); border-radius: 16px 16px 0 0; box-shadow: var(--shadow-overlay); }
    .ed[data-sheet='pal'] .pal { display: flex; height: 78%; }
    .ed[data-sheet='insp'] .insp { display: block; }
    .bar__name { flex: 1 1 200px; }
  }
</style>
