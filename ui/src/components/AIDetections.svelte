<script lang="ts">
  // What one camera detects, one row for each AI at work: people and vehicles
  // with the default model to begin with, then whatever the user adds.
  import { t } from '../lib/i18n.svelte.ts';
  import { modelName } from '../lib/ai-text.ts';
  import { classLabel } from '../lib/event-labels.ts';
  import { areasOf } from '../lib/zones.ts';
  import { classesOf, MAX_MODELS, usesOf } from '../lib/ai-models.ts';
  import { kindsOf, tidyKinds, withModels, type Chosen } from '../lib/ai-detect.ts';
  import { answerLabel, everyLabel } from '../lib/ai-cloud.ts';
  import { schedulePreset, scheduleLabel } from '../lib/ai-rules.ts';
  import type { AICloud, AICloudCheck, AICloudCheckState, AIDetector, Zone } from '../core/index.ts';
  import CloudIcon from '@lucide/svelte/icons/cloud';
  import Pencil from '@lucide/svelte/icons/pencil';
  import Plus from '@lucide/svelte/icons/plus';
  import RectangleEllipsis from '@lucide/svelte/icons/rectangle-ellipsis';
  import ScanEye from '@lucide/svelte/icons/scan-eye';
  import Trash from '@lucide/svelte/icons/trash';

  interface Props {
    chosen: Chosen;
    zones: Zone[];
    detectors: AIDetector[];
    /** The computer's default detector. */
    active: string;
    /** The built-in model file that runs. */
    model?: string;
    plates: boolean;
    checks: AICloudCheck[];
    /** Services, and the last answers of saved checks. */
    cloud: AICloud | null;
    /** The camera's saved checks, whose answers count. */
    saved: AICloudCheckState[];
    onchange: (c: Chosen) => void;
    onplates: (on: boolean) => void;
    onchecks: (c: AICloudCheck[]) => void;
    onedit: (c: AICloudCheck) => void;
    onadd: () => void;
    onzones: () => void;
  }
  let { chosen, zones, detectors, active, model, plates, checks, cloud, saved, onchange, onplates, onchecks, onedit, onadd, onzones }: Props = $props();

  const uses = $derived(usesOf(chosen.models, active, zones));
  const areas = $derived(areasOf(zones));
  const find = (id: string) => detectors.find((d) => d.id === id);
  const nameOf = (id: string) => { const d = find(id); return d ? modelName(d, model) : id; };
  const on = (k: string) => !chosen.kinds.length || chosen.kinds.includes(k);
  const free = (id: string) => detectors.filter((d) => d.id === id || (!d.error && !uses.some((u) => u.id === d.id)));

  function toggle(k: string) {
    const classes = classesOf(chosen.models, active, detectors);
    const all = uses.flatMap((u) => kindsOf(find(u.id)));
    const cur = chosen.kinds.length ? chosen.kinds : all;
    onchange({ models: chosen.models, kinds: on(k) ? (cur.length > 1 ? cur.filter((x) => x !== k) : cur) : tidyKinds([...cur, k], classes) });
  }
  const swap = (id: string, to: string) => onchange(withModels(chosen, uses.map((u) => (u.id === id ? { ...u, id: to } : u)), active, detectors));
  /** What only this model found goes with it; if nothing is left, the rest reports everything. */
  const remove = (id: string) => onchange(withModels(chosen, uses.filter((u) => u.id !== id), active, detectors));
  function place(id: string, zone: string, yes: boolean) {
    const u = uses.find((x) => x.id === id)!;
    const ids = zone === '' ? [] : areas.map((a) => a.id).filter((a) => (a === zone ? yes : u.zones.includes(a)));
    onchange({ kinds: chosen.kinds, models: uses.map((x) => (x.id === id ? { ...x, zones: ids } : x)) });
  }
  const serviceName = (id: string) => cloud?.services.find((s) => s.id === id)?.name ?? id;
  const zoneName = (id: string) => { const i = areas.findIndex((z) => z.id === id); return i < 0 ? t('A zone that is gone') : areas[i]!.name || t('Zone {n}', { n: i + 1 }); };
  /** The last answer, unless the question was changed since. */
  const state = (c: AICloudCheck) => saved.find((s) => s.id === c.id && s.question === c.question && s.service === c.service && s.enabled);
</script>

