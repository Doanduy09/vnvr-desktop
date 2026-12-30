<script lang="ts">
  // A block other systems start the scenario with: the address to call, what
  // to keep of what they send, and the port of this computer.
  import type { FlowCalls, FlowNode } from '../../core/index.ts';
  import { t } from '../../lib/i18n.svelte.ts';
  import { app } from '../../lib/app.svelte.ts';
  import { aiErrorText } from '../../lib/ai-text.ts';
  import { toast } from '../../lib/toast.svelte.ts';
  import { flows } from '../../lib/flows/flows.svelte.ts';
  import { callUrl, newKey } from '../../lib/flows/call.ts';
  import { jsonError } from '../../lib/flows/json.ts';
  import { readNumber } from '../../lib/flows/numbers.ts';
  import { tokenLabel } from '../../lib/flows/blocks.ts';
  import JsonEditor from './JsonEditor.svelte';
  import JsonTree from './JsonTree.svelte';
  import Dialog from '../Dialog.svelte';
  import Copy from '@lucide/svelte/icons/copy';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';

  let { node }: { node: FlowNode } = $props();
  const c = $derived(node.cfg);
  const id = (k: string) => `flow-${node.id}-${k}`;

  let calls = $state<FlowCalls | null>(null);
  let error = $state('');
  let secure = $state(false);
  let renew = $state(false);
  let badPort = $state(false);
  let busy = $state(false);
  // Again when the scenario is turned on or off.
  const on = $derived(!!flows.flow?.on);
  $effect(() => {
    void on;
    void load();
  });
  async function load() {
    try {
      calls = await app.core!.flowCalls();
      error = '';
    } catch (e) {
      error = aiErrorText(e);
    }
  }
  const seen = $derived(flows.sampleOf(node.id));
  let pasting = $state(false);
  let pasted = $state('');
  let none = $state(false);
  async function fetchLast() {
    try {
      const l = (await app.core!.flowCalls(c.key ?? '')).last;
      none = !l;
      if (l) flows.sample(node.id, l.body);
    } catch (e) {
      error = aiErrorText(e);
    }
  }
  let newPort = $state(0);
  let portEl = $state<HTMLInputElement>();
  function typedPort(el: HTMLInputElement) {
    const v = readNumber(el.value, 1, 1024, 65535);
    badPort = v === null;
    if (v === null || v === calls?.port) return;
    if (calls?.open) newPort = v;
    else void setPort(v);
  }
  function keepPort() {
    newPort = 0;
    if (portEl) portEl.value = String(calls?.port ?? '');
  }
  async function setPort(v: number) {
    newPort = 0;
    busy = true;
    try {
      calls = await app.core!.setFlowCallPort(v);
      error = '';
      toast(t('Port changed. Update the address in the systems that call it.'));
    } catch (e) {
      error = aiErrorText(e);
    } finally {
      busy = false;
    }
  }
  const hosts = $derived(calls?.addresses.length ? calls.addresses : ['127.0.0.1']);
  const url = (host: string) => callUrl(secure, host, calls!.port, c.key ?? '');
  const example = $derived(calls ? `curl ${secure ? '-k ' : ''}-X POST ${url(hosts[0]!)} -H "Content-Type: application/json" -d '{"door":"back"}'` : '');
  async function copy(s: string) {
    try {
      await navigator.clipboard.writeText(s);
      toast(t('Copied.'));
    } catch {
      toast(t('Could not copy. Select the text and copy it.'), { kind: 'danger' });
    }
  }
</script>

