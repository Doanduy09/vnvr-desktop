<script lang="ts">
  // The model market: models people shared, each run by the library's checks and
  // read by a maintainer. Choosing one shows what it is before it is installed.
  import { t, currentLanguage } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { aiErrorText } from '../lib/ai-text.ts';
  import { classLabel } from '../lib/event-labels.ts';
  import { formatBytes } from '../lib/ai.ts';
  import { MARKET_URL } from '../lib/ai-cloud.ts';
  import { openExternal, type AIDetector, type AIMarket, type AIMarketModel } from '../core/index.ts';
  import AIAccept from './AIAccept.svelte';
  import AIProgress from './AIProgress.svelte';
  import BackHead from './BackHead.svelte';
  import Library from '@lucide/svelte/icons/library';
  import Box from '@lucide/svelte/icons/box';
  import BadgeCheck from '@lucide/svelte/icons/badge-check';
  import ExternalLink from '@lucide/svelte/icons/external-link';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import Search from '@lucide/svelte/icons/search';
  import Upload from '@lucide/svelte/icons/upload';

  interface Props {
    /** Open this model at once (its update). */
    start?: string;
    busy: boolean;
    onadded: (d: AIDetector) => void;
    /** On a page of its own: shows the page's title. */
    page?: boolean;
  }
  let { page = false, start, busy = $bindable(), onadded }: Props = $props();

  let market = $state<AIMarket | null>(null);
  let loading = $state(false);
  let error = $state('');
  let query = $state('');
  let picked = $state<AIMarketModel | null>(null);
  let accept = $state(false);

  const lang = $derived(currentLanguage().startsWith('vi') ? 'vi' : 'en');
  const about = (m: AIMarketModel) => m.description[lang] || m.description.en || Object.values(m.description)[0] || '';
  const plain = (s: string) => s.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/đ/g, 'd');
  const shown = $derived.by(() => {
    const q = plain(query.trim());
    return (market?.models ?? []).filter((m) => !q || plain([m.name, m.author, ...Object.values(m.description), ...m.classes.flatMap((c) => [c, classLabel(c)])].join(' ')).includes(q));
  });

  async function load(refresh = false) {
    if (!app.core) return;
    loading = true;
    error = '';
    try {
      market = await app.core.aiMarket(refresh);
    } catch (e) {
      error = aiErrorText(e);
    } finally {
      loading = false;
    }
  }

  $effect(() => {
    void load().then(() => {
      const m = start && market?.models.find((x) => x.id === start);
      if (m) pick(m);
    });
  });

  function pick(m: AIMarketModel) {
    picked = m;
    accept = false;
    error = '';
  }

  async function install() {
    if (!app.core || !picked) return;
    busy = true;
    error = '';
    try {
      onadded(await app.core.aiMarketInstall(picked, accept));
    } catch (e) {
      error = aiErrorText(e);
    } finally {
      busy = false;
    }
  }
</script>