<ul class="dt">
  {#each uses as u (u.id)}
    {@const d = find(u.id)}
    <li>
      <ScanEye />
      <div class="dt-main">
        {#if !d}<b>{u.id}</b><span class="dt-bad">{t('This model is no longer on this computer.')}</span>
        {:else}
          <div class="dt-chips" role="group" aria-label={t('What {name} reports', { name: nameOf(u.id) })}>
            {#each kindsOf(d) as k (k)}<button type="button" class="dt-chip" aria-pressed={on(k)} onclick={() => toggle(k)}>{classLabel(k)}</button>{/each}
          </div>
          {#if d.error}<span class="dt-bad">{t(d.error)}</span>{/if}
        {/if}
        <div class="dt-how">
          <label><span>{t('Model')}</span>
            <select class="vn-input" value={u.id} onchange={(e) => swap(u.id, e.currentTarget.value)}>
              {#if !d}<option value={u.id}>{u.id}</option>{/if}
              {#each free(u.id) as x (x.id)}<option value={x.id}>{x.id === active ? t('{name}, default', { name: nameOf(x.id) }) : nameOf(x.id)}</option>{/each}
            </select></label>
          <div class="dt-where" role="group" aria-label={t('Where {name} looks', { name: nameOf(u.id) })}>
            {#if areas.length}
              <label><input type="checkbox" checked={!u.zones.length} disabled={!u.zones.length} onchange={() => place(u.id, '', true)} /><span>{t('Whole picture')}</span></label>
              {#each areas as z (z.id)}<label><input type="checkbox" checked={u.zones.includes(z.id)} onchange={(e) => place(u.id, z.id, e.currentTarget.checked)} /><span>{zoneName(z.id)}</span></label>{/each}
            {:else}
              <span>{t('Whole picture')}</span><button type="button" class="dt-link" onclick={onzones}>{t('Only part of it')}</button>
            {/if}
          </div>
        </div>
      </div>
      {#if uses.length > 1}<button type="button" class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Remove {name} from this camera', { name: nameOf(u.id) })} title={t('Remove {name} from this camera', { name: nameOf(u.id) })} onclick={() => remove(u.id)}><Trash /></button>{/if}
    </li>
  {/each}
  {#if plates}
    <li>
      <RectangleEllipsis />
      <div class="dt-main"><b>{t('Licence plates')}</b><span>{t('On: vehicles’ plates are read and can be searched in Playback.')}</span></div>
      <button type="button" class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Stop reading plates')} title={t('Stop reading plates')} onclick={() => onplates(false)}><Trash /></button>
    </li>
  {/if}
  {#each checks as c (c.id)}
    {@const s = state(c)}
    <li>
      <CloudIcon />
      <div class="dt-main">
        <span class="dt-title"><b>{c.name}</b>
          {#if !c.enabled}<span class="vn-badge">{t('Off')}</span>
          {:else if s?.error}<span class="vn-badge vn-badge--danger">{t('Problem')}</span>
          {:else}<span class="vn-badge {s?.answer === 'yes' ? 'vn-badge--warn' : ''}">{answerLabel(s?.answer)}</span>{/if}</span>
        <span>{serviceName(c.service)} · {everyLabel(c.every)} · {scheduleLabel(schedulePreset(c.schedule))} · {c.zone ? zoneName(c.zone) : t('Whole picture')}</span>
        {#if s?.error}<span class="dt-bad">{t(s.error, s.data)}</span>{:else if s?.reason}<span>{new Date(s.lastAt!).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}: {s.reason}</span>{/if}
      </div>
      <div class="dt-act">
        {#if c.enabled}<button type="button" class="vn-btn vn-btn--ghost" onclick={() => onchecks(checks.map((x) => (x.id === c.id ? { ...x, enabled: false } : x)))}>{t('Turn off')}</button>
        {:else}<button type="button" class="vn-btn vn-btn--soft" onclick={() => onedit({ ...c, enabled: true })}>{t('Turn on')}</button>{/if}
        <button type="button" class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Change {name}', { name: c.name })} title={t('Change {name}', { name: c.name })} onclick={() => onedit(c)}><Pencil /></button>
        <button type="button" class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Remove {name}', { name: c.name })} title={t('Remove {name}', { name: c.name })} onclick={() => onchecks(checks.filter((x) => x.id !== c.id))}><Trash /></button>
      </div>
    </li>
  {/each}
</ul>
<div><button type="button" class="vn-btn vn-btn--primary" onclick={onadd}><Plus />{t('Detect something else')}</button></div>
{#if uses.length > 1}<span class="dt-note">{t('{count} models run at the same time: this camera counts as {count} cameras for what this computer can handle.', { count: uses.length })}{uses.length >= MAX_MODELS ? ` ${t('A camera can use up to {max} models.', { max: MAX_MODELS })}` : ''}</span>{/if}

<style>
  .dt { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--space-2); }
  .dt li { display: grid; grid-template-columns: 20px minmax(0, 1fr) auto; align-items: center; gap: var(--space-3); padding: var(--space-3) var(--space-4); border: 1px solid var(--line-100); border-radius: var(--radius-md); }
  .dt li > :global(svg) { width: 20px; height: 20px; color: var(--brand); }
  .dt-main { display: flex; flex-direction: column; gap: var(--space-2); font-size: 13px; line-height: 18px; color: var(--ink-muted); }
  .dt-main b { font-size: 14px; font-weight: 500; color: var(--ink); }
  .dt-title, .dt-act { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-2); }
  .dt-chips { display: flex; flex-wrap: wrap; gap: var(--space-2); }
  .dt-chip { height: 28px; padding: 0 var(--space-3); border: 1px solid var(--line-200); border-radius: var(--radius-full); background: none; color: var(--ink-muted); font: inherit; font-size: 13px; cursor: pointer; }
  .dt-chip:hover { background: var(--bg-200); }
  .dt-chip:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .dt-chip[aria-pressed='true'] { border-color: var(--brand); background: var(--brand-soft); color: var(--brand); }
  .dt-how, .dt-where { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-4); }
  .dt-how label { display: inline-flex; align-items: center; gap: var(--space-2); }
  .dt-how label { min-width: 0; max-width: 100%; }
  .dt-how select { width: auto; min-width: 0; max-width: 100%; height: 32px; padding-block: 0; font-size: 13px; }
  .dt-where input { margin: 0; }
  .dt-link { padding: 0; border: 0; background: none; color: var(--brand); font: inherit; cursor: pointer; }
  .dt-link:hover { text-decoration: underline; }
  .dt-bad { color: var(--danger-ink, var(--danger)); }
  .dt-note { font-size: 13px; color: var(--ink-muted); }
  @media (max-width: 560px) { .dt li { grid-template-columns: minmax(0, 1fr) auto; } .dt li > :global(svg) { display: none; } }
</style>
