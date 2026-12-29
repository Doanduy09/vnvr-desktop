<script lang="ts">
  // The folder recordings go to. Another folder is tried first (it writes a
  // test file), and a dialog says what it is like and, for a NAS or a network
  // drive, what can go wrong, before anything changes.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { errorText } from '../lib/errors.ts';
  import { bytesText } from '../lib/cloud.ts';
  import { isTauri } from '../core/tauri.ts';
  import type { RecordingConfig, RecordingFolderCheck } from '../core/index.ts';
  import Dialog from './Dialog.svelte';
  import PasswordInput from './PasswordInput.svelte';
  import FolderOpen from '@lucide/svelte/icons/folder-open';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  let { config, onchange }: { config: RecordingConfig; onchange: (c: RecordingConfig) => void } = $props();

  /** What is typed; null follows the folder in use. */
  let typed = $state<string | null>(null);
  const dir = $derived(typed ?? config.dir);
  const next = $derived(dir.trim());
  const changed = $derived(!!next && next !== config.dir);
  // \\server\share: the Windows service signs in to it by itself.
  const share = $derived(next.startsWith('\\\\'));
  let username = $state('');
  let password = $state('');
  const login = $derived(share && username.trim() ? { username: username.trim(), password } : undefined);

  let checking = $state(false);
  let saving = $state(false);
  let error = $state('');
  let found = $state.raw<RecordingFolderCheck | null>(null);

  /** Slower than this, a few HD cameras do not fit. */
  const SLOW = 10e6;

  async function pick() {
    const { invoke } = await import('@tauri-apps/api/core');
    const p = await invoke<string | null>('pick_folder', { title: t('Choose where recordings go') }).catch(() => null);
    if (p) typed = p;
  }

  async function check(to: string) {
    typed = to;
    checking = true;
    error = '';
    try {
      found = await app.core!.checkRecordingFolder(to, login);
    } catch (e) {
      error = errorText(e);
    } finally {
      checking = false;
    }
  }

  async function save() {
    if (!found) return;
    saving = true;
    error = '';
    try {
      const c = await app.core!.setRecordingConfig({ dir: found.dir, ...(login && { login }) });
      app.recording = c;
      typed = null;
      username = password = '';
      onchange(c);
    } catch (e) {
      error = errorText(e);
    } finally {
      saving = false;
      found = null;
    }
  }
</script>

{#if config.offline}
  <div class="vn-banner vn-banner--warn" role="alert"><TriangleAlert /><div>
    <b>{t('The recording folder is not connected.')}</b>
    {#if config.fallback}{t('Recordings go to {folder} for now. VNVR goes back to the chosen folder by itself when it is connected again.', { folder: config.fallback })}{/if}
  </div></div>
{/if}
<div class="app-setting app-setting--stack">
  <label class="app-setting__label" for="rec-dir"><b>{t('Folder')}</b><span>{t('A separate disk in this computer is best. A NAS or network drive also works, with risks that are shown before you choose it.')}</span></label>
  <div class="app-inline">
    <input id="rec-dir" class="vn-input vn-mono" value={dir} oninput={(e) => (typed = e.currentTarget.value)} spellcheck="false" disabled={checking || saving} />
    {#if isTauri()}<button class="vn-btn" disabled={checking || saving} onclick={() => void pick()}><FolderOpen />{t('Choose folder')}</button>{/if}
  </div>
  {#if changed && share}
    <div class="rf-login">
      <label for="rec-user">{t('User name on the NAS')}<input id="rec-user" class="vn-input" bind:value={username} autocomplete="off" spellcheck="false" placeholder={t('Optional')} disabled={checking || saving} /></label>
      <label for="rec-pass">{t('Password')}<PasswordInput id="rec-pass" bind:value={password} disabled={checking || saving} /></label>
    </div>
  {/if}
  <div class="app-inline">
    <button class="vn-btn" disabled={!changed || checking || saving} onclick={() => void check(next)}>
      {#if checking}<LoaderCircle class="app-spin" />{t('Trying the folder…')}{:else}{t('Use this folder')}{/if}
    </button>
    {#if config.defaultDir && config.dir !== config.defaultDir}
      <button class="vn-btn vn-btn--ghost" disabled={checking || saving} onclick={() => void check(config.defaultDir!)}>{t('Back to the default folder')}</button>
    {/if}
  </div>
  {#if error}<div class="vn-banner vn-banner--danger" role="alert"><TriangleAlert /><div>{error}</div></div>{/if}
</div>

<Dialog open={!!found} title={found?.network ? t('Record to a network folder?') : t('Change the recording folder?')} onclose={() => (found = null)}>
  {#if found}
    <dl class="rf-facts">
      <dt>{t('Now')}</dt><dd class="vn-mono">{config.dir}</dd>
      <dt>{t('New folder')}</dt><dd class="vn-mono">{found.dir}</dd>
      <dt>{t('Where it is')}</dt><dd>{found.network ? t('On another machine, over the network') : t('On a disk of this computer')}</dd>
      <dt>{t('Disk space')}</dt><dd>{t('{free} free of {total}', { free: bytesText(found.free), total: bytesText(found.total) })}</dd>
      <dt>{t('Writing speed')}</dt><dd>{t('{speed}/s', { speed: bytesText(found.speed) })}</dd>
    </dl>
    {#if found.speed < SLOW}
      <div class="vn-banner vn-banner--warn" role="alert"><TriangleAlert /><div>{t('This folder is slow. With several HD cameras, recordings may have gaps.')}</div></div>
    {/if}
    {#if found.network}
      <div class="vn-banner vn-banner--danger"><TriangleAlert /><div><b>{t('A network folder is less safe than a disk in this computer.')}</b></div></div>
      <ul class="app-confirm-list">
        <li>{t('If the NAS or the network goes down, VNVR tells you and records to {folder} until it is back. Around a minute of video can be lost at the switch.', { folder: config.defaultDir ?? t('the default folder') })}</li>
        <li>{t('Meanwhile this computer’s disk fills up. When space runs low there, the oldest recordings in that folder are deleted.')}</li>
        <li>{t('What was recorded there is not moved to the NAS afterwards. It still plays in VNVR.')}</li>
        <li>{t('Recordings on the NAS cannot be watched while it is not connected.')}</li>
        <li>{t('Every recording camera sends video over the network all the time, about 2 to 8 Mb/s in HD. Use a cable, not Wi-Fi, and turn off the NAS’s sleep mode.')}</li>
        <li>{t('Recordings are not encrypted. Anyone who can open this folder can watch or delete them.')}</li>
      </ul>
    {/if}
    <p class="app-settings__note">{t('Recordings made so far stay in the old folder and still play. New ones go to the new folder.')}</p>
  {/if}
  {#snippet footer()}
    <button class="vn-btn vn-btn--ghost vn-btn--lg" onclick={() => (found = null)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--lg" class:vn-btn--danger={found?.network} class:vn-btn--primary={!found?.network} disabled={saving} onclick={() => void save()}>{found?.network ? t('Accept the risks and use it') : t('Use this folder')}</button>
  {/snippet}
</Dialog>

<style>
  .rf-login { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-3); font-size: 13px; }
  .rf-login label { display: grid; gap: var(--space-1); }
  .rf-facts { display: grid; grid-template-columns: max-content 1fr; gap: var(--space-2) var(--space-4); margin: 0; font-size: 13px; }
  .rf-facts dt { color: var(--ink-muted); }
  .rf-facts dd { margin: 0; overflow-wrap: anywhere; }
</style>
