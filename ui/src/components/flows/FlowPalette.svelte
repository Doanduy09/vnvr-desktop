<script lang="ts" module>
  import type { FlowCfg, FlowNodeType } from '../../core/index.ts';
  /** A block that can be added. */
  export interface Pick {
    key: string;
    type: FlowNodeType;
    cfg: FlowCfg;
  }
</script>

<script lang="ts">
  // The blocks to choose from: beside the canvas (drag or click), or in the
  // window that "+" opens (click).
  import type { Component } from 'svelte';
  import { t } from '../../lib/i18n.svelte.ts';
  import { app } from '../../lib/app.svelte.ts';
  import { flows } from '../../lib/flows/flows.svelte.ts';
  import { SHAPES } from '../../lib/flows/graph.ts';
  import { GROUPS, groupHint, groupLabel, groupOf, iconOf, thingLabel, thingsOf, toneOf, typeLabel, type Group } from '../../lib/flows/blocks.ts';
  import FlowIcon from './FlowIcon.svelte';
  import Search from '@lucide/svelte/icons/search';
  import Plus from '@lucide/svelte/icons/plus';

  interface Props {
    /** Only blocks that may stand there: right after Start, or further down. */
    place?: 'first' | 'later';
    /** A press on a block; the page follows the drag. */
    ondown?: (p: Pick, e: PointerEvent) => void;
    onpick: (p: Pick) => void;
  }
  let { place, ondown, onpick }: Props = $props();

  let q = $state('');
  const norm = (s: string) => s.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/đ/g, 'd');
  interface Item extends Pick {
    name: string;
    icon: Component<any>;
    group: Group;
    note: string;
  }
  const items = $derived.by((): Item[] => {
    const all: Item[] = [
      ...thingsOf(flows.data).map((x) => ({ key: `see:${x.cls}`, type: 'see' as const, cfg: { class: x.cls }, name: thingLabel(x.cls), icon: iconOf({ type: 'see', cfg: { class: x.cls } }), group: 'see' as const, note: x.model.name })),
      ...(Object.keys(SHAPES) as FlowNodeType[]).filter((k) => k !== 'start' && k !== 'see').map((k) => ({ key: k, type: k, cfg: {}, name: typeLabel(k), icon: iconOf({ type: k, cfg: {} }), group: groupOf(k), note: '' })),
    ];
    return all.filter((x) => {
      const s = SHAPES[x.type];
      if (place === 'first' ? !s.event : place === 'later' ? s.event && !s.check : false) return false;
      return !q.trim() || norm(`${x.name} ${x.note} ${groupLabel(x.group)}`).includes(norm(q.trim()));
    });
  });
</script>

<label class="fp-search"><Search aria-hidden="true" /><input bind:value={q} placeholder={t('Find a block')} aria-label={t('Find a block')} /></label>
<div class="fp-list" class:fp-list--wide={!ondown}>
  {#each GROUPS as g (g)}
    {@const l = items.filter((x) => x.group === g)}
    {#if l.length}
      <h4>{groupLabel(g)}</h4>
      {#if groupHint(g)}<p>{groupHint(g)}</p>{/if}
      <div class="fp-group">
        {#each l as p (p.key)}
          <button type="button" class="fp-item" class:fp-item--drag={!!ondown} title={p.note || undefined} onpointerdown={(e) => ondown?.(p, e)} onclick={(e) => (!ondown || e.detail === 0) && onpick(p)}>
            <FlowIcon icon={p.icon} tone={toneOf(p.type)} small /><span>{p.name}</span>
          </button>
        {/each}
        {#if g === 'see' && !q}<button type="button" class="fp-more" onclick={() => app.follow(() => app.openSettings('ai'))}><Plus />{t('Add another model')}</button>{/if}
      </div>
    {/if}
  {/each}
  {#if !items.length}<p>{t('No such block.')}</p>{/if}
</div>

<style>
  .fp-search { display: flex; align-items: center; gap: var(--space-2); height: 34px; padding: 0 10px; border: 1px solid var(--line-200); border-radius: var(--radius-md); background: var(--bg-000); flex: none; }
  .fp-search:focus-within { outline: 2px solid var(--focus); border-color: var(--focus); }
  .fp-search :global(svg) { width: 16px; height: 16px; flex: none; color: var(--ink-muted); }
  .fp-search input { flex: 1; min-width: 0; border: 0; outline: 0; background: none; color: inherit; font: inherit; font-size: 13px; }
  .fp-list { flex: 1; min-height: 0; overflow: auto; margin: 0 -6px; padding: 0 6px; }
  h4 { margin: 14px 0 4px; font-size: 13px; line-height: 18px; font-weight: 600; }
  h4:first-child { margin-top: 4px; }
  p { margin: 0 0 4px; font-size: 12px; line-height: 17px; color: var(--ink-muted); }
  .fp-item, .fp-more { display: flex; align-items: center; gap: 10px; width: 100%; padding: 6px; border: 1px solid transparent; background: none; border-radius: var(--radius-md); text-align: left; font: inherit; font-size: 13px; line-height: 18px; color: inherit; cursor: pointer; user-select: none; -webkit-user-select: none; }
  .fp-item--drag { cursor: grab; }
  .fp-item:hover { background: var(--bg-200); border-color: var(--line-100); }
  .fp-more { color: var(--brand); }
  .fp-more :global(svg) { width: 16px; height: 16px; margin: 0 6px; }
  .fp-list--wide .fp-group { display: grid; grid-template-columns: repeat(auto-fill, minmax(210px, 1fr)); gap: 2px var(--space-2); }
</style>
