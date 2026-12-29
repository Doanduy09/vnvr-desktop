<script lang="ts">
  // Adding the devices ticked in the scan: asks for the one login, adds them
  // one by one, and offers the ones that did not go in again or skips them.
  import { untrack } from 'svelte';
  import Dialog from './Dialog.svelte';
  import PasswordInput from './PasswordInput.svelte';
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { errorText } from '../lib/errors.ts';
  import { hubDeviceErrorText } from '../lib/hub.ts';
  import { patternName } from '../lib/installer.ts';
  import { foundKey, runBatch, type BatchState } from '../lib/device-batch.ts';
  import type { Found } from '../core/index.ts';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';

  interface Props {
    open: boolean;
    /** The ticked devices, read when the dialog opens. */
    devices: Found[];
    /** The Hub they are added to; '' for this computer. */
    hub?: string;
    states: Record<string, BatchState>;
    /** all: nothing is left to do with the ones it was opened for. */
    onclose: (all: boolean) => void;
  }
  let { open, devices, hub = '', states = $bindable(), onclose }: Props = $props();

  let list = $state.raw<Found[]>([]);
  let username = $state('admin');
  let password = $state('');
  let groupId = $state('');
  let pattern = $state('Cam {nn}');
  let startNumber = $state(1);
  let numbers: Record<string, number> = {};
  let started = $state(false);
  let running = $state(false);
  let stopping = $state(false);
  /** Close was pressed while adding: ask first. */
  let asking = $state(false);
  /** Confirmed: the dialog closes once the device being added is done. */
  let closing = false;

  $effect(() => {
    if (!open) return;
    untrack(() => {
      list = [...devices];
      states = {};
      password = '';
      groupId = hub ? '' : app.addDeviceGroupId;
      startNumber = app.devices.filter((d) => !!d.remote === !!hub).length + 1;
      started = running = stopping = asking = closing = false;
    });
  });

  const stateOf = (f: Found) => states[foundKey(f)]?.state;
  const addedCount = $derived(list.filter((f) => stateOf(f) === 'added').length);
  const failedCount = $derived(list.filter((f) => stateOf(f) === 'failed').length);
  /** Failed, or not reached because of Stop. */
  const left = $derived(list.filter((f) => stateOf(f) !== 'added'));
  const tried = $derived(addedCount + failedCount);
  // Once it has stopped, what needs a decision comes first.
  const rows = $derived(running ? list : [...left, ...list.filter((f) => stateOf(f) === 'added')]);

  /** A device keeps its number however often it is tried. */
  const numberOf = (f: Found) => numbers[foundKey(f)] ?? startNumber + list.indexOf(f);

  async function run(which: Found[]) {
    if (running || !username.trim() || !which.length) return;
    if (!started) numbers = Object.fromEntries(list.map((f, i) => [foundKey(f), startNumber + i]));
    started = running = true;
    stopping = false;
    for (const f of which) states[foundKey(f)] = { state: 'waiting' };
    try {
      for (const f of which) {
        if (stopping || !app.addDeviceOpen) break;
        await runBatch(
          [f],
          { username: username.trim(), password, groupId, pattern, startNumber: numberOf(f) },
          (p) => (hub ? app.core!.remoteAddDevice(p) : app.core!.addDevice(p)),
          (key, s) => (states[key] = s),
        );
      }
      await app.reloadDevices();
    } finally {
      running = asking = false;
      if (closing) onclose(!left.length);
    }
  }

  function close() {
    if (running) asking = true;
    else onclose(!left.length);
  }

  function stopAndClose() {
    closing = stopping = true;
    asking = false;
  }

  function skip(f: Found) {
    delete states[foundKey(f)];
    list = list.filter((x) => x !== f);
    if (!left.length) onclose(addedCount > 0);
  }

  function submit(e: SubmitEvent) {
    e.preventDefault();
    void run(started ? left : list);
  }
</script>

