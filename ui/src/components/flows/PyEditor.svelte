<script lang="ts">
  // A field for Python: coloured, with line numbers; Tab goes in, Shift+Tab out.
  import { MAX_CODE, pyBits } from '../../lib/flows/python.ts';
  interface Props {
    value: string;
    readonly?: boolean;
    onchange?: (s: string) => void;
    onblur?: () => void;
  }
  let { value, readonly = false, onchange, onblur }: Props = $props();
  const bits = $derived(pyBits(value));
  const lines = $derived(value.split('\n').length);
  let el = $state<HTMLTextAreaElement>();
  const put = (s: string, from: number, to: number) => {
    el!.setRangeText(s, from, to, 'end');
    onchange?.(el!.value);
  };
  function key(e: KeyboardEvent) {
    if (!el || e.isComposing) return;
    const i = el.selectionStart, start = value.lastIndexOf('\n', i - 1) + 1, line = value.slice(start, i);
    // Escape, then Tab, leaves the field with the keyboard.
    if (e.key === 'Escape') return el.blur();
    if (e.key === 'Tab') {
      e.preventDefault();
      if (!e.shiftKey) return put('    ', i, el.selectionEnd);
      const pad = /^ {1,4}/.exec(value.slice(start))?.[0].length ?? 0;
      if (pad) {
        put('', start, start + pad);
        el.setSelectionRange(Math.max(start, i - pad), Math.max(start, i - pad));
      }
    } else if (e.key === 'Enter' && !e.shiftKey) {
      const pad = /^\s*/.exec(line)![0] + (/:\s*(#.*)?$/.test(line) ? '    ' : '');
      if (!pad) return;
      e.preventDefault();
      put(`\n${pad}`, i, el.selectionEnd);
    }
  }
</script>

<div class="py" class:py--ro={readonly}>
  <pre class="no" aria-hidden="true">{Array.from({ length: lines }, (_, i) => i + 1).join('\n')}</pre>
  <div class="in">
    <pre aria-hidden={!readonly}>{#each bits as b, i (i)}<span class={b.kind}>{b.s}</span>{/each}{'\n'}</pre>
    {#if !readonly}<textarea bind:this={el} aria-label="Code" spellcheck="false" autocapitalize="off" autocomplete="off" wrap="off" maxlength={MAX_CODE} {value} oninput={(e) => onchange?.(e.currentTarget.value)} onkeydown={key} {onblur}></textarea>{/if}
  </div>
</div>

<style>
  .py { display: flex; flex: none; max-height: 420px; overflow: auto; border: 1px solid var(--line-200); border-radius: var(--radius-md); background: var(--bg-100); }
  .py:focus-within { border-color: var(--brand); }
  .py--ro { max-height: 300px; }
  pre, textarea { margin: 0; padding: 10px; border: 0; font-family: var(--font-mono); font-size: 12px; line-height: 19px; letter-spacing: 0; tab-size: 4; white-space: pre; font-variant-ligatures: none; }
  .no { position: sticky; left: 0; z-index: 1; flex: none; padding-right: 8px; border-right: 1px solid var(--line-100); background: var(--bg-200); color: var(--ink-muted); text-align: right; user-select: none; }
  .in { display: grid; flex: 1 0 auto; min-height: 190px; }
  .py--ro .in { min-height: 0; }
  .in > * { grid-area: 1 / 1; }
  .in pre { pointer-events: none; color: var(--ink); }
  .py--ro .in pre { pointer-events: auto; }
  textarea { width: 100%; box-sizing: border-box; resize: none; overflow: hidden; background: transparent; color: transparent; caret-color: var(--ink); outline: none; }
  .word { color: var(--brand); }
  .name { font-weight: 600; }
  .text { color: var(--ok); }
  .num { color: var(--warn); }
  .note { color: var(--ink-muted); }
</style>
