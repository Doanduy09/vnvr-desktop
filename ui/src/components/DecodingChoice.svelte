<script lang="ts">
  // Under the HD/SD choice: how the camera's video is shown on this computer.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import type { ChannelKey } from '../lib/wall.ts';
  import { native } from '../lib/video/native.svelte.ts';
  import { decoding, type Decoding } from '../lib/video/decoding.svelte.ts';

  let { channelKey }: { channelKey: ChannelKey } = $props();

  const channel = $derived(app.lookup(channelKey).channel);
  const stream = $derived(app.streamOf(channelKey));
  const how = $derived(decoding.of(channelKey));
  const pictures = $derived(decoding.compat(channelKey, stream));
  /** Only an H.265 camera has a decoder to choose; any can be shown as pictures. */
  const hevc = $derived(how === 'direct' || how === 'converted' || channel?.main.codec === 'h265' || channel?.sub.codec === 'h265' || decoding.sawHevc(channelKey));
  /** In the app's own player, or the webview. */
  const own = $derived(native.available && !app.lookup(channelKey).device?.remote && !native.avoids(`${channelKey}/${stream}`));
  const plays = $derived(own || decoding.plays(channelKey, stream));

  const all = $derived<{ id: Decoding; label: string; title: string }[]>([
    { id: 'auto', label: t('Auto'), title: t('VNVR picks what this computer can show') },
    { id: 'direct', label: 'H.265', title: t('Play H.265 as it comes: least processor power') },
    { id: 'converted', label: 'H.264', title: t('Convert H.265 to H.264 (the tile shows H265c): works on more computers, uses more processor power') },
    { id: 'compat', label: 'JPEG', title: t('Compatibility mode: pictures instead of video, without sound. Works on any computer.') },
  ]);
  const choices = $derived(hevc ? all : all.filter((c) => c.id === 'auto' || c.id === 'compat'));
</script>

{#if channel}
  <!-- Four choices leave no room for the text beside them. -->
  <div class="app-setting" class:app-setting--stack={hevc}>
    <div class="app-setting__label" id="decoding-label">
      <b>{t('Video decoding')}</b>
      <span>{pictures ? t('Compatibility mode: pictures instead of video, without sound. Uses more processor power.') : !hevc ? t('Auto is recommended. Choose JPEG if the picture does not show.') : plays ? t('Auto is recommended. On this computer it plays H.265 directly.') : t('Auto is recommended. On this computer it converts to H.264.')}</span>
    </div>
    <div class="vn-seg app-seg--fixed" role="group" aria-labelledby="decoding-label">
      {#each choices as c (c.id)}
        <button aria-pressed={how === c.id} title={c.title} onclick={() => decoding.set(channelKey, c.id)}>{c.label}</button>
      {/each}
    </div>
  </div>
{/if}
