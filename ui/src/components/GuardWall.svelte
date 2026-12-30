<script lang="ts">
  // The Monitoring switch over the grid: boxes on every camera on screen that
  // has AI on.
  import Settings2 from '@lucide/svelte/icons/sliders-horizontal';
  import GuardMenu, { type GuardChoice } from './GuardMenu.svelte';
  import { aiCams, aiOn } from '../lib/ai-cams.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { t } from '../lib/i18n.svelte.ts';
  import { parseKey, type ChannelKey } from '../lib/wall.ts';

  let { keys }: { keys: ChannelKey[] } = $props();

  const count = $derived(keys.filter((k) => {
    const c = parseKey(k);
    return !!aiOn(aiCams.status, c.deviceId, c.channel);
  }).length);
  const readers = $derived(keys.some((k) => {
    const c = parseKey(k);
    return !!aiOn(aiCams.status, c.deviceId, c.channel)?.readPlates;
  }));
  /** The selected camera, while it is on this page. */
  const camera = $derived(app.selected && keys.includes(app.selected) ? parseKey(app.selected) : undefined);
  const setUp = () =>
    app.follow(() => {
      app.aiTab = 'cameras';
      app.page = 'ai';
    });
  const choices = $derived.by((): GuardChoice[] => {
    const no = !aiCams.status ? t('Loading…') : count ? '' : t('AI is not on for any camera on this page.');
    const go = aiCams.status && !count ? setUp : undefined;
    return [
      { id: 'person', label: t('People'), no, go, part: 'detect' },
      { id: 'vehicle', label: t('Vehicles'), no, go, part: 'detect' },
      { id: 'other', label: t('Other objects'), no, go, part: 'detect' },
      { id: 'count', label: t('Counting lines and totals'), no, go, part: 'detect' },
      { id: 'plates', label: t('Plates just read'), no: no || (readers ? '' : t('No camera on this page reads plates.')), go: go ?? (readers ? undefined : setUp), part: count ? 'plates' : 'detect' },
      { id: 'zones', label: t('Zones'), no, go, part: 'detect' },
      { id: 'events', label: t('Detections column on the right'), no, go, part: 'detect' },
    ];
  });
</script>

<GuardMenu {choices} {camera}>
  {#snippet more(_close, open)}
    {#if !camera}<p class="gw-note">{t('Click a camera first to turn its AI on or off here.')}</p>{/if}
    {#if count}<p class="gw-note">{t('{count, plural, one {# camera on this page has AI on.} other {# cameras on this page have AI on.}}', { count })}</p>{/if}
    <button type="button" class="vn-btn vn-btn--sm gw-setup" onclick={open ?? setUp}><Settings2 />{t('Monitoring settings')}</button>
  {/snippet}
</GuardMenu>

<style>
  .gw-note { margin: var(--space-3) 0 0; font-size: 11px; color: var(--ink-muted); }
  .gw-setup { width: 100%; justify-content: center; margin-top: var(--space-3); }
</style>
