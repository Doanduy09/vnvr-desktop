<script lang="ts">
  // Brings a project from GitHub into a Python block, or a newer state of the
  // one it has. Nothing of it runs here; the block then asks to be confirmed.
  import type { FlowCfg, PythonProject } from '../../core/index.ts';
  import { t } from '../../lib/i18n.svelte.ts';
  import { app } from '../../lib/app.svelte.ts';
  import { aiErrorText } from '../../lib/ai-text.ts';
  import { callsOf, codeFor, fileChanges, joinPackages, namesOf, repoLink, shortCommit, type PyCall } from '../../lib/flows/project.ts';
  import Dialog from '../Dialog.svelte';
  import FlowPythonFiles from './FlowPythonFiles.svelte';
  import PyEditor from './PyEditor.svelte';
  import Download from '@lucide/svelte/icons/download';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';

  interface Props {
    cfg: FlowCfg;
    open: boolean;
    updating: boolean;
    onclose: () => void;
    onuse: (p: Partial<FlowCfg>) => void;
  }
  let { cfg, open, updating, onclose, onuse }: Props = $props();
  let url = $state('');
  let busy = $state(false);
  let error = $state('');
  let got = $state.raw<PythonProject | null>(null);
  let before = $state.raw<PythonProject | null>(null);
  let pick = $state('');
  let turn = 0;

  const calls = $derived(got ? callsOf(got.files, got.repo.dir) : []);
  const paths = $derived([...new Set(calls.map((c) => c.path))]);
  const label = (c: PyCall) => (c.fn ? `${c.fn}(${c.needs.map((n) => n.replace('=', '')).join(', ')})` : t('Run the file as a command'));
  const chosen = $derived(calls[Number(pick)]);
  const code = $derived(chosen ? codeFor(chosen, got!.repo.dir) : '');
  const changes = $derived(got && before ? fileChanges(before.files, got.files) : []);
  const same = $derived(!!got && !!before && got.repo.sum === before.repo.sum);

  async function fetch(link: string) {
    const n = ++turn;
    busy = true;
    error = '';
    got = null;
    try {
      const old = updating ? await app.core!.pythonFiles($state.snapshot(cfg)) : null;
      const p = await app.core!.fetchPython(cfg.key!, link);
      if (n !== turn) return;
      before = old;
      got = p;
      const l = callsOf(p.files, p.repo.dir), at = l.findIndex((c) => c.path === p.file);
      pick = l.length ? String(Math.max(0, at)) : '';
    } catch (e) {
      if (n === turn) error = aiErrorText(e);
    } finally {
      if (n === turn) busy = false;
    }
  }
  $effect(() => {
    if (!open) return;
    turn++;
    busy = false;
    error = '';
    got = before = null;
    if (updating && cfg.repo) void fetch(repoLink($state.snapshot(cfg.repo)));
  });
  function use() {
    const p: Partial<FlowCfg> = { repo: got!.repo };
    const packages = joinPackages(cfg.packages, got!.packages);
    if (packages.length) p.packages = packages;
    if (!updating && chosen) {
      p.code = code;
      const mine = cfg.fields ?? [];
      p.fields = [...mine, ...namesOf(chosen).filter((n) => !mine.some((f) => f.name === n)).map((name) => ({ name, value: '' }))].slice(0, 50);
    }
    onuse(p);
  }
  const how = { new: () => t('New file'), gone: () => t('File removed'), changed: () => t('Changed') };
</script>

