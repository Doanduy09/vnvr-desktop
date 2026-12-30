<script lang="ts">
  // Scenarios: when a camera sees something, VNVR does the next steps itself.
  import type { Flow, FlowState } from '../../core/index.ts';
  import { t, currentLanguage } from '../../lib/i18n.svelte.ts';
  import { app } from '../../lib/app.svelte.ts';
  import { aiErrorText } from '../../lib/ai-text.ts';
  import { clockLabel, dayLabel } from '../../lib/dates.ts';
  import { toast } from '../../lib/toast.svelte.ts';
  import { flows, didActions } from '../../lib/flows/flows.svelte.ts';
  import { MAX_FLOWS, mainPort, nodeOf, outsideHours, startOf } from '../../lib/flows/graph.ts';
  import { camName, iconOf, phrase, toneOf } from '../../lib/flows/blocks.ts';
  import { blankFlow, flowIcon, templates } from '../../lib/flows/templates.ts';
  import Dialog from '../Dialog.svelte';
  import FlowEditor from './FlowEditor.svelte';
  import FlowIcon from './FlowIcon.svelte';
  import FlowImport from './FlowImport.svelte';
  import FlowShare from './FlowShare.svelte';
  import FlowTurnOn from './FlowTurnOn.svelte';
  import Plus from '@lucide/svelte/icons/plus';
  import FileUp from '@lucide/svelte/icons/file-up';
  import Share from '@lucide/svelte/icons/share-2';
  import Pencil from '@lucide/svelte/icons/pencil';
  import Trash from '@lucide/svelte/icons/trash';
  import ChevronRight from '@lucide/svelte/icons/chevron-right';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';
  import CirclePause from '@lucide/svelte/icons/circle-pause';

  $effect(() => {
    const core = app.core;
    if (!core) return;
    void flows.load();
    void flows.loadData().then(() => flows.loadZones());
    return core.onFlows(() => void flows.load());
  });

  const d = $derived(flows.data);
  const tpl = $derived(templates().map((x) => ({ ...x, view: x.make() })));
  const full = $derived(flows.list.length >= MAX_FLOWS);
  let go = $state.raw<{ flow: FlowState; mode: 'on' | 'fix' } | null>(null);
  let removing = $state.raw<FlowState | null>(null);
  let error = $state('');
  let importing = $state(false);
  let sharing = $state.raw<Flow | null>(null);
  let clock = $state(new Date());
  $effect(() => {
    const id = setInterval(() => (clock = new Date()), 20_000);
    return () => clearInterval(id);
  });

  /** The blocks of its main way, once each. */
  function chain(f: Flow) {
    const seen = new Set<string>(), res = [];
    let l = [startOf(f).id];
    while (l.length) {
      const next: string[] = [];
      for (const id of l) for (const e of f.edges) if (e.from === id && e.port === mainPort(f, nodeOf(f, id)!) && !seen.has(e.to)) {
        seen.add(e.to);
        next.push(e.to);
      }
      for (const id of next) res.push(f.nodes.find((n) => n.id === id)!);
      l = next;
    }
    return res.filter((n) => n.type !== 'end').slice(0, 7);
  }
  function start(f: Flow) {
    flows.open(flows.fill(f), true);
  }
  async function toggle(f: FlowState) {
    error = '';
    if (!f.on) {
      if (f.problems.some((p) => !p.warning)) {
        flows.open(f);
        toast(t('Fix what is marked, then turn it on.'), { kind: 'danger' });
      } else go = { flow: f, mode: 'on' };
      return;
    }
    try {
      await app.core!.turnFlow(f.id, false);
      toast(t('{name} is off.', { name: f.name }));
      await flows.load();
    } catch (e) {
      error = aiErrorText(e);
    }
  }
  async function remove() {
    const f = removing;
    removing = null;
    if (!f) return;
    try {
      await app.core!.removeFlow(f.id);
      toast(t('{name} was deleted.', { name: f.name }));
      await flows.load();
    } catch (e) {
      error = aiErrorText(e);
    }
  }
  /** The step the last run failed at, and why. */
  function failed(f: FlowState): string {
    const s = f.lastRun?.steps.find((x) => x.error), n = s && nodeOf(f, s.node);
    return n ? t('Failed at “{block}”: {reason}', { block: phrase(n, d), reason: t(s.error!) }) : '';
  }
  function last(f: FlowState): string {
    const r = f.lastRun;
    if (!r) return t('Has not run yet');
    const did = didActions(f, r).map((n) => phrase(n, d));
    const time = `${clockLabel(r.at, currentLanguage())} ${dayLabel(r.at, currentLanguage())}`;
    return t('Last run {time}: {result}', { time, result: did.length ? did.join('; ') : t('Nothing had to be done') });
  }
