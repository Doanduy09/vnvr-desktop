<script lang="ts">
  // A number the user is free to choose: typed in, with the usual ones to
  // click below. A length of time also has its unit and is kept in seconds.
  import { t } from '../../lib/i18n.svelte.ts';
  import { readNumber, unitOf } from '../../lib/flows/numbers.ts';

  interface Props {
    id: string;
    label: string;
    value: number;
    onchange: (v: number) => void;
    /** Seconds, minutes, hours or days. */
    time?: boolean;
    /** Written after a number that is not a time. */
    suffix?: string;
    min?: number;
    max?: number;
    usual?: [value: number, label: string][];
    hint?: string;
  }
  let { id, label, value, onchange, time = false, suffix = '', min = 0, max = Infinity, usual = [], hint = '' }: Props = $props();

  // svelte-ignore state_referenced_locally
  let unit = $state(time ? unitOf(value) : 1);
  let typed = $state<string | null>(null);
  // svelte-ignore state_referenced_locally
  let mine = value;
  // Changed from outside (a usual one, undo): shown in its own unit.
  $effect(() => {
    if (value === mine) return;
    mine = value;
    typed = null;
    if (time) unit = unitOf(value);
  });
  const units = $derived<[number, string][]>([[1, t('seconds', { context: 'unit' })], [60, t('minutes', { context: 'unit' })], [3600, t('hours', { context: 'unit' })], [86400, t('days', { context: 'unit' })]]);
  const text = $derived(typed ?? String(+(value / unit).toFixed(4)));
  const wrong = $derived(typed !== null && readNumber(typed, unit, min, max) === null);

  function read(s: string, u = unit) {
    typed = s;
    const v = readNumber(s, u, min, max);
    if (v === null || v === value) return;
    mine = v;
    onchange(v);
  }
</script>

<div class="vn-field">
  <label for={id}>{label}</label>
  <div class="num">
    <input {id} class="vn-input" inputmode="decimal" autocomplete="off" aria-invalid={wrong} value={text} oninput={(e) => read(e.currentTarget.value)} onblur={() => wrong || (typed = null)} />
    {#if time}
      <select class="vn-input" aria-label={t('Unit')} value={String(unit)} onchange={(e) => { const s = text; unit = Number(e.currentTarget.value); read(s); }}>
        {#each units as [n, l] (n)}<option value={String(n)}>{l}</option>{/each}
      </select>
    {:else if suffix}<span>{suffix}</span>{/if}
  </div>
  {#if wrong}<span class="vn-field__help num__bad" role="alert">{Number.isFinite(max) ? t('Enter a number from {min} to {max}.', { min, max }) : min > 0 ? t('Enter a number greater than 0.') : t('Enter a number, 0 or more.')}</span>{/if}
  {#if usual.length}
    <div class="num__usual">
      {#each usual as [v, l] (v)}<button type="button" aria-pressed={v === value} onclick={() => { typed = null; if (time) unit = unitOf(v); mine = v; if (v !== value) onchange(v); }}>{l}</button>{/each}
    </div>
  {/if}
  {#if hint}<span class="vn-field__help">{hint}</span>{/if}
</div>

<style>
  label { font-size: 13px; font-weight: 600; line-height: 18px; }
  .num { display: flex; align-items: center; gap: var(--space-2); }
  .num .vn-input { height: 36px; font-size: 13px; }
  .num input { flex: 1; min-width: 0; }
  .num select { flex: 0 0 104px; width: 104px; }
  .num input[aria-invalid='true'] { border-color: var(--danger); }
  .num span { font-size: 13px; color: var(--ink-muted); }
  .num__bad { color: var(--danger); }
  .num__usual { display: flex; flex-wrap: wrap; gap: 6px; }
  .num__usual button { border: 1px solid var(--line-100); background: var(--bg-200); color: var(--ink); border-radius: 99px; padding: 2px 10px; font: inherit; font-size: 12px; line-height: 18px; cursor: pointer; }
  .num__usual button:hover { border-color: var(--brand); }
  .num__usual button[aria-pressed='true'] { background: var(--brand-soft); border-color: var(--brand); color: var(--brand); }
</style>