<Dialog {open} title={hub ? t('{count, plural, one {Add # device} other {Add # devices}} to the Hub {hub}', { count: list.length, hub }) : t('{count, plural, one {Add # device} other {Add # devices}}', { count: list.length })} persistent onclose={close}>
  <form id="batch-device-form" class="vn-col" onsubmit={submit} novalidate>
    {#if started}
      <div class="app-ai-dl" role="status">
        <div class="app-ai-dl__row">
          <span>{running ? t('Adding devices… {done} of {total}', { done: tried, total: list.length }) : t('{added} added, {failed} failed', { added: addedCount, failed: failedCount })}</span>
          <span class="app-ai-dl__num">{addedCount}/{list.length}</span>
        </div>
        <div class="app-ai-dl__bar"><div style:width="{list.length ? (tried / list.length) * 100 : 0}%"></div></div>
      </div>
    {/if}

    {#if hub && !started}<p class="app-batch__note">{t('The Hub signs in to each device with this login and keeps it; it is not stored on this computer. Everyone who may see all cameras of the Hub sees the new ones. Too many wrong tries can lock the login on a device.')}</p>{/if}
    {#if !running && (!started || left.length)}
      {#if started}<p class="app-batch__note">{t('Change the login if it was the reason, then try again. Devices you skip are left out.')}</p>{/if}
      <div class="vn-grid app-batch__grid">
        <div class="vn-field">
          <label for="batch-user">{t('User name')}</label>
          <input id="batch-user" class="vn-input" bind:value={username} autocomplete="off" spellcheck="false" autocapitalize="off" />
        </div>
        <div class="vn-field">
          <label for="batch-pw">{t('Password')}</label>
          <PasswordInput id="batch-pw" bind:value={password} autocomplete="off" />
        </div>
        {#if !started}
          <div class="vn-field">
            <label for="batch-pattern">{t('Name pattern')}</label>
            <input id="batch-pattern" class="vn-input vn-input--mono" bind:value={pattern} aria-describedby="batch-pattern-help" />
          </div>
          <div class="vn-field">
            <label for="batch-start">{t('First number')}</label>
            <input id="batch-start" class="vn-input" type="number" min="1" max="9999" bind:value={startNumber} />
          </div>
          {#if app.groups.length && !hub}
            <div class="vn-field" style:grid-column="span 2">
              <label for="batch-group">{t('Camera group')}</label>
              <select id="batch-group" class="vn-input" bind:value={groupId}>
                <option value="">{t('None, on its own')}</option>
                {#each app.groups as g (g.id)}<option value={g.id}>{g.name}</option>{/each}
              </select>
            </div>
          {/if}
        {/if}
      </div>
      {#if !started}
        <p class="vn-field__help" id="batch-pattern-help">
          {t('{n} is the number, {nn} the number with two digits, {host} the address. Empty: keep the device name.')}
          {#if list.length && pattern.trim()}<span class="vn-mono">{patternName(pattern, startNumber, list[0].host)}…</span>{/if}
        </p>
      {/if}
    {/if}

    {#if started}
      <div role="list">
        {#each rows as f (foundKey(f))}
          {@const st = states[foundKey(f)]}
          <div class="vn-row" role="listitem">
            <div class="vn-row__main">
              <b>{patternName(pattern, numberOf(f), f.host) || f.model || f.host}</b>
              <span class="vn-mono">{f.host}</span>
              {#if st?.state === 'failed'}<span class="app-batch__err">{hub ? hubDeviceErrorText(st.error, false) : errorText(st.error)}</span>{/if}
            </div>
            {#if st?.state === 'added'}
              <span class="vn-badge vn-badge--ok">{t('Added')}</span>
            {:else if st?.state === 'adding'}
              <span class="vn-badge vn-badge--brand"><LoaderCircle class="app-spin" />{t('Adding…')}</span>
            {:else if running}
              <span class="vn-badge">{t('Waiting')}</span>
            {:else}
              <button type="button" class="vn-btn vn-btn--soft" disabled={!username.trim()} onclick={() => run([f])}>{t('Try again')}</button>
              <button type="button" class="vn-btn vn-btn--ghost" onclick={() => skip(f)}>{t('Skip')}</button>
            {/if}
          </div>
        {/each}
      </div>
    {/if}
  </form>

  {#snippet footer()}
    {#if running}
      <button class="vn-btn vn-btn--ghost vn-btn--lg" disabled={stopping} onclick={() => (stopping = true)}>{t('Stop')}</button>
    {:else if !started}
      <button class="vn-btn vn-btn--ghost vn-btn--lg" onclick={() => onclose(false)}>{t('Cancel')}</button>
      <button class="vn-btn vn-btn--primary vn-btn--lg" type="submit" form="batch-device-form" disabled={!username.trim()}>{t('{count, plural, one {Add # device} other {Add # devices}}', { count: list.length })}</button>
    {:else if left.length}
      <button class="vn-btn vn-btn--ghost vn-btn--lg" onclick={() => onclose(false)}>{t('Close')}</button>
      <button class="vn-btn vn-btn--primary vn-btn--lg" type="submit" form="batch-device-form" disabled={!username.trim()}>{t('Try all again ({count})', { count: left.length })}</button>
    {:else}
      <button class="vn-btn vn-btn--primary vn-btn--lg" onclick={() => onclose(true)}>{t('Done')}</button>
    {/if}
  {/snippet}
</Dialog>

<Dialog open={open && asking} size="sm" title={t('Stop adding and close?')} onclose={() => (asking = false)}>
  <p>{t('The device being added now is finished first. The ones still waiting are not added. Devices already added stay.')}</p>
  {#snippet footer()}
    <button class="vn-btn" onclick={() => (asking = false)}>{t('Keep adding')}</button>
    <button class="vn-btn vn-btn--primary" onclick={stopAndClose}>{t('Stop and close')}</button>
  {/snippet}
</Dialog>

<style>
  .app-batch__grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .app-batch__note { margin: 0; font-size: 13px; color: var(--ink-muted); }
  .app-batch__err { font-size: 12px; color: var(--danger); }
  .vn-row__main { display: flex; flex-direction: column; }
</style>
