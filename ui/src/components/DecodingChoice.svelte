<script lang="ts">
  // Under the HD/SD choice: how the camera's H.265 is shown on this computer.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import type { ChannelKey } from '../lib/wall.ts';
  import { native } from '../lib/video/native.svelte.ts';
  import { decoding, type Decoding } from '../lib/video/decoding.svelte.ts';

  let { channelKey }: { channelKey: ChannelKey } = $props();

  const channel = $derived(app.lookup(channelKey).channel);
  const stream = $derived(app.streamOf(channelKey));
  const how = $derived(decoding.of(channelKey));
  /** Nothing to choose for a camera without H.265. */
  const shown = $derived(how !== 'auto' || channel?.main.codec === 'h265' || channel?.sub.codec === 'h265' || decoding.sawHevc(channelKey));
  /** In the app's own player, or the webview. */
  const own = $derived(native.available && !app.lookup(channelKey).device?.remote && !native.avoids(`${channelKey}/${stream}`));
  const plays = $derived(own || decoding.plays(channelKey, stream));

  const choices = $derived<{ id: Decoding; label: string; title: string }[]>([
    { id: 'auto', label: t('Auto'), title: t('VNVR picks what this computer can show') },
    { id: 'direct', label: 'H.265', title: t('Play H.265 as it comes: least processor power') },
    { id: 'converted', label: 'H.264', title: t('Convert H.265 to H.264 (the tile shows H265c): works on more computers, uses more processor power') },
  ]);
</script>

{#if shown}
  <div class="app-setting">
    <div class="app-setting__label" id="decoding-label">
      <b>{t('H.265 decoding')}</b>
      <span>{plays ? t('Auto is recommended. On this computer it plays H.265 directly.') : t('Auto is recommended. On this computer it converts to H.264.')}</span>
    </div>
    <div class="vn-seg app-seg--fixed" role="group" aria-labelledby="decoding-label">
      {#each choices as c (c.id)}
        <button aria-pressed={how === c.id} title={c.title} onclick={() => decoding.set(channelKey, c.id)}>{c.label}</button>
      {/each}
    </div>
  </div>
{/if}
