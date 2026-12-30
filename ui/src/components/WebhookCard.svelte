<script lang="ts">
  // The webhook in Settings → Notifications, saved and tested on its own.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { errorText } from '../lib/errors.ts';
  import { testErrorText, toWebhookSet, turnOnAtSetup, webhookFormFrom, webhookFormProblems } from '../lib/notify.ts';
  import type { NotifyConfig } from '../core/index.ts';
  import Send from '@lucide/svelte/icons/send';
  import Webhook from '@lucide/svelte/icons/webhook';
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  interface Props {
    config: NotifyConfig;
    onsaved: (c: NotifyConfig) => void;
  }
  let { config, onsaved }: Props = $props();

  const hook = $derived(config.webhook);
  const ready = $derived(config.ready.includes('webhook'));
  // Built once from the saved config and kept while editing.
  // svelte-ignore state_referenced_locally
  let form = $state(webhookFormFrom(config.webhook));

  let busy = $state<'save' | 'test' | null>(null);
  let error = $state('');
  let notice = $state('');
  let tried = $state(false);
  const problems = $derived(webhookFormProblems(form, hook.hasUrl));
  const fid = (s: string) => `np-webhook-${s}`;

  async function save(extra?: { url?: string; secret?: string; enabled?: boolean }): Promise<boolean> {
    if (!app.core) return false;
    tried = true;
    error = '';
    notice = '';
    if (!extra && problems.length) return false;
    if (!extra) turnOnAtSetup(form, form.url, hook.hasUrl);
    try {
      onsaved(await app.core.setWebhook({ ...toWebhookSet(form), ...extra }));
      // Keep what the user sees (and may still be editing); only typed secrets go.
      form.url = '';
      form.secret = '';
      if (extra?.enabled === false) form.enabled = false;
      tried = false;
      return true;
    } catch (e) {
      error = errorText(e);
      return false;
    }
  }

  async function onSave() {
    busy = 'save';
    if (await save()) notice = t('Saved.');
    busy = null;
  }

  async function onTest() {
    busy = 'test';
    try {
      if (!(await save())) return;
      await app.core!.testNotify('webhook');
      notice = t('Test sent to the webhook.');
      if (!hook.enabled) notice += ' ' + t('The channel is off, so alerts are not sent yet: turn it on above.');
    } catch (e) {
      error = testErrorText('webhook', e);
    } finally {
      busy = null;
    }
  }

  // The switch in the heading saves at once.
  async function onToggle(on: boolean) {
    const was = form.enabled;
    form.enabled = on;
    busy = 'save';
    if (await save({ enabled: on })) notice = on ? t('Alerts are sent through this channel.') : t('Alerts are no longer sent through this channel.');
    else form.enabled = was;
    busy = null;
  }

  async function remove(what: 'url' | 'secret') {
    busy = 'save';
    // Without its address the channel cannot send, so it is switched off too.
    await save(what === 'secret' ? { secret: '' } : { url: '', enabled: false });
    busy = null;
  }
</script>

