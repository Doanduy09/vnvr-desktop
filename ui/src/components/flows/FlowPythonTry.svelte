<script lang="ts">
  // Runs the code of a Python block once in the sandbox and shows what came back.
  import type { FlowNode, PythonTried } from '../../core/index.ts';
  import { t, currentLanguage } from '../../lib/i18n.svelte.ts';
  import { app } from '../../lib/app.svelte.ts';
  import { aiErrorText } from '../../lib/ai-text.ts';
  import { flows } from '../../lib/flows/flows.svelte.ts';
  import { camName, sampleValue, tokenLabel } from '../../lib/flows/blocks.ts';
  import { requestText, startOf, tokensIn } from '../../lib/flows/graph.ts';
  import Dialog from '../Dialog.svelte';
  import JsonTree from './JsonTree.svelte';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import Play from '@lucide/svelte/icons/play';

  interface Props {
    node: FlowNode;
    open: boolean;
    onclose: () => void;
  }
  let { node, open, onclose }: Props = $props();
  const cam = $derived(startOf(flows.flow!).cfg.cams?.[0]);
  const asked = $derived(tokensIn(requestText(node)).filter((k) => k !== 'picture'));
  let typed = $state<Record<string, string>>({});
  const value = (k: string) => typed[k] ?? sampleValue(k, flows.data, cam, (kind) => flows.sampleFor(node.id, kind).text);
  let busy = $state(false);
  let error = $state('');
  let got = $state.raw<PythonTried | null>(null);
  let turn = 0;
  async function run() {
    const n = ++turn;
    busy = true;
    error = '';
    got = null;
    try {
      const r = await app.core!.tryPython($state.snapshot(node.cfg), Object.fromEntries(asked.map((k) => [k, value(k)])), node.cfg.picture ? $state.snapshot(cam) : undefined);
      if (n !== turn) return;
      got = r;
      if (r.result) flows.sample(node.id, r.result);
    } catch (e) {
      if (n === turn) error = aiErrorText(e);
    } finally {
      if (n === turn) busy = false;
    }
  }
  function close() {
    turn++;
    busy = false;
    error = '';
    got = null;
    onclose();
  }
</script>

<Dialog {open} title={t('Run the code once')} persistent onclose={close}>
  {#if node.cfg.internet}<div class="vn-banner vn-banner--warn"><div>{t('The code really runs and may send data to the sites you allowed.')}</div></div>{/if}
  {#if asked.length}
    <div class="vals">
      {#each asked as k (k)}
        <div class="vn-field" class:wide={k === 'reply' || k === 'data'}>
          <label for="py-{k}"><code>{k}</code>{#if tokenLabel(k).toLowerCase() !== k}{' '}<span>{tokenLabel(k)}</span>{/if}</label>
          {#if k === 'reply' || k === 'data'}<textarea id="py-{k}" class="vn-input vn-input--mono" rows="3" spellcheck="false" placeholder={'{"id": 1}'} value={value(k)} oninput={(e) => (typed = { ...typed, [k]: e.currentTarget.value })}></textarea>
          {:else}<input id="py-{k}" class="vn-input" autocomplete="off" placeholder={t('Empty')} value={value(k)} oninput={(e) => (typed = { ...typed, [k]: e.currentTarget.value })} />{/if}
        </div>
      {/each}
    </div>
  {/if}
  {#if node.cfg.picture}<p>{cam ? t('With a picture taken now from {camera}.', { camera: camName(flows.data, cam) }) : t('Without a picture, because no camera is chosen yet.')}</p>{/if}
  {#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
  {#if got}
    <section aria-live="polite">
      <div class="res"><span class="vn-badge {got.error ? 'vn-badge--danger' : 'vn-badge--ok'}">{got.error ? t('Failed', { context: 'request' }) : t('Succeeded')}</span><time>{t('{n} s', { n: (got.ms / 1000).toLocaleString(currentLanguage(), { maximumFractionDigits: 2 }) })}</time></div>
      {#if got.error}<pre class="bad">{t(got.error)}</pre>{:else}<h4>Return</h4><JsonTree text={got.result ?? ''} label="Return" />{/if}
      {#if got.log}<h4>Log</h4><pre>{got.log}</pre>{/if}
      {#if !got.error}<p>{t('Later blocks can now use every value it returned.')}</p>{/if}
    </section>
  {/if}
  {#snippet footer()}
    <button class="vn-btn" onclick={close}>{t('Close')}</button>
    <button class="vn-btn vn-btn--primary" disabled={busy} onclick={() => void run()}>{#if busy}<LoaderCircle class="app-spin" />{t('Running')}{:else}<Play />{got ? t('Run again') : t('Run now')}{/if}</button>
  {/snippet}
</Dialog>

<style>
  .vals { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-3); }
  label code { font-family: var(--font-mono); font-size: 13px; }
  label span { color: var(--ink-muted); font-weight: 400; }
  .wide { grid-column: 1 / -1; }
  .vals textarea { height: auto; padding: 8px 10px; resize: vertical; }
  section { display: flex; flex-direction: column; gap: var(--space-2); }
  h4, p { margin: 0; font-size: 13px; line-height: 19px; }
  h4 { font-weight: 600; }
  .res { display: flex; align-items: center; gap: 10px; font-size: 14px; }
  .res time { margin-left: auto; color: var(--ink-muted); }
  pre { margin: 0; padding: 10px 12px; max-height: 220px; overflow: auto; border-radius: var(--radius-md); background: var(--bg-200); font-family: var(--font-mono); font-size: 12px; line-height: 18px; white-space: pre-wrap; overflow-wrap: anywhere; }
  .bad { background: var(--danger-soft); }
  @media (max-width: 560px) { .vals { grid-template-columns: 1fr; } }
</style>
