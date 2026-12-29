<script lang="ts">
  // Take the cameras a recorder lists without a camera on them out of VNVR,
  // many at once, and bring them back. Removing asks first, saying what stops.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { keyOf } from '../lib/wall.ts';
  import { errorText } from '../lib/errors.ts';
  import { toast } from '../lib/toast.svelte.ts';
  import Dialog from './Dialog.svelte';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  const target = $derived(app.channelsDialog);
  const device = $derived(target ? app.device(target.deviceId) : undefined);
  let ticked = $state<Record<number, boolean>>({});
  let confirming = $state(false);
  let busy = $state(false);
  let error = $state('');

  // Each opening starts afresh, with the camera it was opened from ticked.
  $effect(() => {
    ticked = target?.channel === undefined ? {} : { [target.channel]: true };
    confirming = false;
    error = '';
  });

  const chosen = $derived((device?.channels ?? []).filter((c) => ticked[c.index]));
  const offline = $derived((device?.channels ?? []).filter((c) => !c.online));
  const removed = $derived(device?.info.removed?.length ?? 0);
  /** A recorder keeps two cameras; with fewer it would count as a single camera. */
  const tooMany = $derived(!!device && chosen.length > 0 && device.channels.length - chosen.length < 2);

  const allTicked = $derived(!!device && chosen.length === device.channels.length);
  const close = () => (app.channelsDialog = null);

  // With many cameras that are not there, ticking all and unticking the real
  // ones is the short way.
  function tickAll() {
    const on = !allTicked;
    for (const c of device?.channels ?? []) ticked[c.index] = on;
  }

  function tickOffline() {
    for (const c of offline) ticked[c.index] = true;
  }

  async function save(p: { remove?: number[]; restore?: boolean }) {
    const d = device;
    if (!d) return;
    busy = true;
    error = '';
    try {
      await app.core!.setDeviceChannels(d.id, p);
      for (const n of p.remove ?? []) app.removeFromWall(keyOf(d.id, n));
      await app.reloadDevices();
      toast(
        p.restore
          ? t('Removed cameras of {name} are back.', { name: d.name })
          : t('{count, plural, one {# camera} other {# cameras}} removed from {name}.', { count: p.remove!.length, name: d.name }),
      );
      close();
    } catch (err) {
      error = errorText(err);
      confirming = false;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog open={!!device && !confirming} title={device ? t('Cameras of {name}', { name: device.name }) : ''} onclose={close}>
  <div class="vn-col">
    <p class="app-chans__intro">{t('A recorder can list cameras that are not there. Tick the ones to remove from VNVR.')}</p>
    <div class="app-inline">
      <button class="vn-btn vn-btn--secondary" disabled={busy} onclick={tickAll}>{allTicked ? t('Untick all') : t('Tick all')}</button>
      {#if offline.length}
        <button class="vn-btn vn-btn--secondary" disabled={busy} onclick={tickOffline}>{t('Tick cameras with no signal ({count})', { count: offline.length })}</button>
      {/if}
    </div>
    <fieldset class="app-chans__list">
      <legend>{t('{count, plural, one {# camera} other {# cameras}}', { count: device?.channels.length ?? 0 })}</legend>
      {#each device?.channels ?? [] as c (c.index)}
        <label class="app-chans__row">
          <input type="checkbox" bind:checked={ticked[c.index]} disabled={busy} />
          <span class="vn-mono">{c.index}</span>
          <span class="app-chans__name">{c.name}</span>
          <span class="app-chans__state">{c.online ? t('Online') : t('Signal lost')}</span>
        </label>
      {/each}
    </fieldset>
    {#if removed}
      <div class="app-inline">
        <span class="app-chans__intro">{t('{count, plural, one {# camera was removed before.} other {# cameras were removed before.}}', { count: removed })}</span>
        <button class="vn-btn vn-btn--secondary" disabled={busy} onclick={() => void save({ restore: true })}>
          {#if busy}<LoaderCircle class="app-spin" />{/if}{t('Bring them back')}
        </button>
      </div>
    {/if}
    {#if tooMany}<p class="app-chans__intro" role="status">{t('A recorder keeps at least 2 cameras. To remove them all, remove the device.')}</p>{/if}
    {#if error}<div class="vn-banner vn-banner--danger" role="alert"><TriangleAlert /><div>{error}</div></div>{/if}
  </div>
  {#snippet footer()}
    <button class="vn-btn vn-btn--ghost vn-btn--lg" disabled={busy} onclick={close}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--danger vn-btn--lg" disabled={busy || !chosen.length || tooMany} onclick={() => (confirming = true)}>
      {t('Remove {count, plural, one {# camera} other {# cameras}}', { count: chosen.length })}
    </button>
  {/snippet}
</Dialog>

<Dialog
  open={!!device && confirming}
  size="sm"
  title={t('Remove {count, plural, one {# camera} other {# cameras}} from {name}?', { count: chosen.length, name: device?.name ?? '' })}
  onclose={() => (confirming = false)}
>
  <p class="app-chans__names">{chosen.map((c) => `${c.index}. ${c.name}`).join(', ')}</p>
  <p>{t('They leave the camera list and the live wall. VNVR stops recording them, watching them with AI and sending their alerts.')}</p>
  <p>{t('Recordings already on this computer are not deleted, and nothing changes on the recorder. You can bring the cameras back later from this list.')}</p>
  {#snippet footer()}
    <button class="vn-btn vn-btn--ghost vn-btn--lg" disabled={busy} onclick={() => (confirming = false)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--danger vn-btn--lg" disabled={busy} onclick={() => void save({ remove: chosen.map((c) => c.index) })}>
      {#if busy}<LoaderCircle class="app-spin" />{/if}{t('Remove')}
    </button>
  {/snippet}
</Dialog>

<style>
  .app-chans__intro { margin: 0; font-size: 13px; line-height: 18px; color: var(--ink-muted); }
  .app-chans__list { border: 1px solid var(--line-100); border-radius: var(--radius-md); margin: 0; padding: var(--space-2) var(--space-3); display: flex; flex-direction: column; gap: var(--space-1); max-height: 280px; overflow: auto; }
  .app-chans__list legend { font-size: 13px; font-weight: 600; padding: 0 var(--space-1); }
  .app-chans__row { display: flex; align-items: center; gap: var(--space-2); padding: var(--space-1) 0; cursor: pointer; }
  .app-chans__row input { flex: none; }
  .app-chans__name { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .app-chans__state { font-size: 12px; color: var(--ink-muted); }
  .app-chans__names { max-height: 120px; overflow: auto; overflow-wrap: anywhere; }
</style>
