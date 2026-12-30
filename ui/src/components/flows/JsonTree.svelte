<script lang="ts">
  // An answer line by line; with onpick, each line can be chosen.
  import { t } from '../../lib/i18n.svelte.ts';
  import { MAX_ROWS, goodPath, jsonRows, tidyJson } from '../../lib/flows/json.ts';

  interface Props {
    text: string;
    label: string;
    /** The way chosen now. */
    picked?: string;
    onpick?: (path: string) => void;
  }
  let { text, label, picked, onpick }: Props = $props();
  const rows = $derived(jsonRows(text));
</script>

{#snippet line(r: NonNullable<typeof rows>[number])}
  <b>{r.name}</b>{#if r.value !== undefined}<span class:text={r.value.startsWith('"')}>{r.value}</span>{:else}<small>{`${r.count} ${r.list ? 'item' : 'field'}${r.count === 1 ? '' : 's'}`}</small>{/if}
{/snippet}

{#if rows?.length}
  <ul class="tree" aria-label={label}>
    {#each rows as r (r.path)}
      <li style:padding-left="{r.deep * 14}px">
        {#if onpick && goodPath(r.path)}<button type="button" title={r.path} aria-pressed={picked === r.path} onmousedown={(e) => e.preventDefault()} onclick={() => onpick(r.path)}>{@render line(r)}</button>{:else}<div>{@render line(r)}</div>{/if}
      </li>
    {/each}
  </ul>
  {#if rows.length >= MAX_ROWS}<p>{t('Only the first {n} lines are shown.', { n: MAX_ROWS })}</p>{/if}
{:else if text.trim()}
  <pre class="tree">{tidyJson(text)}</pre>
{:else}
  <p>{t('The answer is empty.')}</p>
{/if}

<style>
  .tree { list-style: none; margin: 0; padding: 6px; max-height: 260px; overflow: auto; border: 1px solid var(--line-100); border-radius: var(--radius-md); background: var(--bg-100); font-family: var(--font-mono); font-size: 12px; line-height: 18px; }
  pre.tree { padding: 8px 10px; white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; }
  button, li > div { display: flex; align-items: baseline; flex-wrap: wrap; column-gap: 8px; box-sizing: border-box; width: 100%; padding: 2px 6px; border: 0; border-radius: var(--radius-sm, 4px); background: none; color: var(--ink); font: inherit; text-align: left; }
  li > div { user-select: text; }
  li { box-sizing: border-box; }
  button { cursor: pointer; }
  button:hover, button[aria-pressed='true'] { background: var(--brand-soft); }
  b { font-weight: 600; color: var(--brand); overflow-wrap: anywhere; }
  span { min-width: 0; overflow-wrap: anywhere; color: var(--warn); }
  .text { color: var(--ok); }
  small { font: inherit; color: var(--ink-muted); }
  p { margin: 0; font-size: 13px; line-height: 18px; color: var(--ink-muted); }
</style>
