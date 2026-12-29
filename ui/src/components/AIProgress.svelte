<script lang="ts">
  // The download of the model being added, then its check. It can be stopped.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';

  interface Props {
    /** The whole size, when it is known before the download starts. */
    bytes?: number;
  }
  let { bytes = 0 }: Props = $props();

  let done = $state(0);
  let total = $state(0);
  let stopping = $state(false);
  const all = $derived(total || bytes);
  const checking = $derived(all > 0 && done >= all);
  const mb = (n: number) => (n / 1e6).toFixed(1);

  $effect(() => app.core?.onAIAddProgress((p) => { done = p.done; total = p.total; }));

  function stop() {
    stopping = true;
    void app.core?.aiAddCancel().catch(() => (stopping = false));
  }
</script>

<div class="app-ai-dl" role="status">
  <div class="app-ai-dl__row">
    <span>{stopping ? t('Stopping…') : checking ? t('Trying the model…') : t('Downloading…')}</span>
    <span class="app-ai-dl__num">{all ? t('{done} of {total} MB', { done: mb(Math.min(done, all)), total: mb(all) }) : done ? t('{done} MB', { done: mb(done) }) : ''}</span>
  </div>
  <div class="app-ai-dl__bar"><div style:width={`${all ? Math.min(100, (done / all) * 100) : 4}%`}></div></div>
  <div><button type="button" class="vn-btn vn-btn--ghost" disabled={stopping} onclick={stop}>{t('Stop')}</button></div>
</div>
