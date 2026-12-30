<script lang="ts">
  // A Python block: its code, what it gets, where it may go, and the steps
  // before it can run (install, then read and confirm).
  import type { FlowCfg, FlowNode, FlowPair, PythonProject, PythonState } from '../../core/index.ts';
  import { t, currentLanguage } from '../../lib/i18n.svelte.ts';
  import { app } from '../../lib/app.svelte.ts';
  import { aiErrorText } from '../../lib/ai-text.ts';
  import { flows } from '../../lib/flows/flows.svelte.ts';
  import { stored, tokens } from '../../lib/flows/blocks.ts';
  import { HOST, PACKAGE, readHosts, readList } from '../../lib/flows/python.ts';
  import Dialog from '../Dialog.svelte';
  import { shortCommit } from '../../lib/flows/project.ts';
  import FlowPythonAgree from './FlowPythonAgree.svelte';
  import FlowPythonFiles from './FlowPythonFiles.svelte';
  import FlowPythonRepo from './FlowPythonRepo.svelte';
  import FlowPythonTry from './FlowPythonTry.svelte';
  import FlowValues from './FlowValues.svelte';
  import JsonTree from './JsonTree.svelte';
  import PyEditor from './PyEditor.svelte';
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import FolderGit2 from '@lucide/svelte/icons/folder-git-2';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import Download from '@lucide/svelte/icons/download';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import Play from '@lucide/svelte/icons/play';
  import Plus from '@lucide/svelte/icons/plus';
  import ShieldCheck from '@lucide/svelte/icons/shield-check';
  import X from '@lucide/svelte/icons/x';

  let { node }: { node: FlowNode } = $props();
  const c = $derived(node.cfg);
  const id = (k: string) => `flow-${node.id}-${k}`;
  const done = () => flows.stopTyping();
  const set = (p: Partial<FlowCfg>, typing = '') => flows.set(p, typing);
  const fields = $derived(c.fields ?? []);
  const change = (i: number, p: Partial<FlowPair>) => set({ fields: fields.map((x, j) => (j === i ? { ...x, ...p } : x)) }, `field${i}`);
  /** A value as an input of its own, named after it. */
  function add(k: string, path = '') {
    let name = (path.split('.').filter((x) => !/^\d+$/.test(x)).at(-1) || k).replace(/\W/g, '_');
    while (fields.some((f) => f.name === name)) name += '_';
    set({ fields: [...fields, { name, value: `{${k}${path && `.${path}`}}` }] });
  }
  const received = $derived(flows.flow!.nodes.some((n) => n.type === 'call'));
  const values = $derived(tokens().filter(([k]) => k !== 'picture' && (k !== 'data' || received)));

  let st = $state.raw<PythonState | null>(null);
  let error = $state('');
  let asking = $state<'install' | 'agree' | 'try' | 'repo' | 'files' | 'drop' | null>(null);
  /** What the core looks at; other changes need no new question. */
  const what = $derived(JSON.stringify([c.key, c.code, c.packages, c.internet, c.hosts, c.picture, c.repo]));
  let round = $state(0);
  $effect(() => {
    void what;
    void round;
    const core = app.core;
    let gone = false;
    const later = setTimeout(() => {
      core?.python($state.snapshot(node.cfg)).then((r) => {
        if (gone) return;
        st = r;
        error = '';
        if (r.state === 'python' || r.state === 'packages') again = setTimeout(() => (round += 1), 700);
      }, (e) => gone || ((st = null), (error = aiErrorText(e))));
    }, 250);
    let again: ReturnType<typeof setTimeout> | undefined;
    return () => {
      gone = true;
      clearTimeout(later);
      clearTimeout(again);
    };
  });
  const working = $derived(st?.state === 'python' || st?.state === 'packages');
  const mb = (n: number) => t('{n} MB', { n: Math.round(n / 1e6).toLocaleString(currentLanguage()) });
  async function install() {
    asking = null;
    try {
      st = await app.core!.installPython($state.snapshot(c));
      round += 1;
    } catch (e) {
      error = aiErrorText(e);
    }
  }

  let shown = $state.raw<PythonProject | null>(null);
  async function files() {
    error = '';
    try {
      shown = await app.core!.pythonFiles($state.snapshot(c));
      asking = 'files';
    } catch (e) {
      error = aiErrorText(e);
    }
  }
  let updating = $state(false);

  let packages = $state<string | null>(null);
  let hosts = $state<string | null>(null);
  const wrongPackages = $derived(readList(packages ?? '').filter((x) => !PACKAGE.test(x)));
  const wrongHosts = $derived(readHosts(hosts ?? '').filter((x) => !HOST.test(x)));
  /** Kept while typing as soon as it is right; the text stays as typed until the field is left. */
  function typePackages(text: string) {
    packages = text;
    if (wrongPackages.length) return;
    const l = readList(text);
    if (l.join() !== (c.packages ?? []).join()) set({ packages: l.length ? l : undefined }, 'packages');
  }
  function typeHosts(text: string) {
    hosts = text;
    if (wrongHosts.length) return;
    const l = readHosts(text);
    if (l.join() !== (c.hosts ?? []).join()) set({ hosts: l.length ? l : undefined }, 'hosts');
  }
  function left() {
    if (!wrongPackages.length) packages = null;
    if (!wrongHosts.length) hosts = null;
    done();
  }
  const net = $derived(!c.internet ? 'none' : c.hosts?.includes('*') ? 'any' : 'some');
  const answer = $derived(flows.sampleOf(node.id));