<Dialog {open} size={got && !same ? 'lg' : 'md'} title={updating ? t('Look for a new version') : t('Bring in a project from GitHub')} persistent onclose={() => { turn++; onclose(); }}>
  {#if !updating}
    <form class="vn-field" onsubmit={(e) => { e.preventDefault(); if (url.trim() && !busy) void fetch(url); }}>
      <label for="py-repo">URL</label>
      <div class="ask">
        <input id="py-repo" class="vn-input vn-input--mono" autocomplete="off" spellcheck="false" maxlength="600" placeholder="https://github.com/owner/project" bind:value={url} />
        <button class="vn-btn vn-btn--soft" disabled={!url.trim() || busy}><Download />{t('Download to look')}</button>
      </div>
      <span class="vn-field__help">{t('The address of a branch, tag, folder or file works too. VNVR only downloads and shows the files; nothing runs yet.')}</span>
    </form>
  {/if}
  {#if busy}<p class="row"><LoaderCircle class="app-spin" /><span>{t('Downloading from GitHub')}</span></p>{/if}
  {#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
  {#if got && same}<p>{t('You already have the newest version.')}</p>
  {:else if got}
    <section>
      <h4>{got.repo.name} · commit {shortCommit(got.repo)}</h4>
      {#if before}
        {#if !changes.length}<p>{t('Only files that were left out changed.')}</p>{/if}
        {#each changes as c, i (c.path)}
          <details open={i < 3 && c.how === 'changed'}>
            <summary><code>{c.path}</code><small>{how[c.how]()}</small></summary>
            {#if c.lines.length}<pre>{#each c.lines as l, n (n)}<span class:add={l.kind === '+'} class:del={l.kind === '-'}>{l.kind} {l.s}{'\n'}</span>{/each}</pre>{/if}
          </details>
        {/each}
      {:else}<FlowPythonFiles project={got} />{/if}
    </section>
    {#if !updating}
      <div class="vn-field">
        <label for="py-call">{t('What the block runs')}</label>
        {#if calls.length}
          <select id="py-call" class="vn-input" bind:value={pick}>
            {#each paths as p (p)}<optgroup label={p}>{#each calls as c, i (i)}{#if c.path === p}<option value={String(i)}>{label(c)}</option>{/if}{/each}</optgroup>{/each}
          </select>
          <PyEditor value={code} readonly />
          <span class="vn-field__help">{t('This takes the place of the code in the block. You can change it there afterwards.')}{chosen && !chosen.fn ? ` ${t('What the file prints is the result. Arguments follow the name: {example}.', { example: 'script("cli.py", data["camera"])' })}` : ''}</span>
        {:else}<p>{t('VNVR found no function to call. The project comes in, and you write the code yourself.')}</p>{/if}
      </div>
    {/if}
    {#if got.packages?.length}<p>{t('Packages it asks for: {names}', { names: got.packages.join(', ') })}</p>{/if}
    {#if got.skipped?.length}<div class="vn-banner vn-banner--warn"><div>{t('It also asks for things VNVR cannot install, so it may not work: {names}', { names: got.skipped.join(', ') })}</div></div>{/if}
    <p>{t('Before it runs, you confirm the code once more in the block.')}</p>
  {/if}
  {#snippet footer()}
    <button class="vn-btn" onclick={() => { turn++; onclose(); }}>{same ? t('Close') : t('Cancel')}</button>
    {#if !same}<button class="vn-btn vn-btn--primary" disabled={!got || busy} onclick={use}>{updating ? t('Use this version') : t('Use this project')}</button>{/if}
  {/snippet}
</Dialog>

<style>
  .vn-field label { font-size: 13px; font-weight: 600; line-height: 18px; }
  .ask { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .ask input { flex: 1 1 260px; min-width: 0; }
  section { display: flex; flex-direction: column; gap: 8px; min-width: 0; }
  h4 { margin: 0; font-size: 14px; line-height: 20px; overflow-wrap: anywhere; }
  p { margin: 0; font-size: 13px; line-height: 19px; overflow-wrap: anywhere; }
  .row { display: flex; align-items: center; gap: 8px; }
  .row :global(svg) { width: 18px; height: 18px; flex: none; }
  details { border: 1px solid var(--line-200); border-radius: var(--radius-md); overflow: hidden; }
  summary { padding: 8px 12px; cursor: pointer; font-size: 13px; line-height: 19px; }
  summary code { font-family: var(--font-mono); font-size: 12px; overflow-wrap: anywhere; }
  summary small { margin-left: 10px; color: var(--ink-muted); font-size: 12px; }
  pre { margin: 0; padding: 8px 0; max-height: 280px; overflow: auto; border-top: 1px solid var(--line-100); background: var(--bg-100); font-family: var(--font-mono); font-size: 12px; line-height: 19px; }
  pre span { display: block; width: max-content; min-width: 100%; box-sizing: border-box; padding: 0 12px; }
  .add { background: color-mix(in srgb, var(--ok) 14%, transparent); }
  .del { background: var(--danger-soft); }
</style>