{#snippet line(s: string, label: string)}
  <div class="line"><code>{s}</code><button type="button" class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={label} title={label} onclick={() => void copy(s)}><Copy /></button></div>
{/snippet}

{#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
{#if calls}
  {#if calls.error}<div class="vn-banner vn-banner--danger" role="alert"><div>{t('Another program uses port {port}, so no call gets through. Choose another port below.', { port: calls.port })}</div></div>{/if}
  <div class="vn-field">
    <span class="label">Webhook URL</span>
    <div class="vn-seg" role="group" aria-label="Webhook URL">
      <button type="button" aria-pressed={!secure} onclick={() => (secure = false)}>HTTP</button>
      <button type="button" aria-pressed={secure} onclick={() => (secure = true)}>HTTPS</button>
    </div>
    {#each hosts as h (h)}{@render line(url(h), t('Copy the address'))}{/each}
    <span class="vn-field__help">{secure ? t('Encrypted, with a certificate this computer made itself. The calling system has to accept a self-signed certificate.') : t('Works with everything on your own network, but is not encrypted.')}</span>
    <span class="vn-field__help">{t('The address holds a secret key. Whoever has it can start this scenario, so share it only with the system that calls.')}</span>
    <button type="button" class="vn-btn vn-btn--soft start" onclick={() => (renew = true)}><RefreshCw />{t('Make a new key')}</button>
  </div>
  <div class="vn-field">
    <span class="label">{t('Try it from a terminal')}</span>
    {@render line(example, t('Copy the command'))}
    <span class="vn-field__help">{t('GET, POST and PUT all work. It answers only while the scenario is on, so save it and turn it on first.')}</span>
  </div>
{/if}
<div class="vn-field">
  <span class="label">{t('Data received')}</span>
  <div class="two">
    <button type="button" class="vn-btn vn-btn--soft" onclick={() => void fetchLast()}><RefreshCw />{t('Get the last call')}</button>
    <button type="button" class="vn-btn vn-btn--ghost" aria-expanded={pasting} onclick={() => (pasting = !pasting)}>{t('Paste a sample')}</button>
  </div>
  {#if none && !seen}<span class="vn-field__help" role="status">{t('Nothing has called this address since VNVR was started.')}</span>{/if}
  {#if pasting}
    <JsonEditor label={t('Sample data')} value={pasted} placeholder={'{"door": "back"}'} onchange={(s) => { pasted = s; if (!jsonError(s)) flows.sample(node.id, s); }} />
  {/if}
  {#if seen}
    <span class="vn-field__help">{t('Choose a value to keep only that one, or leave all of it for later blocks.')}</span>
    <JsonTree text={seen} label={t('Data received')} picked={c.pick} onpick={(p) => flows.set({ pick: c.pick === p ? undefined : p })} />
  {/if}
</div>
<div class="vn-field">
  <label for={id('pick')}>{t('Value to keep of what is sent')}</label>
  <input id={id('pick')} class="vn-input vn-input--mono" maxlength="200" autocomplete="off" spellcheck="false" placeholder={t('Optional, for example data.0.name')} value={c.pick ?? ''} oninput={(e) => flows.set({ pick: e.currentTarget.value.trim() || undefined }, 'pick')} onblur={() => flows.stopTyping()} />
  <span class="vn-field__help">{t('Later blocks can use it as “{name}”. Left empty, everything that was sent is kept.', { name: tokenLabel('data') })}</span>
</div>
{#if calls}
  <div class="vn-field">
    <label for={id('port')}>Port</label>
    <input id={id('port')} class="vn-input" inputmode="numeric" autocomplete="off" disabled={busy} aria-invalid={badPort} bind:this={portEl} value={calls.port} onchange={(e) => typedPort(e.currentTarget)} />
    {#if badPort}<span class="vn-field__help bad" role="alert">{t('Enter a number from {min} to {max}.', { min: 1024, max: 65535 })}</span>{/if}
    <span class="vn-field__help">{t('Shared by all scenarios. If the system’s firewall asks, allow VNVR on private networks.')}</span>
  </div>
{/if}
<p class="note">{t('Only this computer and your own network can call. To be called from the internet over HTTPS, put a tunnel such as Cloudflare Tunnel or a reverse proxy in front of this address. Do not open the port on your router.')}</p>

<Dialog open={renew} title={t('Make a new key?')} onclose={() => (renew = false)}>
  <p class="ask">{t('Once you save, the old address stops working. Every system that calls this scenario needs the new one.')}</p>
  {#snippet footer()}
    <button class="vn-btn" onclick={() => (renew = false)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" onclick={() => { flows.set({ key: newKey() }); renew = false; }}>{t('Make a new key')}</button>
  {/snippet}
</Dialog>

<Dialog open={!!newPort} title={t('Change to port {port}?', { port: newPort })} onclose={keepPort}>
  <p class="ask">{t('Port {port} closes at once. Every system that calls a scenario on this computer has to be given the new address.', { port: calls?.port ?? '' })}</p>
  {#snippet footer()}
    <button class="vn-btn" onclick={keepPort}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" onclick={() => void setPort(newPort)}>{t('Change the port')}</button>
  {/snippet}
</Dialog>

<style>
  .label, .vn-field label { font-size: 13px; font-weight: 600; line-height: 18px; }
  .vn-input { height: 36px; font-size: 13px; }
  .vn-seg, .start { align-self: flex-start; }
  .line { display: flex; align-items: center; gap: 4px; padding: 6px 4px 6px 10px; border: 1px solid var(--line-100); border-radius: var(--radius-md); background: var(--bg-200); }
  .line code { flex: 1; min-width: 0; font-family: var(--font-mono); font-size: 12px; line-height: 18px; overflow-wrap: anywhere; user-select: text; }
  .two { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
  .bad { color: var(--danger); }
  .note { margin: 0; padding: 10px 12px; border-radius: var(--radius-md); background: var(--bg-200); font-size: 13px; line-height: 19px; }
  .ask { margin: 0; }
</style>