</script>

<div class="vn-field">
  <span class="ff-label">{t('Project from GitHub')}</span>
  {#if c.repo}
    <div class="state">
      <div class="row"><FolderGit2 /><span><b>{c.repo.name}</b><small>{[c.repo.ref, c.repo.dir].filter(Boolean).join(' · ')}{c.repo.ref || c.repo.dir ? ' · ' : ''}commit {shortCommit(c.repo)}</small></span></div>
      <div class="acts">
        <button type="button" class="vn-btn vn-btn--soft" disabled={!st || st.noProject} onclick={() => void files()}>{t('View files')}</button>
        <button type="button" class="vn-btn vn-btn--soft" disabled={!st || st.noProject} onclick={() => { updating = true; asking = 'repo'; }}><RefreshCw />{t('Look for a new version')}</button>
        <button type="button" class="vn-btn vn-btn--soft" onclick={() => (asking = 'drop')}>{t('Remove')}</button>
      </div>
    </div>
    <span class="vn-field__help">{t('Fixed at this commit: changes on GitHub do not come in by themselves.')}</span>
  {:else}
    <button type="button" class="vn-btn vn-btn--soft start" disabled={!!st && !st.supported} onclick={() => { updating = false; asking = 'repo'; }}><FolderGit2 />{t('Bring in a project')}</button>
    <span class="vn-field__help">{t('Optional. For small Python projects that anybody can see on github.com.')}</span>
  {/if}
</div>

<div class="vn-field">
  <span class="ff-label">Code</span>
  <PyEditor value={c.code ?? ''} onchange={(code) => set({ code }, 'code')} onblur={done} />
  <span class="vn-field__help">{t('VNVR calls run(data). What it returns goes on to later blocks, and what it prints is in the log.')}</span>
</div>

<div class="state">
  {#if st && !st.supported}<p>{t('Python blocks do not work on this system yet.')} {t('For now they need a Mac: the sandbox for Windows and Linux is not ready.')}</p>
  {:else if working}
    <p class="row"><LoaderCircle class="app-spin" /><span>{st!.state === 'python' ? (st!.total ? t('Downloading Python: {done} of {all}', { done: mb(st!.received ?? 0), all: mb(st!.total) }) : t('Downloading Python')) : t('Installing packages')}</span></p>
  {:else if st}
    {#if st.state === 'failed' && st.error}<p class="bad" role="alert">{t(st.error)}{st.detail ? ` ${st.detail}` : ''}</p>{/if}
    <div class="row">
      {#if st.ready}<CircleCheck class="ok" /><span>{t('Python {version} is installed', { version: st.version })}</span>
      {:else}<span>{st.installed && st.noProject ? t('The project is not on this computer yet') : st.installed ? t('The packages are not installed yet') : t('Python is not installed yet')}</span><button type="button" class="vn-btn vn-btn--soft" disabled={wrongPackages.length > 0} onclick={() => (asking = 'install')}><Download />{t('Install')}</button>{/if}
    </div>
    <div class="row">
      {#if st.agreed}<CircleCheck class="ok" /><span>{t('You confirmed this code')}</span>
      {:else}<span>{t('This code is not confirmed yet')}</span><button type="button" class="vn-btn vn-btn--soft" disabled={!c.code?.trim() || st.noProject || (c.internet && !c.hosts?.length) || wrongHosts.length > 0 || wrongPackages.length > 0} onclick={() => (asking = 'agree')}><ShieldCheck />{t('Read and confirm')}</button>{/if}
    </div>
  {/if}
  {#if error}<p class="bad" role="alert">{error}</p>{/if}
</div>
<button type="button" class="vn-btn vn-btn--soft start" disabled={!st?.ready || !st.agreed || working} onclick={() => (asking = 'try')}><Play />{t('Run the code once')}</button>
{#if answer}<div class="vn-field"><span class="ff-label">Return</span><JsonTree text={answer} label="Return" /></div>{/if}

<div class="vn-field">
  <span class="ff-label">{t('Values it gets')}</span>
  {#each fields as p, i (i)}
    <div class="pair">
      <input class="vn-input vn-input--mono" maxlength="200" autocomplete="off" spellcheck="false" placeholder="Name" aria-label="Name" value={p.name} oninput={(e) => change(i, { name: e.currentTarget.value.trim() })} onblur={done} />
      <input class="vn-input" maxlength="8000" autocomplete="off" spellcheck="false" placeholder="Value" aria-label="Value" value={p.value} oninput={(e) => change(i, { value: stored(e.currentTarget.value) })} onblur={done} />
      <button type="button" class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Remove')} title={t('Remove')} onclick={() => set({ fields: fields.filter((_, j) => j !== i) })}><X /></button>
    </div>
  {/each}
  <button type="button" class="vn-btn vn-btn--soft start" disabled={fields.length >= 50} onclick={() => set({ fields: [...fields, { name: '', value: '' }] })}><Plus />{t('Add a value')}</button>
  <div class="chips" role="group" aria-label={t('Add a value')}>
    {#each values as [k, l] (k)}<button type="button" onclick={() => add(k)}><Plus /><code>{k}</code>{#if l.toLowerCase() !== k}<span>{l}</span>{/if}</button>{/each}
  </div>
  <FlowValues {node} kind="data" onpick={(p) => add('data', p)} />
  <FlowValues {node} kind="reply" onpick={(p) => add('reply', p)} />
  <span class="vn-field__help">{t('The code sees only these, as {example}.', { example: `data["${fields.find((f) => f.name)?.name ?? 'name'}"]` })}</span>
  <label class="check"><input type="checkbox" checked={!!c.picture} onchange={(e) => set({ picture: e.currentTarget.checked || undefined })} /><span>{t('Also the picture, as JPEG bytes in {example}', { example: 'data["picture"]' })}</span></label>
</div>

<div class="vn-field">
  <label for={id('net')}>Internet</label>
  <select id={id('net')} class="vn-input" value={net} onchange={(e) => { const v = e.currentTarget.value; hosts = null; set(v === 'none' ? { internet: undefined, hosts: undefined } : v === 'any' ? { internet: true, hosts: ['*'] } : { internet: true, hosts: undefined }); }}>
    <option value="none">{t('No internet')}</option><option value="some">{t('Only these sites')}</option><option value="any">{t('Any site')}</option>
  </select>
  {#if net === 'some'}
    <input class="vn-input vn-input--mono" autocomplete="off" spellcheck="false" maxlength="2000" placeholder="api.example.com" aria-label={t('Sites it may reach')} aria-invalid={wrongHosts.length > 0} value={hosts ?? (c.hosts ?? []).join(', ')} oninput={(e) => typeHosts(e.currentTarget.value)} onblur={left} />
    {#if wrongHosts.length}<span class="bad" role="alert">{t('Not a site name: {names}', { names: wrongHosts.join(', ') })}</span>{/if}
  {/if}
  <span class="vn-field__help">{net === 'any' ? t('Code from others can then send what it gets anywhere, and load more code. Choose this only for code you wrote yourself.') : t('Separate sites with commas. Their subdomains are included. Your local network and this computer can never be reached.')}</span>
</div>

<div class="vn-field">
  <label for={id('packages')}>Packages</label>
  <input id={id('packages')} class="vn-input vn-input--mono" autocomplete="off" spellcheck="false" maxlength="2000" placeholder={t('Optional, for example requests, beautifulsoup4')} aria-invalid={wrongPackages.length > 0} value={packages ?? (c.packages ?? []).join(', ')} oninput={(e) => typePackages(e.currentTarget.value)} onblur={left} />
  {#if wrongPackages.length}<span class="bad" role="alert">{t('Not a package name: {names}', { names: wrongPackages.join(', ') })}</span>{/if}
  <span class="vn-field__help">{t('From pypi.org. Anybody can publish there, so check the spelling and use well-known ones.')}</span>
</div>
<p class="note">{t('The code runs in a sandbox: it can write only in a folder of its own (up to 500 MB) and may use up to 1 GB of memory. It stops after 60 seconds when “{limit}” is not set.', { limit: t('Wait at most') })}</p>

<Dialog open={asking === 'install'} title={t('Install for this block?')} onclose={() => (asking = null)}>
  <p>{t('VNVR downloads this to its own folder. The Python already on your computer is neither used nor changed.')}</p>
  <ul>
    {#if !st?.installed}<li>{t('Python {version}, {size}, from github.com/astral-sh/python-build-standalone. VNVR checks that the file is the right one.', { version: st?.version ?? '', size: mb(st?.size ?? 0) })}</li>{/if}
    {#if c.repo && st?.noProject}<li>{t('The project {name} from github.com, at commit {commit}. VNVR checks that the files are the same ones.', { name: c.repo.name, commit: shortCommit(c.repo) })}</li>{/if}
    {#if c.packages?.length}<li>{t('From pypi.org, with what they need: {names}', { names: c.packages.join(', ') })}</li>{/if}
  </ul>
  {#if c.packages?.length}<div class="vn-banner vn-banner--warn"><div>{t('VNVR does not check packages. A wrong name can bring harmful code, which then runs only in the sandbox of this block.')}</div></div>{/if}
  {#snippet footer()}
    <button class="vn-btn" onclick={() => (asking = null)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" onclick={() => void install()}><Download />{t('Download and install')}</button>
  {/snippet}
</Dialog>
<FlowPythonAgree cfg={c} open={asking === 'agree'} onclose={() => (asking = null)} ondone={() => { asking = null; round += 1; }} />
<FlowPythonRepo cfg={c} open={asking === 'repo'} {updating} onclose={() => (asking = null)} onuse={(p) => { asking = null; packages = null; set(p); }} />
<Dialog open={asking === 'files'} size="lg" title={c.repo?.name ?? ''} onclose={() => (asking = null)}>{#if shown}<FlowPythonFiles project={shown} />{/if}</Dialog>
<Dialog open={asking === 'drop'} size="sm" title={t('Remove the project from this block?')} onclose={() => (asking = null)}>
  <p>{t('The code and packages of the block stay as they are. Code that uses the project will fail until you change it.')}</p>
  {#snippet footer()}
    <button class="vn-btn" onclick={() => (asking = null)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--danger" onclick={() => { asking = null; set({ repo: undefined }); }}>{t('Remove')}</button>
  {/snippet}
</Dialog>
<FlowPythonTry {node} open={asking === 'try'} onclose={() => (asking = null)} />

<style>
  .vn-field label, .ff-label { font-size: 13px; font-weight: 600; line-height: 18px; }
  .vn-input { height: 36px; font-size: 13px; }
  .pair { display: grid; grid-template-columns: 2fr 3fr auto; align-items: center; gap: 6px; }
  .pair input { min-width: 0; width: 100%; }
  .start { align-self: flex-start; }
  .vn-field .check { display: flex; align-items: center; gap: 10px; font-size: 13px; font-weight: 400; cursor: pointer; }
  .check input { width: 18px; height: 18px; margin: 0; flex: none; accent-color: var(--brand-fill); }
  .chips { display: flex; flex-wrap: wrap; gap: 6px; }
  .chips button { display: inline-flex; align-items: center; gap: 5px; border: 1px solid var(--line-100); background: var(--bg-200); color: var(--ink); border-radius: 99px; padding: 3px 11px; font: inherit; font-size: 13px; line-height: 20px; cursor: pointer; }
  .chips code { font-family: var(--font-mono); font-size: 12px; }
  .chips span { color: var(--ink-muted); }
  .chips button:hover { border-color: var(--brand); }
  .chips :global(svg) { width: 14px; height: 14px; }
  .state { display: flex; flex-direction: column; gap: 8px; padding: 10px 12px; border-radius: var(--radius-md); background: var(--bg-200); font-size: 13px; line-height: 19px; }
  .state:empty { display: none; }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .row b, .row small { display: block; overflow-wrap: anywhere; }
  .row small { color: var(--ink-muted); font-size: 12px; }
  .row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .row > span { flex: 1 1 200px; min-width: 0; }
  .row :global(svg + span) { flex-basis: 0; }
  .row :global(svg) { width: 18px; height: 18px; flex: none; }
  .row :global(.ok) { color: var(--ok); }
  .bad { color: var(--danger); font-size: 13px; line-height: 18px; overflow-wrap: anywhere; }
  p { margin: 0; }
  ul { margin: 0; padding-left: 20px; line-height: 21px; overflow-wrap: anywhere; }
  .note { padding: 10px 12px; border-radius: var(--radius-md); background: var(--bg-200); font-size: 13px; line-height: 19px; }
</style>
