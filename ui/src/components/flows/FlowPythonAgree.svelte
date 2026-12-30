<script lang="ts">
  // Shows all the code of a Python block, what it may do and what looks
  // suspicious. Nothing runs before the user says yes here to this very code.
  import type { FlowCfg, PythonProject } from '../../core/index.ts';
  import { t } from '../../lib/i18n.svelte.ts';
  import { app } from '../../lib/app.svelte.ts';
  import { aiErrorText } from '../../lib/ai-text.ts';
  import { grave, look, type PyFound } from '../../lib/flows/python.ts';
  import Dialog from '../Dialog.svelte';
  import FlowPythonFiles from './FlowPythonFiles.svelte';
  import PyEditor from './PyEditor.svelte';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import ShieldCheck from '@lucide/svelte/icons/shield-check';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  interface Props {
    cfg: FlowCfg;
    open: boolean;
    onclose: () => void;
    ondone: () => void;
  }
  let { cfg, open, onclose, ondone }: Props = $props();
  let sure = $state(false);
  let busy = $state(false);
  let error = $state('');
  $effect(() => {
    if (open) {
      sure = false;
      error = '';
    }
  });
  /** Its files are part of what one says yes to. */
  let project = $state.raw<PythonProject | null>(null);
  const sum = $derived(open ? cfg.repo?.sum : undefined);
  $effect(() => {
    project = null;
    if (!sum) return;
    let gone = false;
    app.core!.pythonFiles($state.snapshot(cfg)).then((p) => gone || (project = p), (e) => gone || (error = aiErrorText(e)));
    return () => (gone = true);
  });
  const waiting = $derived(!!cfg.repo && !project);
  const found = $derived(open && !waiting ? look(cfg, project?.files) : []);
  const where = (f: PyFound) => [...(f.lines.length ? [t('Line {lines}', { lines: f.lines.join(', ') })] : []), ...(f.places ?? [])].join(', ');
  function words(f: PyFound): string {
    switch (f.sign) {
      case 'hidden':
        return t('Characters you cannot see. They can make code look different from what it does.');
      case 'packed':
        return t('A long encoded text. Harmful code is often hidden like this.');
      case 'made':
        return t('Runs code that is made or loaded while it runs, so you cannot read all of it here.');
      case 'private':
        return t('Names a place with passwords or private data. The sandbox does not let it in, but honest code has no reason to try.');
      case 'programs':
        return t('Tries to start other programs. The sandbox does not allow that, so it will fail.');
      case 'sites':
        return t('It names sites that are not allowed, and will not reach them: {sites}', { sites: f.what!.join(', ') });
      case 'any_site':
        return t('It may send what it gets to any site. Better write down the sites it needs.');
      default:
        return t('It gets pictures from the camera and has internet, so it can send them out.');
    }
  }
  async function yes() {
    busy = true;
    error = '';
    try {
      await app.core!.agreePython($state.snapshot(cfg));
      ondone();
    } catch (e) {
      error = aiErrorText(e);
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} size={cfg.repo ? 'lg' : 'md'} title={t('Allow this code to run?')} persistent onclose={() => busy || onclose()}>
  <section>
    <h4>{t('What it gets')}</h4>
    <ul>
      <li>{cfg.fields?.some((f) => f.name) ? t('Values: {names}', { names: cfg.fields.filter((f) => f.name).map((f) => f.name).join(', ') }) : t('No values')}{cfg.picture ? ` · ${t('the picture')}` : ''}</li>
      <li>{!cfg.internet ? t('No internet') : cfg.hosts?.includes('*') ? t('Internet: any site') : t('Internet: only {hosts}', { hosts: cfg.hosts?.join(', ') ?? '' })}</li>
      {#if cfg.packages?.length}<li>{t('Packages other people wrote, from pypi.org: {names}', { names: cfg.packages.join(', ') })}</li>{/if}
    </ul>
  </section>
  {#if found.length}
    <section class="found" class:found--grave={found.some(grave)}>
      <h4><TriangleAlert />{found.some(grave) ? t('Something here looks suspicious') : t('Worth a look')}</h4>
      <ul>{#each found as f (f.sign)}<li>{words(f)}{#if where(f)}<code>{where(f)}</code>{/if}</li>{/each}</ul>
      {#if found.some(grave)}<p>{t('Do not go on if you got this code from somebody else and cannot tell why it does this.')}</p>{/if}
    </section>
  {/if}
  <PyEditor value={cfg.code ?? ''} readonly />
  {#if cfg.repo}
    <section>
      <h4>{t('Files of the project {name}', { name: cfg.repo.name })}</h4>
      {#if project}<FlowPythonFiles {project} />{:else if !error}<p class="box"><LoaderCircle class="app-spin" /><span>{t('Loading')}</span></p>{/if}
    </section>
  {/if}
  <p class="box"><ShieldCheck /><span>{t('It runs in a sandbox with a folder of its own. It cannot reach your files, passwords, cameras, other programs or your local network. What you give it, it can use as it likes.')}</span></p>
  <label class="sure"><input type="checkbox" bind:checked={sure} /><span>{t('I have read this code, trust where it comes from, and am responsible for running it.')}</span></label>
  {#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
  {#snippet footer()}
    <button class="vn-btn" disabled={busy} onclick={onclose}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" disabled={!sure || busy || waiting} onclick={() => void yes()}>{t('Allow it to run')}</button>
  {/snippet}
</Dialog>

<style>
  section { display: flex; flex-direction: column; gap: 6px; }
  h4 { display: flex; align-items: center; gap: 8px; margin: 0; font-size: 14px; line-height: 20px; font-weight: 600; }
  h4 :global(svg) { width: 18px; height: 18px; flex: none; color: var(--warn); }
  ul { margin: 0; padding-left: 20px; font-size: 13px; line-height: 20px; overflow-wrap: anywhere; }
  li code { display: block; color: var(--ink-muted); font-family: var(--font-mono); font-size: 12px; }
  p { margin: 0; font-size: 13px; line-height: 19px; }
  .found { padding: var(--space-3) var(--space-4); border-radius: var(--radius-md); background: var(--warn-soft); }
  .found--grave { background: var(--danger-soft); }
  .found--grave h4 :global(svg) { color: var(--danger); }
  .found--grave p { font-weight: 600; }
  .box { display: flex; align-items: center; gap: 10px; color: var(--ink-muted); }
  .box :global(svg) { width: 20px; height: 20px; flex: none; color: var(--ok); }
  .sure { display: flex; align-items: center; gap: 10px; font-size: 14px; line-height: 20px; cursor: pointer; }
  .sure input { width: 18px; height: 18px; margin: 0; flex: none; accent-color: var(--brand-fill); }
</style>
