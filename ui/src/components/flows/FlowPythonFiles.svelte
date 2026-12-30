<script lang="ts">
  // The files of a project from GitHub, to be read.
  import type { PythonProject } from '../../core/index.ts';
  import { t, currentLanguage } from '../../lib/i18n.svelte.ts';
  import PyEditor from './PyEditor.svelte';

  let { project }: { project: PythonProject } = $props();
  const files = $derived([...project.files].sort((a, b) => Number(!!a.out) - Number(!!b.out) || Number(b.path.endsWith('.py')) - Number(a.path.endsWith('.py')) || (a.path < b.path ? -1 : 1)));
  let chosen = $state('');
  const file = $derived(files.find((f) => f.path === chosen) ?? files.find((f) => f.path === project.file) ?? files[0]);
  const code = $derived(files.filter((f) => f.path.endsWith('.py') && !f.out).length);
  const out = $derived(files.filter((f) => f.out).length);
  const size = (n: number) => (n < 1e6 ? t('{n} KB', { n: Math.max(1, Math.round(n / 1000)).toLocaleString(currentLanguage()) }) : t('{n} MB', { n: Math.round(n / 1e6).toLocaleString(currentLanguage()) }));
</script>

<p>{t('{count, plural, one {# file} other {# files}}', { count: files.length })} · {t('{count} with Python code', { count: code })}{#if out}{' · '}{t('{count} left out', { count: out })}{/if}</p>
<div class="files">
  <ul>
    {#each files as f (f.path)}
      <li><button type="button" aria-pressed={f === file} class:out={f.out} onclick={() => (chosen = f.path)}><code>{f.path}</code><small>{f.out ? t('Left out') : size(f.size)}</small></button></li>
    {/each}
  </ul>
  <div class="text">
    {#if !file}<p>{t('The project is empty.')}</p>
    {:else if file.out}<p>{t('Not brought in: a link, or code nobody can read here, such as machine code or compiled Python.')}</p>
    {:else if file.text === undefined && file.size}<p>{t('This file is too large to show here or is not text.')}</p>
    {:else if file.path.endsWith('.py')}<PyEditor value={file.text ?? ''} readonly />
    {:else}<pre>{file.text}</pre>{/if}
  </div>
</div>

<style>
  p { margin: 0; color: var(--ink-muted); font-size: 13px; line-height: 19px; }
  .files { display: grid; grid-template-columns: minmax(180px, 1fr) minmax(0, 2.4fr); gap: 12px; }
  ul { margin: 0; padding: 4px; max-height: 300px; overflow: auto; list-style: none; border: 1px solid var(--line-200); border-radius: var(--radius-md); }
  li button { display: flex; align-items: center; justify-content: space-between; gap: 8px; width: 100%; padding: 5px 8px; border: 0; border-radius: var(--radius-sm); background: none; color: var(--ink); font: inherit; text-align: left; cursor: pointer; }
  li button:hover { background: var(--bg-200); }
  li button[aria-pressed='true'] { background: var(--brand-soft); }
  li code { min-width: 0; font-family: var(--font-mono); font-size: 12px; line-height: 17px; overflow-wrap: anywhere; }
  li small { flex: none; color: var(--ink-muted); font-size: 12px; }
  .out code { color: var(--ink-muted); }
  .text { min-width: 0; }
  pre { margin: 0; padding: 10px; max-height: 300px; box-sizing: border-box; overflow: auto; border: 1px solid var(--line-200); border-radius: var(--radius-md); background: var(--bg-100); font-family: var(--font-mono); font-size: 12px; line-height: 19px; white-space: pre-wrap; overflow-wrap: anywhere; }
  @media (max-width: 700px) { .files { grid-template-columns: minmax(0, 1fr); } ul { max-height: 160px; } }
</style>