<section class="vn-section">
  <div class="vn-section__head">
    <Webhook class="vn-ico--lg" />
    <h2>{t('Webhook')}</h2>
    <span class="app-spacer"></span>
    {#if hook.enabled && !ready}
      <span class="vn-badge vn-badge--warn" title={t('Add the address to send alerts.')}>{t('Not set up')}</span>
    {/if}
    <label class="vn-switch app-np-switch" title={t('Send alerts to the webhook')}>
      <input type="checkbox" checked={form.enabled} disabled={!!busy} aria-label={t('Send alerts to the webhook')} onchange={(e) => void onToggle(e.currentTarget.checked)} />
      <span class="vn-switch__track"></span>
    </label>
  </div>
  <div class="vn-card">
    <form class="vn-col" style:gap="var(--space-4)" onsubmit={(e) => { e.preventDefault(); void onSave(); }}>
        <p class="app-settings__note">
          {t('VNVR sends each alert as JSON in a POST request to this address (type "vnvr.alert": the event, a text, and the picture in base64 when there is one). Use it to connect home automation, chat tools or your own system.')}
        </p>
        <div class="app-np-fields">
          <div class="vn-field">
            <label for={fid('url')}>{t('Address')}</label>
            <input
              id={fid('url')}
              class="vn-input vn-input--mono"
              type="url"
              autocomplete="off"
              spellcheck="false"
              placeholder={hook.hasUrl ? hook.urlMasked : 'https://example.com/hooks/vnvr'}
              bind:value={form.url}
            />
            <span class="vn-field__help">
              {#if hook.hasUrl}
                {t('Saved. Type a new address only to replace it.')}
                <button type="button" class="app-link" disabled={!!busy} onclick={() => remove('url')}>{t('Remove address')}</button>
              {:else}
                {t('The address may hold a key, so it is kept encrypted and shown only by its host.')}
              {/if}
            </span>
          </div>
          <div class="vn-field">
            <label for={fid('secret')}>{t('Signing secret')}</label>
            <input id={fid('secret')} class="vn-input vn-input--mono" type="password" autocomplete="off" spellcheck="false" placeholder={hook.hasSecret ? '••••••••' : t('Optional')} bind:value={form.secret} />
            <span class="vn-field__help">
              {t('Signs each request: header X-VNVR-Signature: sha256=<HMAC of the body>.')}
              {#if hook.hasSecret}
                <button type="button" class="app-link" disabled={!!busy} onclick={() => remove('secret')}>{t('Remove secret')}</button>
              {/if}
            </span>
          </div>
        </div>

        <div class="app-setting">
          <div class="app-setting__label">
            <label class="app-check">
              <input type="checkbox" bind:checked={form.quiet} />
              <span><b>{t('Quiet hours')}</b></span>
            </label>
            <span>{t('Nothing is sent through this channel between these times (this computer’s clock).')}</span>
          </div>
          <div class="app-time-range">
            <input class="vn-input" type="time" aria-label={t('From')} disabled={!form.quiet} bind:value={form.quietStart} />
            <span aria-hidden="true">–</span>
            <input class="vn-input" type="time" aria-label={t('To')} disabled={!form.quiet} bind:value={form.quietEnd} />
          </div>
        </div>

      {#if tried && problems.length}
        <div class="vn-banner vn-banner--danger" role="alert"><TriangleAlert /><div>{#each problems as p (p)}<div>{p}</div>{/each}</div></div>
      {/if}
      {#if error}
        <div class="vn-banner vn-banner--danger" role="alert"><TriangleAlert /><div>{error}</div></div>
      {/if}
      <div class="app-np-actions">
        <div class="app-np-status" role="status">
          {#if notice}<span class="app-np-ok"><CircleCheck />{notice}</span>{/if}
        </div>
        <button type="button" class="vn-btn" disabled={!!busy} onclick={onTest}><Send />{busy === 'test' ? t('Sending…') : t('Send test')}</button>
        <button type="submit" class="vn-btn vn-btn--primary" disabled={!!busy}>{t('Save')}</button>
      </div>
    </form>
  </div>
</section>

<style>
  .app-check { display: inline-flex; align-items: center; gap: var(--space-2); font-size: 14px; cursor: pointer; }
  .app-check b { font-weight: 500; }
  .app-link { border: 0; background: none; padding: 0; color: var(--brand); font: inherit; cursor: pointer; }
  .app-link:disabled { opacity: 0.5; cursor: default; }
  .app-np-ok { display: inline-flex; align-items: center; gap: var(--space-2); font-size: 13px; color: var(--ok); }
  .app-np-ok :global(svg) { width: 18px; height: 18px; }
  .app-np-actions { display: flex; align-items: center; gap: var(--space-2); }
  .app-np-status { flex: 1; min-width: 0; }
  .app-np-fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--space-4) var(--space-5); align-items: start; }
  @media (max-width: 720px) { .app-np-fields { grid-template-columns: minmax(0, 1fr); } }
  .app-np-switch { margin-left: var(--space-2); }
</style>