{#snippet badge(m: AIMarketModel)}
  {#if m.state === 'installed'}<span class="vn-badge vn-badge--ok"><span class="vn-badge__dot"></span>{t('Installed')}</span>
  {:else if m.state === 'update'}<span class="vn-badge vn-badge--brand">{t('Update')}</span>
  {:else if m.tooNew}<span class="vn-badge vn-badge--warn">{t('Needs a newer VNVR')}</span>{/if}
{/snippet}

{#if picked}
  {@const m = picked}
  <BackHead title={page ? t('Model library') : t('Model details')} icon={page ? Library : undefined} back={t('All models')} disabled={busy} onback={() => { picked = null; error = ''; }} />
  <section class="vn-card mk-one">
    <div class="mk-top">
      <span class="mk-icon"><Box /></span>
      <div><div class="mk-title"><b>{m.name}</b>{@render badge(m)}</div><p>{about(m)}</p></div>
    </div>
    <div class="app-ai-chips">{#each m.classes as c (c)}<span class="app-ai-chip">{classLabel(c)}</span>{/each}</div>
    <dl>
      <div><dt>{t('Version')}</dt><dd>{m.version}{#if m.state === 'update' && m.installed}<small>{t('This computer has {version}', { version: m.installed })}</small>{/if}</dd></div>
      <div><dt>{t('Made by')}</dt><dd>{m.author}</dd></div>
      <div><dt>{t('Licence')}</dt><dd>{m.license}</dd></div>
      <div><dt>{t('Size')}</dt><dd>{formatBytes(m.bytes)}</dd></div>
    </dl>
    <div class="mk-foot">
      <BadgeCheck /><span>{t('The library checked that this model runs and that its licence allows use at work. It did not measure how well it finds things: try it on one camera first.')}</span>
      <button type="button" class="vn-btn vn-btn--soft" onclick={() => void openExternal(`${MARKET_URL}tree/main/models/${m.id}`)}><ExternalLink />{t('Training data and known limits')}</button>
    </div>
  </section>
  {#if m.state === 'other'}
    <div class="vn-banner vn-banner--warn" role="note"><div>{t('A model you added yourself has the same id. Remove it first.')}</div></div>
  {:else if m.tooNew}
    <div class="vn-banner vn-banner--warn" role="note"><div>{t('Update VNVR to use this model.')}</div></div>
  {:else if m.state !== 'installed'}
    <section class="vn-card mk-install">
      <h3>{m.state === 'update' ? t('Update to {version}', { version: m.version }) : t('Install on this computer')}</h3>
      <AIAccept bind:checked={accept} disabled={busy} />
      {#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
      {#if busy}<AIProgress bytes={m.bytes} />
      {:else}<div class="mk-end"><button type="button" class="vn-btn vn-btn--primary" disabled={!accept} onclick={() => void install()}>{m.state === 'update' ? t('Update') : t('Install this model')}</button></div>{/if}
    </section>
  {/if}
{:else}
  {#if page}<div class="vn-section__head"><Library class="vn-ico--lg" /><h2>{t('Model library')}</h2></div>{/if}
  <div class="mk-bar">
    <label class="mk-find"><Search /><input class="vn-input" type="search" bind:value={query} placeholder={t('Search: phone, dog, vehicles…')} aria-label={t('Search models')} /></label>
    <button type="button" class="vn-btn vn-btn--ghost vn-btn--icon" disabled={loading} aria-label={t('Reload the library')} title={t('Reload the library')} onclick={() => void load(true)}><RefreshCw class={loading ? 'app-spin' : ''} /></button>
  </div>
  {#if market?.offline}<div class="vn-banner vn-banner--warn" role="status"><div>{t('The library cannot be reached now. This is the list from last time.')}</div></div>{/if}
  {#if error}
    <div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div><button type="button" class="vn-btn vn-btn--soft" onclick={() => void load(true)}>{t('Try again')}</button></div>
  {:else if !market}
    <div class="vn-card"><div class="app-inline" role="status"><LoaderCircle class="app-spin" />{t('Loading…')}</div></div>
  {:else if !shown.length}
    <div class="vn-card"><p>{query.trim() ? t('No model matches. Try another word, or add your own model.') : t('The library is empty.')}</p></div>
  {:else}
    <ul class="mk-grid">
      {#each shown as m (m.id)}
        <li>
          <button type="button" class="mk-card" onclick={() => pick(m)}>
            <span class="mk-title"><b>{m.name}</b>{@render badge(m)}</span>
            <span class="mk-about">{about(m)}</span>
            <span class="app-ai-chips">{#each m.classes.slice(0, 6) as c (c)}<span class="app-ai-chip">{classLabel(c)}</span>{/each}{#if m.classes.length > 6}<span class="app-ai-chip">+{m.classes.length - 6}</span>{/if}</span>
            <span class="mk-meta"><BadgeCheck />{t('Checked by the library')} · {m.license} · {formatBytes(m.bytes)}</span>
          </button>
        </li>
      {/each}
    </ul>
  {/if}
  <div class="vn-card mk-share">
    <Upload />
    <span>{t('Trained a model others could use? Contribute it to the library.')}</span>
    <button type="button" class="vn-btn vn-btn--soft" onclick={() => void openExternal(`${MARKET_URL}blob/main/README${lang === 'vi' ? '.vi' : ''}.md`)}><ExternalLink />{t('How to contribute')}</button>
  </div>
{/if}

<style>
  .mk-bar { display: flex; align-items: center; gap: var(--space-2); }
  .mk-find { position: relative; flex: 1; display: flex; }
  .mk-find :global(svg) { position: absolute; left: 12px; top: 50%; width: 16px; height: 16px; transform: translateY(-50%); color: var(--ink-subtle); pointer-events: none; }
  .mk-find input { flex: 1; min-width: 0; padding-left: 36px; }
  .mk-grid { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(auto-fill, minmax(280px, 1fr)); gap: var(--space-3); }
  .mk-grid li { display: flex; }
  .mk-card { flex: 1; display: flex; flex-direction: column; gap: var(--space-2); padding: var(--space-4); border: 1px solid var(--line-100); border-radius: var(--radius-md); background: var(--bg-100); color: var(--ink); font: inherit; text-align: left; cursor: pointer; transition: border-color .15s ease, background .15s ease; }
  .mk-card:hover { border-color: var(--brand); background: var(--bg-200); }
  .mk-card:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .mk-title { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); font-size: 15px; }
  .mk-title b { font-weight: 600; }
  .mk-about { flex: 1; font-size: 13px; line-height: 19px; color: var(--ink-muted); }
  .mk-meta { display: flex; align-items: center; gap: 4px; font-size: 12px; color: var(--ink-muted); }
  .mk-meta :global(svg) { width: 14px; height: 14px; color: var(--ok); }
  .mk-top { display: grid; grid-template-columns: auto 1fr; gap: var(--space-4); }
  .mk-top .mk-title { font-size: 18px; line-height: 24px; }
  .mk-top p { margin: 4px 0 0; font-size: 14px; line-height: 20px; color: var(--ink-muted); }
  .mk-icon { display: grid; place-items: center; width: 48px; height: 48px; border-radius: var(--radius-md); background: var(--brand-soft); color: var(--brand); }
  .mk-icon :global(svg) { width: 24px; height: 24px; }
  .mk-one dl { margin: 0; display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--space-3); }
  .mk-one dl > div { padding: var(--space-3) var(--space-4); border-radius: var(--radius-md); background: var(--bg-200); }
  .mk-one dt { font-size: 12px; line-height: 18px; color: var(--ink-muted); }
  .mk-one dd { margin: 0; font-size: 15px; font-weight: 600; overflow-wrap: anywhere; }
  .mk-one dd small { display: block; font-size: 12px; font-weight: 400; color: var(--ink-muted); }
  .mk-foot { display: grid; grid-template-columns: auto 1fr auto; align-items: center; gap: var(--space-3); padding-top: var(--space-4); border-top: 1px solid var(--line-100); font-size: 13px; line-height: 19px; color: var(--ink-muted); }
  .mk-foot > :global(svg) { width: 18px; height: 18px; color: var(--ok); }
  .mk-install h3 { margin: 0; font-size: 15px; font-weight: 600; }
  .mk-end { display: flex; justify-content: flex-end; }
  .mk-share { flex-flow: row wrap; align-items: center; gap: var(--space-2) var(--space-3); padding: var(--space-3) var(--space-4); font-size: 13px; color: var(--ink-muted); }
  .mk-share > span { flex: 1; min-width: 200px; }
  .mk-share > :global(svg) { width: 16px; height: 16px; }
  @media (max-width: 760px) { .mk-one dl { grid-template-columns: 1fr 1fr; } .mk-foot { grid-template-columns: auto 1fr; } .mk-foot .vn-btn { grid-column: 1 / -1; justify-self: start; } }
</style>
