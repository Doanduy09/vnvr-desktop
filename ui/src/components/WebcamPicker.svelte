<script lang="ts">
  // The cameras of this computer: built in, USB, or a phone the system offers
  // as one. Picking one adds it like any other camera.
  import { onMount } from 'svelte';
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { errorText } from '../lib/errors.ts';
  import type { WebcamList } from '../core/index.ts';
  import Info from '@lucide/svelte/icons/info';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import Smartphone from '@lucide/svelte/icons/smartphone';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  let { chosen = $bindable(), name = $bindable(), groupId = $bindable(), disabled = false }: { chosen: string; name: string; groupId: string; disabled?: boolean } = $props();

  let list = $state.raw<WebcamList | null>(null);
  let loading = $state(false);
  let error = $state('');

  async function load() {
    loading = true;
    error = '';
    try {
      list = await app.core!.webcams();
      const free = list.webcams.filter((w) => !w.deviceId);
      if (!free.some((w) => w.id === chosen)) chosen = free.length === 1 ? free[0].id : '';
    } catch (e) {
      error = errorText(e);
    } finally {
      loading = false;
    }
  }
  onMount(load);
</script>

<div class="app-inline wp-head">
  <p>{t('Webcams, cameras plugged in by USB (such as a Sony ZV-E10) or HDMI capture cards on this computer. They work like any other camera: live, recording, AI and events.')}</p>
  <button type="button" class="vn-btn" disabled={loading || disabled} onclick={load}>{#if loading}<LoaderCircle class="app-spin" />{:else}<RefreshCw />{/if}{t('Look again')}</button>
</div>
{#if error}
  <div class="vn-banner vn-banner--danger" role="alert"><TriangleAlert /><div>{error}</div></div>
{:else if list && !list.supported}
  <div class="vn-banner vn-banner--warn"><TriangleAlert /><div>{t('VNVR can use webcams and capture devices on Windows and macOS only.')}</div></div>
{:else if list && !list.webcams.length}
  <div class="vn-card"><p>{t('No camera found on this computer. Plug one in, then look again.')}</p></div>
{:else if list}
  <div class="vn-card app-found" role="radiogroup" aria-label={t('Cameras of this computer')}>
    {#each list.webcams as w (w.id)}
      <label class="vn-row">
        <input type="radio" name="webcam" value={w.id} bind:group={chosen} disabled={!!w.deviceId || disabled} />
        <span class="vn-row__main"><b>{w.name}</b></span>
        {#if w.deviceId}<span class="vn-badge vn-badge--ok"><span class="vn-badge__dot"></span>{t('Added')}</span>{/if}
      </label>
    {/each}
  </div>
{/if}
<p class="wp-phone"><Smartphone size={16} aria-hidden="true" />{t('To use a phone as a camera, pair it with this computer on the Hub page, then turn on its camera in VNVR on the phone.')}</p>
{#if list?.webcams.length}
  <div class="vn-grid">
    <div class="vn-field" style:grid-column={app.groups.length ? undefined : '1 / -1'}>
      <label for="cam-name">{t('Name')}</label>
      <input id="cam-name" class="vn-input" placeholder={t('Optional')} maxlength="100" bind:value={name} {disabled} />
    </div>
    {#if app.groups.length}
      <div class="vn-field">
        <label for="cam-group">{t('Camera group')}</label>
        <select id="cam-group" class="vn-input" bind:value={groupId} {disabled}>
          <option value="">{t('None, on its own')}</option>
          {#each app.groups as g (g.id)}<option value={g.id}>{g.name}</option>{/each}
        </select>
      </div>
    {/if}
  </div>
  <div class="vn-banner wp-note"><Info /><div>
    <p>{t('Everyone who can open this VNVR, including paired phones and computers, can watch this camera. Its light is on while VNVR uses it.')}</p>
    <p>{t('Picture only, no sound. VNVR can watch and record only while this computer is on and awake.')}</p>
    <p>{t('The system may ask whether VNVR may use the camera: choose Allow.')}</p>
  </div></div>
{/if}

<style>
  .wp-head p { flex: 1; margin: 0; }
  .wp-phone { display: flex; align-items: center; gap: var(--space-2); margin: 0; font-size: 13px; color: var(--ink-muted); }
  .wp-phone :global(svg) { flex: none; }
  .wp-note p { margin: 0; }
  .wp-note p + p { margin-top: var(--space-1); }
</style>
