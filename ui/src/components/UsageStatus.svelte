<script lang="ts">
  // CPU and RAM of the running app, at the foot of the left rail: seen on every
  // page and costs the video no height. Press it for what is counted.
  import { t } from '../lib/i18n.svelte.ts';
  import { formatCpu, formatMemory, readUsage, usageTotal, type Usage } from '../lib/usage.ts';

  const EVERY_MS = 3000;
  let usage = $state<Usage | null>(null);
  let open = $state(false);
  let root = $state<HTMLElement>();

  $effect(() => {
    let busy = false;
    let stopped = false;
    async function sample() {
      // Nothing to measure for while the window is hidden.
      if (busy || document.hidden) return;
      busy = true;
      try {
        const u = await readUsage();
        if (!stopped) usage = u;
      } catch {
        if (!stopped) usage = null;
      }
      busy = false;
    }
    void sample();
    const id = setInterval(() => void sample(), EVERY_MS);
    return () => {
      stopped = true;
      clearInterval(id);
    };
  });

  const total = $derived(usage ? usageTotal(usage) : null);
  const parts = $derived(
    usage
      ? [
          { name: t('App window'), ...usage.app },
          { name: t('VNVR service'), ...usage.service },
          { name: t('Video and AI helpers'), ...usage.helpers },
        ]
      : [],
  );
</script>

<svelte:window
  onpointerdown={(e) => {
    if (open && !root?.contains(e.target as Node)) open = false;
  }}
  onkeydown={(e) => {
    if (open && e.key === 'Escape') open = false;
  }}
/>

{#if total}
  <div class="app-usage" bind:this={root}>
    <button class="app-usage__btn" aria-expanded={open} title={t('Processor and memory used by VNVR')} onclick={() => (open = !open)}>
      <span class="app-usage__stat"><small>CPU</small><b>{formatCpu(total.cpu)}</b></span>
      <span class="app-usage__stat"><small>RAM</small><b>{formatMemory(total.memory)}</b></span>
    </button>
    {#if open}
      <div class="app-usage__panel" role="dialog" aria-label={t('Processor and memory used by VNVR')}>
        <b>{t('Processor and memory used by VNVR')}</b>
        <table>
          <thead><tr><th></th><th scope="col">CPU</th><th scope="col">RAM</th></tr></thead>
          <tbody>
            {#each parts as p (p.name)}
              <tr><th scope="row">{p.name}</th><td>{formatCpu(p.cpu)}</td><td>{formatMemory(p.memory)}</td></tr>
            {/each}
          </tbody>
          <tfoot><tr><th scope="row">{t('Total')}</th><td>{formatCpu(total.cpu)}</td><td>{formatMemory(total.memory)}</td></tr></tfoot>
        </table>
        <small>{t('CPU is the share of this whole computer. Other apps are not counted.')}</small>
      </div>
    {/if}
  </div>
{/if}
