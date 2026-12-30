<script lang="ts">
  // Friends and groups of a Zalo Chat account, to choose who gets messages.
  import type { NotifyChat } from '../core/index.ts';
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { MAX_CHATS, testErrorText } from '../lib/notify.ts';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';

  interface Props {
    id: string;
    chats: NotifyChat[];
    onchange: (l: NotifyChat[]) => void;
  }
  let { id, chats, onchange }: Props = $props();

  let all = $state.raw<NotifyChat[] | null>(null);
  let error = $state('');
  let tries = $state(0);
  let q = $state('');
  $effect(() => {
    void tries;
    let gone = false;
    all = null;
    error = '';
    app.core?.notifyThreads(id).then((l) => { if (!gone) all = l; }, (e) => { if (!gone) error = testErrorText('zalochat', e); });
    return () => { gone = true; };
  });
  const norm = (s: string) => s.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/đ/g, 'd');
  const found = $derived((all ?? []).filter((c) => norm(c.name ?? '').includes(norm(q.trim()))));
  /** A long list is searched, not scrolled. */
  const SHOWN = 200;
  const parts = $derived([
    { name: t('Groups'), list: found.filter((c) => c.id.startsWith('group:')) },
    { name: t('Friends'), list: found.filter((c) => !c.id.startsWith('group:')) },
  ]);
  const has = (c: NotifyChat) => chats.some((x) => x.id === c.id);
  const toggle = (c: NotifyChat) => onchange(has(c) ? chats.filter((x) => x.id !== c.id) : [...chats, { ...c }]);
</script>

<div class="vn-field">
  <span class="tp-label">{t('Friends and groups')}</span>
  {#if error}
    <div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>
    <button type="button" class="vn-btn tp-start" onclick={() => tries++}><RefreshCw />{t('Try again')}</button>
  {:else if !all}
    <p class="app-inline tp-note"><LoaderCircle class="app-spin" size={18} />{t('Asking Zalo for your friends and groups…')}</p>
  {:else}
    <input class="vn-input" placeholder={t('Find a friend or a group')} aria-label={t('Find a friend or a group')} bind:value={q} />
    <div class="tp-list">
      {#each parts as p (p.name)}
        {#if p.list.length}
          <h4>{p.name}</h4>
          {#each p.list.slice(0, SHOWN) as c (c.id)}
            <label><input type="checkbox" checked={has(c)} disabled={!has(c) && chats.length >= MAX_CHATS} onchange={() => toggle(c)} /><span>{c.name || c.id}</span></label>
          {/each}
          {#if p.list.length > SHOWN}<p class="tp-note">{t('{count} more: type a name above to find them.', { count: p.list.length - SHOWN })}</p>{/if}
        {/if}
      {/each}
      {#if !found.length}<p class="tp-note">{t('Nobody found.')}</p>{/if}
    </div>
    <span class="vn-field__help">{t('At most {count} chats.', { count: MAX_CHATS })} {t('People you send to see this account as the sender.')}</span>
  {/if}
</div>

<style>
  .tp-label { font-size: 13px; font-weight: 600; line-height: 18px; }
  .tp-list { max-height: 240px; overflow: auto; padding: 4px 12px; border: 1px solid var(--line-100); border-radius: var(--radius-md); }
  h4 { margin: 8px 0 2px; font-size: 12px; line-height: 17px; font-weight: 600; color: var(--ink-muted); }
  .tp-list label { display: flex; align-items: center; gap: 10px; min-height: 34px; font-size: 14px; font-weight: 400; cursor: pointer; overflow-wrap: anywhere; }
  .tp-list input { width: 18px; height: 18px; margin: 0; flex: none; accent-color: var(--brand-fill); }
  .tp-note { margin: 4px 0; font-size: 13px; line-height: 19px; color: var(--ink-muted); }
  .tp-start { align-self: flex-start; }
</style>
