<script lang="ts">
  // Sends the request of an API block once, for real, and shows the answer.
  import type { FlowNode, FlowSent } from '../../core/index.ts';
  import { t, currentLanguage } from '../../lib/i18n.svelte.ts';
  import { app } from '../../lib/app.svelte.ts';
  import { aiErrorText } from '../../lib/ai-text.ts';
  import { flows } from '../../lib/flows/flows.svelte.ts';
  import { camName, tokenLabel } from '../../lib/flows/blocks.ts';
  import { requestText, startOf, tokensIn } from '../../lib/flows/graph.ts';
  import Dialog from '../Dialog.svelte';
  import JsonTree from './JsonTree.svelte';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import Send from '@lucide/svelte/icons/send';

  interface Props {
    node: FlowNode;
    open: boolean;
    onclose: () => void;
  }
  let { node, open, onclose }: Props = $props();
  const cam = $derived(startOf(flows.flow!).cfg.cams?.[0]);
  const used = $derived(tokensIn(requestText(node)));
  const asked = $derived(used.filter((k) => k !== 'picture'));
  const needsPicture = $derived(used.includes('picture') || (node.cfg.body === 'multi' && !!node.cfg.picture && (node.cfg.method ?? 'GET') !== 'GET'));

  let typed = $state<Record<string, string>>({});
  const usual = (k: string): string => {
    switch (k) {
      case 'camera':
        return cam ? camName(flows.data, cam) : t('Camera');
      case 'time':
        return new Date().toLocaleTimeString('en-GB').slice(0, 5);
      case 'plate':
        return '51A12345';
      case 'status':
        return '200';
      case 'reply':
      case 'data':
        return flows.sampleFor(node.id, k).text;
      default:
        return '';
    }
  };
  const value = (k: string) => typed[k] ?? usual(k);

  let busy = $state(false);
  let error = $state('');
  let got = $state.raw<FlowSent | null>(null);
  let turn = 0;
  async function send() {
    const n = ++turn;
    busy = true;
    error = '';
    got = null;
    try {
      const r = await app.core!.sendFlowRequest($state.snapshot(node.cfg), Object.fromEntries(asked.map((k) => [k, value(k)])), needsPicture ? $state.snapshot(cam) : undefined);
      if (n !== turn) return;
      got = r;
      flows.sample(node.id, r.body);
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
  const ok = $derived(!!got && got.status >= 200 && got.status < 300);
</script>

<Dialog {open} title={t('Send once to see the answer')} persistent onclose={close}>
  <div class="vn-banner vn-banner--warn"><div>{t('The request really goes out: the other system may save, change or delete something, as it would when the scenario runs.')}</div></div>
  <p class="to"><b>{node.cfg.method ?? 'GET'}</b> <span>{got?.sentUrl ?? node.cfg.url}</span></p>
  {#if asked.length}
    <div class="vals">
      {#each asked as k (k)}
        <div class="vn-field" class:wide={k === 'reply' || k === 'data'}>
          <label for="send-{k}"><code>{k}</code>{#if tokenLabel(k).toLowerCase() !== k}{' '}<span>{tokenLabel(k)}</span>{/if}</label>
          {#if k === 'reply' || k === 'data'}<textarea id="send-{k}" class="vn-input vn-input--mono" rows="3" spellcheck="false" placeholder={'{"id": 1}'} value={value(k)} oninput={(e) => (typed = { ...typed, [k]: e.currentTarget.value })}></textarea>
          {:else}<input id="send-{k}" class="vn-input" autocomplete="off" placeholder={t('Empty')} value={value(k)} oninput={(e) => (typed = { ...typed, [k]: e.currentTarget.value })} />{/if}
        </div>
      {/each}
    </div>
  {/if}
  {#if needsPicture}<p>{cam ? t('With a picture taken now from {camera}.', { camera: camName(flows.data, cam) }) : t('Without a picture, because no camera is chosen yet.')}</p>{/if}
  {#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
  {#if got}
    <section aria-live="polite">
      <div class="res"><span class="vn-badge {ok ? 'vn-badge--ok' : 'vn-badge--danger'}">HTTP {got.status}</span><span>{ok ? t('Goes on as “Succeeded”') : t('Goes on as “Failed”')}</span><time>{t('{n} s', { n: (got.ms / 1000).toLocaleString(currentLanguage(), { maximumFractionDigits: 2 }) })}</time></div>
      <JsonTree text={got.body} label="Response" />
      {#if got.cut}<p>{t('The answer is long: only its beginning is shown.')}</p>{/if}
      <p>{t('Later blocks can now use every value in this answer, also when the call failed.')}</p>
      {#if got.sentBody}<details><summary>{t('What was sent')}</summary><JsonTree text={got.sentBody} label={t('What was sent')} /></details>{/if}
    </section>
  {/if}
  {#snippet footer()}
    <button class="vn-btn" onclick={close}>{t('Close')}</button>
    <button class="vn-btn vn-btn--primary" disabled={busy} onclick={() => void send()}>{#if busy}<LoaderCircle class="app-spin" />{t('Sending')}{:else}<Send />{got ? t('Send again') : t('Send now')}{/if}</button>
  {/snippet}
</Dialog>

<style>
  .to { font-family: var(--font-mono); font-size: 13px; line-height: 19px; overflow-wrap: anywhere; }
  .to b { color: var(--ink); }
  .vals { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-3); }
  label code { font-family: var(--font-mono); font-size: 13px; }
  label span { color: var(--ink-muted); font-weight: 400; }
  .wide { grid-column: 1 / -1; }
  .vals textarea { height: auto; padding: 8px 10px; resize: vertical; }
  section { display: flex; flex-direction: column; gap: var(--space-3); }
  .res { display: flex; align-items: center; gap: 10px; font-size: 14px; }
  .res time { margin-left: auto; color: var(--ink-muted); }
  summary { cursor: pointer; font-size: 13px; font-weight: 600; color: var(--brand); margin-bottom: 8px; }
  @media (max-width: 560px) { .vals { grid-template-columns: 1fr; } }
</style>
