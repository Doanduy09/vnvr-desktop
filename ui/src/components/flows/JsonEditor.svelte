<script lang="ts">
  // A field for JSON: coloured, says in which line a mistake is, and tidies.
  import { t } from '../../lib/i18n.svelte.ts';
  import { jsonBits, jsonError, tidyJson, type JsonErrorCode, type Known } from '../../lib/flows/json.ts';
  import Braces from '@lucide/svelte/icons/braces';
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  interface Props {
    label: string;
    value: string;
    placeholder?: string;
    /** The {…} that are values to fill in; none when left out. */
    known?: Known;
    onchange: (s: string) => void;
    onfocus?: (e: FocusEvent & { currentTarget: HTMLTextAreaElement }) => void;
    onblur?: () => void;
  }
  let { label, value, placeholder = '', known = () => false, onchange, onfocus, onblur }: Props = $props();
  const id = `json-${Math.random().toString(36).slice(2, 8)}`;
  const err = $derived(jsonError(value, known));
  const bits = $derived(jsonBits(value, known));
  let el: HTMLTextAreaElement;

  const why = (c: JsonErrorCode): string => {
    switch (c) {
      case 'quote':
        return t('a closing double quote is missing');
      case 'escape':
        return t('a backslash is in the wrong place');
      case 'value':
        return t('a value is expected here; text stands between double quotes');
      case 'name':
        return t('a name between double quotes is expected here');
      case 'colon':
        return t('a colon is missing after the name');
      case 'comma':
        return t('a comma is missing before this');
      case 'extra_comma':
        return t('there is a comma too many');
      case 'after':
        return t('there is something after the end');
      default:
        return t('a closing bracket is missing or does not match');
    }
  };
  function goTo() {
    el.focus();
    el.setSelectionRange(err!.at, Math.min(err!.at + 1, value.length));
  }
  function key(e: KeyboardEvent) {
    if (e.key !== 'Enter' || e.isComposing || e.shiftKey) return;
    // The next line begins where this one does.
    const i = el.selectionStart, line = value.slice(value.lastIndexOf('\n', i - 1) + 1, i), pad = /^\s*/.exec(line)![0] + (/[{[]\s*$/.test(line) ? '  ' : '');
    if (!pad) return;
    e.preventDefault();
    el.setRangeText(`\n${pad}`, i, el.selectionEnd, 'end');
    onchange(el.value);
  }
</script>

<div class="je" class:je--bad={err && err.code !== 'empty'}>
  <div class="je__in">
    <pre aria-hidden="true">{#each bits as b, i (i)}<span class={b.kind}>{b.s}</span>{/each}{'\n'}</pre>
    <textarea bind:this={el} spellcheck="false" autocapitalize="off" autocomplete="off" maxlength="20000" aria-label={label} aria-describedby={id} aria-invalid={!!err && err.code !== 'empty'} {placeholder} {value} oninput={(e) => onchange(e.currentTarget.value)} onkeydown={key} {onfocus} {onblur}></textarea>
  </div>
  <div class="je__foot" {id}>
    {#if !err}<span class="ok"><CircleCheck />{t('Valid JSON')}</span>
    {:else if err.code === 'empty'}<span>{t('Nothing written yet')}</span>
    {:else}<button type="button" class="bad" onclick={goTo}><TriangleAlert /><span>{t('Line {n}: {why}', { n: err.line, why: why(err.code) })}</span></button>{/if}
    <button type="button" class="tidy" disabled={!!err} onclick={() => onchange(tidyJson(value, known))}><Braces />Format</button>
  </div>
</div>

<style>
  .je { border: 1px solid var(--line-200); border-radius: var(--radius-md); background: var(--bg-100); overflow: hidden; }
  .je:focus-within { border-color: var(--brand); }
  .je--bad { border-color: var(--warn); }
  .je__in { display: grid; max-height: 320px; overflow: auto; }
  pre, textarea { grid-area: 1 / 1; min-height: 132px; margin: 0; padding: 10px; border: 0; box-sizing: border-box; width: 100%; font-family: var(--font-mono); font-size: 12px; line-height: 19px; letter-spacing: 0; tab-size: 2; white-space: pre-wrap; overflow-wrap: anywhere; font-variant-ligatures: none; }
  pre { pointer-events: none; color: var(--ink); }
  textarea { resize: none; overflow: hidden; background: transparent; color: transparent; caret-color: var(--ink); outline: none; }
  textarea::placeholder { color: var(--ink-muted); }
  .name { color: var(--brand); }
  .value { color: var(--warn); }
  .text { color: var(--ok); }
  .mark { color: var(--ink-muted); }
  .token { border-radius: 3px; background: var(--brand-soft); color: var(--brand); }
  .bad { color: var(--danger); }
  .je__foot { display: flex; align-items: center; justify-content: space-between; gap: var(--space-2); padding: 5px 6px 5px 10px; border-top: 1px solid var(--line-100); background: var(--bg-200); color: var(--ink-muted); font-size: 12px; line-height: 17px; }
  .je__foot > :first-child { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .je__foot .ok { color: var(--ok); }
  .je__foot button { border: 0; background: none; font: inherit; text-align: left; cursor: pointer; }
  .je__foot button.bad { padding: 0; color: var(--warn); }
  .tidy { display: inline-flex; align-items: center; gap: 5px; flex: none; padding: 3px 8px; border-radius: 99px; color: var(--ink); }
  .tidy:hover:not(:disabled) { background: var(--bg-300); }
  .tidy:disabled { opacity: 0.5; cursor: default; }
  .je :global(svg) { width: 14px; height: 14px; flex: none; }
</style>
