<script lang="ts">
  // CPU, RAM and GPU of the running app, at the foot of the left rail, as three small
  // level meters set into the rail. Press them for what is counted.
  import { isMac } from '../lib/zoom.svelte.ts';
  import { t } from '../lib/i18n.svelte.ts';
  import { formatPercent, formatMemory, meters, readUsage, steps, usageTotal, type Usage } from '../lib/usage.ts';

  import Cpu from '@lucide/svelte/icons/cpu';
  import Gpu from '@lucide/svelte/icons/gpu';
  import MemoryStick from '@lucide/svelte/icons/memory-stick';

  const ICON = { CPU: Cpu, RAM: MemoryStick, GPU: Gpu };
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
  const gpu = $derived(total?.gpu ?? null);
  const title = $derived(gpu === null ? t('Processor and memory used by VNVR') : t('Processor, memory and graphics used by VNVR'));
  const bars = $derived(usage ? meters(usage) : []);
  const numbers = $derived(bars.map((m) => `${m.name} ${m.text}`).join(' · '));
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
    <button class="app-usage__btn" aria-expanded={open} aria-label="{title}: {numbers}" title={numbers} onclick={() => (open = !open)}>
      {#each bars as m (m.name)}
        {@const Icon = ICON[m.name]}
        <span class="app-usage__stat app-usage__stat--{m.tone || 'ok'}"><b>{m.short.slice(0, -1)}<small>{m.short.slice(-1)}</small></b><span class="app-usage__meter"><i style:height="{steps(m.level) * 3}px"></i></span><Icon /></span>
      {/each}
    </button>
    {#if open}
      <div class="app-usage__panel" role="dialog" aria-label={title}>
        <b>{title}</b>
        <table>
          <thead><tr><th></th>{#each bars as m (m.name)}{@const Icon = ICON[m.name]}<th scope="col"><span class="app-usage__head"><Icon />{m.name}</span></th>{/each}</tr></thead>
          <tbody>
            {#each parts as p (p.name)}
              <tr><th scope="row">{p.name}</th><td>{formatPercent(p.cpu)}</td><td>{formatMemory(p.memory)}</td>{#if gpu !== null}<td>{formatPercent(p.gpu ?? 0)}</td>{/if}</tr>
            {/each}
          </tbody>
          <tfoot><tr><th scope="row">{t('Total')}</th><td>{formatPercent(total.cpu)}</td><td>{formatMemory(total.memory)}</td>{#if gpu !== null}<td>{formatPercent(gpu)}</td>{/if}</tr></tfoot>
        </table>
        <small>{t('CPU is the share of this whole computer. Other apps are not counted.')}</small>
        {#if gpu !== null}<small>{isMac ? t('GPU is the share of the graphics chip. AI on the Apple Neural Engine and video decoding are not in it.') : t('GPU is the share of the busiest part of the graphics card, such as 3D or video decoding.')}</small>{/if}
      </div>
    {/if}
  </div>
{/if}
