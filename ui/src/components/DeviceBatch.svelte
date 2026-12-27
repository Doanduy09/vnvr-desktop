<script lang="ts">
  // The one login (and group, names) for the devices ticked in the scan, and
  // the queue that adds them one by one.
  import PasswordInput from './PasswordInput.svelte';
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { patternName } from '../lib/installer.ts';
  import { runBatch, type BatchState } from '../lib/device-batch.ts';
  import { toast } from '../lib/toast.svelte.ts';
  import type { Found } from '../core/index.ts';

  let { devices, states = $bindable(), busy = $bindable(false), ready = $bindable(false) }: { devices: Found[]; states: Record<string, BatchState>; busy?: boolean; ready?: boolean } = $props();

  let username = $state('admin');
  let password = $state('');
  let groupId = $state(app.addDeviceGroupId);
  let pattern = $state('Cam {nn}');
  let startNumber = $state(app.devices.length + 1);

  // The button is in the dialog's footer.
  $effect(() => {
    ready = !busy && !!devices.length && !!username.trim();
  });

  async function add(e: SubmitEvent) {
    e.preventDefault();
    if (busy || !username.trim() || !devices.length) return;
    busy = true;
    try {
      const done = await runBatch(
        devices,
        { username: username.trim(), password, groupId, pattern, startNumber },
        (p) => app.core!.addDevice(p),
        (key, s) => (states[key] = s),
        () => !app.addDeviceOpen,
      );
      await app.reloadDevices();
      // The next ones carry on from here.
      startNumber += done.added;
      toast(t('{added} added, {failed} failed', done), done.failed ? { kind: 'danger' } : undefined);
    } finally {
      busy = false;
    }
  }
</script>

<form id="batch-device-form" class="vn-card vn-col" onsubmit={add} novalidate>
  <div class="vn-card__title">{t('One login for the ticked devices')}</div>
  <div class="vn-grid">
    <div class="vn-field">
      <label for="batch-user">{t('User name')}</label>
      <input id="batch-user" class="vn-input" bind:value={username} autocomplete="off" spellcheck="false" autocapitalize="off" disabled={busy} />
    </div>
    <div class="vn-field">
      <label for="batch-pw">{t('Password')}</label>
      <PasswordInput id="batch-pw" bind:value={password} autocomplete="off" disabled={busy} />
    </div>
    <div class="vn-field">
      <label for="batch-pattern">{t('Name pattern')}</label>
      <input id="batch-pattern" class="vn-input vn-input--mono" bind:value={pattern} aria-describedby="batch-pattern-help" disabled={busy} />
    </div>
    <div class="vn-field">
      <label for="batch-start">{t('First number')}</label>
      <input id="batch-start" class="vn-input" type="number" min="1" max="9999" bind:value={startNumber} disabled={busy} />
    </div>
    {#if app.groups.length}
      <div class="vn-field" style:grid-column="span 2">
        <label for="batch-group">{t('Camera group')}</label>
        <select id="batch-group" class="vn-input" bind:value={groupId} disabled={busy}>
          <option value="">{t('None, on its own')}</option>
          {#each app.groups as g (g.id)}<option value={g.id}>{g.name}</option>{/each}
        </select>
      </div>
    {/if}
  </div>
  <p class="vn-field__help" id="batch-pattern-help">
    {t('{n} is the number, {nn} the number with two digits, {host} the address. Empty: keep the device name.')}
    {#if devices.length && pattern.trim()}<span class="vn-mono">{patternName(pattern, startNumber, devices[0].host)}…</span>{/if}
  </p>
</form>