</script>

{#snippet icons(f: Flow)}
  <div class="chain" aria-hidden="true">{#each chain(f) as n, i (n.id)}{#if i}<ChevronRight />{/if}<FlowIcon icon={iconOf(n)} tone={toneOf(n.type)} small />{/each}</div>
{/snippet}

{#if flows.flow}
  <FlowEditor />
{:else}
  <div class="scroll">
    <div class="app-page">
      <div class="top">
        <div><h1>{t('Scenarios')}</h1><p>{t('When a camera sees what you choose, VNVR does the next steps by itself.')}</p></div>
        <div class="top__do"><button class="vn-btn" disabled={full} onclick={() => (importing = true)}><FileUp />{t('Import')}</button>
          <button class="vn-btn vn-btn--primary" disabled={full} onclick={() => start(blankFlow())}><Plus />{t('Create a scenario')}</button></div>
      </div>
      {#if flows.error || error}<div class="vn-banner vn-banner--danger" role="alert"><TriangleAlert /><div>{error || flows.error}</div></div>{/if}
      {#if flows.paused && flows.list.some((f) => f.on)}
        <div class="vn-banner vn-banner--warn"><CirclePause /><div>{t('Monitoring is paused, so no scenario runs. Resume it on the Monitoring page.')}</div></div>
      {/if}
      {#if full}<div class="vn-banner vn-banner--warn"><TriangleAlert /><div>{t('Remove a scenario first: 50 is the most.')}</div></div>{/if}
      {#if flows.list.length}
        <section>
          <h2>{t('Your scenarios')}</h2>
          <div class="cards">
            {#each flows.list as f (f.id)}
              {@const bad = f.problems.filter((p) => !p.warning).length}
              <article class="vn-card card">
                <div class="card__top"><FlowIcon icon={flowIcon(f)} tone="indigo" /><h3>{f.name}</h3>
                  <label class="vn-switch"><input type="checkbox" role="switch" checked={f.on} aria-label={t('Turn on {name}', { name: f.name })} onclick={(e) => { e.preventDefault(); void toggle(f); }} /><span class="vn-switch__track"></span></label></div>
                {@render icons(f)}
                <p>{(startOf(f).cfg.cams ?? []).map((c) => camName(d, c)).join(', ') || t('No camera chosen')}</p>
                {#if bad}<p class="warn">{t('{count, plural, one {# thing to fix} other {# things to fix}}', { count: bad })}</p>
                {:else if f.on && f.needs.length}<button class="vn-btn vn-btn--soft fix" onclick={() => (go = { flow: f, mode: 'fix' })}><TriangleAlert />{t('A camera is not set up for it')}</button>
                {:else if f.on && outsideHours(startOf(f).cfg, clock)}<p class="muted">{t('Outside its hours now. Runs from {from} to {to}', { from: startOf(f).cfg.from!, to: startOf(f).cfg.to! })}</p>
                {:else if failed(f)}<p class="warn">{failed(f)}</p>
                {:else}<p class="muted">{last(f)}</p>{/if}
                <div class="card__foot">
                  <button class="vn-btn vn-btn--soft" onclick={() => flows.open(f)}><Pencil />{t('Open')}</button>
                  <span class="card__gap"></span>
                  <button class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Share {name}', { name: f.name })} title={t('Share')} onclick={() => (sharing = f)}><Share /></button>
                  <button class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Delete {name}', { name: f.name })} title={t('Delete')} onclick={() => (removing = f)}><Trash /></button>
                </div>
              </article>
            {/each}
          </div>
        </section>
      {/if}
      <section>
        <h2>{t('Start from a sample')}</h2>
        <div class="cards">
          {#each tpl as x (x.id)}
            <button class="vn-card card card--btn" disabled={full} onclick={() => start(x.make())}>
              <span class="card__top"><FlowIcon icon={flowIcon(x.view)} tone="indigo" /><span><b>{x.name}</b><small>{x.who}</small></span></span>
              {@render icons(x.view)}
              {#if x.note}<span class="note">{x.note}</span>{/if}
            </button>
          {/each}
          <button class="vn-card card card--btn card--blank" disabled={full} onclick={() => start(blankFlow())}>
            <span class="card__top"><FlowIcon icon={Plus} tone="plain" /><span><b>{t('Blank scenario')}</b><small>{t('Only Start is there, the rest is yours')}</small></span></span>
          </button>
        </div>
      </section>
    </div>
  </div>
{/if}

<FlowImport open={importing} onclose={() => (importing = false)} onopen={(f) => flows.open(flows.fill(f))} />
<FlowShare flow={sharing} onclose={() => (sharing = null)} />
<FlowTurnOn {go} onclose={() => (go = null)} ondone={() => { go = null; void flows.load(); }} />
<Dialog open={!!removing} size="sm" title={t('Delete {name}?', { name: removing?.name ?? '' })} onclose={() => (removing = null)}>
  <p>{t('It stops at once and is deleted with its past runs. This cannot be undone. Events it saved stay.')}</p>
  {#snippet footer()}
    <button class="vn-btn" onclick={() => (removing = null)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--danger" onclick={() => void remove()}>{t('Delete')}</button>
  {/snippet}
</Dialog>

<style>
  .scroll { flex: 1; min-height: 0; overflow: auto; }
  .top { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: var(--space-4); }
  h1 { margin: 0; font-size: 22px; line-height: 30px; font-weight: 600; }
  h2 { margin: 0; font-size: 16px; line-height: 22px; font-weight: 600; }
  .top__do { display: flex; align-items: center; gap: var(--space-2); }
  .top p { margin: 2px 0 0; color: var(--ink-muted); }
  section { display: flex; flex-direction: column; gap: var(--space-4); }
  .cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(290px, 1fr)); gap: var(--space-4); }
  .card { gap: var(--space-3); }
  .card p { margin: 0; font-size: 13px; line-height: 19px; overflow-wrap: anywhere; }
  .card .muted { color: var(--ink-muted); }
  .card .warn { color: var(--warn); font-weight: 600; }
  .card__top { display: flex; align-items: center; gap: var(--space-3); }
  .card__top h3 { flex: 1; min-width: 0; margin: 0; font-size: 15px; line-height: 20px; font-weight: 600; overflow-wrap: anywhere; }
  .card__top b { display: block; font-size: 15px; line-height: 20px; font-weight: 600; }
  .card__top small { display: block; font-size: 13px; line-height: 18px; color: var(--ink-muted); }
  .card__foot { display: flex; align-items: center; gap: var(--space-2); margin-top: auto; }
  .card__gap { flex: 1; }
  .card--btn { font: inherit; color: inherit; text-align: left; cursor: pointer; }
  .card--btn:hover:not(:disabled) { border-color: var(--brand); }
  .note { font-size: 13px; line-height: 19px; color: var(--ink-muted); }
  .card--blank { border-style: dashed; justify-content: center; }
  .fix { align-self: flex-start; }
  .chain { display: flex; align-items: center; flex-wrap: wrap; gap: 4px; }
  .chain :global(> svg) { width: 14px; height: 14px; color: var(--ink-subtle); }
</style>
