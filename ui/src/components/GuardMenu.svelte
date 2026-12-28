<script module lang="ts">
  import type { GuardLayer } from '../lib/guard.svelte.ts';

  export interface GuardChoice {
    id: GuardLayer;
    label: string;
    /** Why it cannot be chosen ('' : it can), and where to change that. */
    no: string;
    go?: () => void;
  }
</script>

<script lang="ts">
  // The Monitoring switch of the Live page; the name beside it opens what to show.
  import type { Snippet } from 'svelte';
  import ChevronDown from '@lucide/svelte/icons/chevron-down';
  import { t } from '../lib/i18n.svelte.ts';
  import { guard } from '../lib/guard.svelte.ts';

  interface Props {
    choices: GuardChoice[];
    /** Said under the counting lines. */
    warn?: string;
    more?: Snippet<[close: () => void]>;
  }
  let { choices, warn = '', more }: Props = $props();
  const id = $props.id();

  /** The one reason all choices share, said only once. */
  const allNo = $derived(choices.length && choices.every((c) => c.no && c.no === choices[0].no) ? choices[0] : undefined);

  let button = $state<HTMLButtonElement>();
  let pop = $state<HTMLDivElement>();
  const close = () => pop?.hidePopover();
  /** Under the button, kept inside the window. */
  function place(e: ToggleEvent) {
    if (e.newState !== 'open' || !button || !pop) return;
    const b = button.getBoundingClientRect();
    pop.style.left = `${Math.max(8, Math.min(b.left, window.innerWidth - pop.offsetWidth - 8))}px`;
    pop.style.top = `${Math.max(8, Math.min(b.bottom + 6, window.innerHeight - pop.offsetHeight - 8))}px`;
  }
</script>

<div class="gm">
  <label class="vn-switch">
    <input type="checkbox" role="switch" bind:checked={guard.on} aria-label={t('Monitoring')} />
    <span class="vn-switch__track"></span>
  </label>
  <button bind:this={button} class="vn-btn vn-btn--sm vn-btn--ghost gm-more" popovertarget="{id}-pop" aria-haspopup="dialog" title={t('What to show')}>{t('Monitoring')}<ChevronDown /></button>
  <div id="{id}-pop" bind:this={pop} class="gm-pop" popover="auto" role="dialog" aria-label={t('What to show')} ontoggle={place}>
    <b>{t('What to show')}</b>
    <ul>
      {#each choices as c (c.id)}
        <li>
          <label class="gm-row" class:gm-row--no={!!c.no}>
            <input type="checkbox" checked={!c.no && guard[c.id]} disabled={!!c.no} onchange={(e) => (guard[c.id] = e.currentTarget.checked)} />
            <span>{c.label}</span>
          </label>
          {#if c.id === 'count' && !c.no && warn}<p class="gm-note gm-note--warn">{warn}</p>{/if}
          {#if c.no && !allNo}<p class="gm-note">{c.no}{#if c.go}{' '}<button class="gm-link" onclick={c.go}>{t('Set up')}</button>{/if}</p>{/if}
        </li>
      {/each}
    </ul>
    {#if allNo}<p class="gm-note gm-note--all">{allNo.no}{#if allNo.go}{' '}<button class="gm-link" onclick={allNo.go}>{t('Set up')}</button>{/if}</p>{/if}
    {@render more?.(close)}
  </div>
</div>

<style>
  .gm { display: flex; align-items: center; gap: var(--space-2); }
  .gm-more { padding-inline: 4px; gap: 4px; margin-left: calc(-1 * var(--space-1)); }
  .gm-pop { position: fixed; margin: 0; width: 260px; max-height: calc(100vh - 16px); overflow-y: auto; padding: var(--space-3); border: 1px solid var(--line-100); border-radius: var(--radius-md); background: var(--bg-100); color: var(--ink); font-size: 13px; box-shadow: 0 8px 24px rgb(0 0 0 / 0.35); }
  .gm-pop ul { list-style: none; margin: var(--space-2) 0 0; padding: var(--space-2) 0 0; border-top: 1px solid var(--line-100); display: flex; flex-direction: column; gap: var(--space-2); }
  .gm-row { display: flex; align-items: center; gap: var(--space-2); cursor: pointer; }
  .gm-row--no { color: var(--ink-muted); cursor: default; }
  .gm-note { margin: 2px 0 0 22px; font-size: 11px; color: var(--ink-muted); }
  .gm-note--warn { color: var(--warn, #d97706); }
  .gm-note--all { margin: var(--space-2) 0 0; }
  .gm-link { padding: 0; border: 0; background: none; color: var(--brand); font: inherit; text-decoration: underline; cursor: pointer; }
</style>
