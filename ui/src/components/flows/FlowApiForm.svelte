<script lang="ts">
  // The request of an API block: address, parameters, headers, body, and what
  // to keep of the answer. The words of HTTP and JSON stay English in every
  // language, and values to fill in show as they are sent: {plate}.
  import type { FlowCfg, FlowNode, FlowPair } from '../../core/index.ts';
  import { t } from '../../lib/i18n.svelte.ts';
  import { flows } from '../../lib/flows/flows.svelte.ts';
  import { isToken, stored, tokenLabel, tokens } from '../../lib/flows/blocks.ts';
  import FlowSend from './FlowSend.svelte';
  import FlowValues from './FlowValues.svelte';
  import JsonEditor from './JsonEditor.svelte';
  import JsonTree from './JsonTree.svelte';
  import Send from '@lucide/svelte/icons/send';
  import Plus from '@lucide/svelte/icons/plus';
  import X from '@lucide/svelte/icons/x';

  let { node }: { node: FlowNode } = $props();
  const c = $derived(node.cfg);
  const id = (k: string) => `flow-${node.id}-${k}`;
  const done = () => flows.stopTyping();
  const set = (p: Partial<FlowCfg>, typing = '') => flows.set(p, typing);
  const sends = $derived((c.method ?? 'GET') !== 'GET');

  type List = 'query' | 'headers' | 'fields';
  const change = (k: List, i: number, p: Partial<FlowPair>) => set({ [k]: (c[k] ?? []).map((x, j) => (j === i ? { ...x, ...p } : x)) }, `${k}${i}`);

  /** Where a value to fill in goes: the field last written in. */
  let last: { el: HTMLInputElement | HTMLTextAreaElement; put: (s: string) => void } | null = null;
  const at = (put: (s: string) => void) => (e: FocusEvent) => (last = { el: e.currentTarget as HTMLInputElement, put });
  function add(k: string, path = '') {
    const label = k + (path && `.${path}`), name = path.split('.').at(-1) || k;
    const f = last?.el.isConnected ? last : null;
    if (!f) {
      const raw = (c.raw ?? '').trimEnd();
      // As a field of its own, so the JSON stays valid.
      if (sends && c.body === 'json') set({ raw: raw && !raw.endsWith('}') ? `${raw}"{${label}}"` : `${raw.slice(0, -1).trimEnd() || '{'}${/^\{?\s*\}?$/.test(raw) ? '' : ','}\n  ${JSON.stringify(name)}: "{${label}}"\n}` });
      else if (sends && c.body === 'text') set({ raw: `${c.raw ?? ''}${stored(`{${label}}`)}` });
      else set({ url: `${c.url ?? ''}${stored(`{${label}}`)}` });
      return;
    }
    const v = f.el.value, i = f.el.selectionStart ?? v.length;
    f.put(`${v.slice(0, i)}{${label}}${v.slice(i)}`);
    f.el.focus();
    const to = i + label.length + 2;
    requestAnimationFrame(() => f.el.setSelectionRange(to, to));
  }
  let sending = $state(false);
  const answer = $derived(flows.sampleOf(node.id));
  const received = $derived(flows.flow!.nodes.some((n) => n.type === 'call'));
  const values = $derived(tokens().filter(([k]) => (k !== 'data' || received) && (k !== 'picture' || (sends && c.body === 'json'))));
</script>

{#snippet list(k: List, label: string, more: string, name: string)}
  <div class="vn-field">
    <span class="ff-label">{label}</span>
    {#each c[k] ?? [] as p, i (i)}
      {@const put = (s: string) => change(k, i, { value: stored(s) })}
      <div class="pair">
        <input class="vn-input" maxlength="200" autocomplete="off" spellcheck="false" placeholder={name} aria-label={name} value={p.name} oninput={(e) => change(k, i, { name: e.currentTarget.value.trim() })} onblur={done} />
        <input class="vn-input" maxlength="8000" autocomplete="off" spellcheck="false" placeholder="Value" aria-label="Value" value={p.value} onfocus={at(put)} oninput={(e) => put(e.currentTarget.value)} onblur={done} />
        <button type="button" class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={t('Remove')} title={t('Remove')} onclick={() => set({ [k]: (c[k] ?? []).filter((_, j) => j !== i) })}><X /></button>
      </div>
    {/each}
    <button type="button" class="vn-btn vn-btn--soft start" disabled={(c[k]?.length ?? 0) >= 50} onclick={() => set({ [k]: [...(c[k] ?? []), { name: '', value: '' }] })}><Plus />{more}</button>
  </div>
{/snippet}

<div class="vn-field">
  <label for={id('url')}>URL</label>
  <div class="to">
    <select class="vn-input" aria-label="Method" value={c.method ?? 'GET'} onchange={(e) => set({ method: e.currentTarget.value as 'GET' })}>{#each ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'] as m (m)}<option>{m}</option>{/each}</select>
    <input id={id('url')} class="vn-input" inputmode="url" autocomplete="off" spellcheck="false" maxlength="2048" placeholder="https://" value={c.url ?? ''} onfocus={at((s) => set({ url: stored(s).trim() }, 'url'))} oninput={(e) => set({ url: stored(e.currentTarget.value).trim() }, 'url')} onblur={done} />
  </div>
</div>
{#if /^https:/i.test(c.url ?? '')}
  <div class="vn-field">
    <label class="check"><input type="checkbox" checked={!!c.selfSigned} onchange={(e) => set({ selfSigned: e.currentTarget.checked || undefined })} /><span>{t('Accept a self-signed certificate')}</span></label>
    <span class="vn-field__help">{t('For a device or server on your own network. Addresses on the internet always need a valid certificate.')}</span>
  </div>
{/if}
{@render list('query', 'Query parameters', t('Add a parameter'), 'Name')}
<div class="vn-field">
  <label for={id('auth')}>Authentication</label>
  <select id={id('auth')} class="vn-input" value={c.auth ?? ''} onchange={(e) => set({ auth: (e.currentTarget.value || undefined) as 'basic', user: undefined, secret: undefined })}>
    <option value="">None</option><option value="bearer">Bearer token</option><option value="basic">Basic auth</option>
  </select>
</div>
{#if c.auth === 'basic'}
  <div class="vn-field"><label for={id('user')}>Username</label><input id={id('user')} class="vn-input" maxlength="200" autocomplete="off" value={c.user ?? ''} oninput={(e) => set({ user: e.currentTarget.value }, 'user')} onblur={done} /></div>
{/if}
{#if c.auth}
  <div class="vn-field"><label for={id('secret')}>{c.auth === 'basic' ? 'Password' : 'Token'}</label><input id={id('secret')} type="password" class="vn-input" maxlength="8000" autocomplete="new-password" value={c.secret ?? ''} oninput={(e) => set({ secret: e.currentTarget.value.trim() }, 'secret')} onblur={done} /></div>
{/if}
{@render list('headers', 'Headers', t('Add a header'), 'Name')}
{#if sends}
  <div class="vn-field">
    <label for={id('body')}>Body</label>
    <select id={id('body')} class="vn-input" value={c.body ?? ''} onchange={(e) => set({ body: (e.currentTarget.value || undefined) as 'json', picture: undefined })}>
      <option value="">None</option><option value="json">JSON</option><option value="form">Form URL-encoded</option><option value="multi">Multipart form-data</option><option value="text">Text</option>
    </select>
    {#if c.body === 'json'}
      {@const put = (s: string) => set({ raw: stored(s) }, 'raw')}
      <JsonEditor label="Body" value={c.raw ?? ''} known={isToken} onchange={put} onfocus={at(put)} onblur={done} />
      <span class="vn-field__help">{t('With double quotes around it, a value is sent as text. Without them it keeps its kind: a number, true or false, a list.')}</span>
    {:else if c.body === 'text'}
      {@const put = (s: string) => set({ raw: stored(s) }, 'raw')}
      <textarea class="vn-input vn-input--mono raw" rows="6" maxlength="20000" spellcheck="false" aria-label="Body" value={c.raw ?? ''} onfocus={at(put)} oninput={(e) => put(e.currentTarget.value)} onblur={done}></textarea>
    {/if}
  </div>
  {#if c.body === 'form' || c.body === 'multi'}{@render list('fields', 'Form fields', t('Add a field'), 'Name')}{/if}
  {#if c.body === 'multi'}
    <label class="check"><input type="checkbox" checked={!!c.picture} onchange={(e) => set({ picture: e.currentTarget.checked || undefined })} /><span>{t('Send the picture as the file “picture”')}</span></label>
  {/if}
{/if}
<div class="vn-field">
  <span class="ff-label">{t('Fill in when it runs')}</span>
  <div class="chips" role="group" aria-label={t('Fill in when it runs')}>
    {#each values as [k, l] (k)}<button type="button" onmousedown={(e) => e.preventDefault()} onclick={() => add(k)}><Plus /><code>{k}</code>{#if l.toLowerCase() !== k}<span>{l}</span>{/if}</button>{/each}
  </div>
  <span class="vn-field__help">{t('Goes into the field you are writing in.')}</span>
  <FlowValues {node} kind="data" onpick={(p) => add('data', p)} />
  <FlowValues {node} kind="reply" onpick={(p) => add('reply', p)} />
</div>
<div class="vn-field">
  <span class="ff-label">Response</span>
  <button type="button" class="vn-btn vn-btn--soft start" disabled={!c.url?.trim()} onclick={() => (sending = true)}><Send />{t('Send once to see the answer')}</button>
  {#if answer}
    <span class="vn-field__help">{t('The last answer. Choose a value to keep only that one, or leave all of it for later blocks.')}</span>
    <JsonTree text={answer} label="Response" picked={c.pick} onpick={(p) => set({ pick: c.pick === p ? undefined : p })} />
  {/if}
</div>
<div class="vn-field">
  <label for={id('pick')}>{t('Value to keep of the answer')}</label>
  <input id={id('pick')} class="vn-input vn-input--mono" maxlength="200" autocomplete="off" spellcheck="false" placeholder={t('Optional, for example data.0.name')} value={c.pick ?? ''} oninput={(e) => set({ pick: e.currentTarget.value.trim() || undefined }, 'pick')} onblur={done} />
  <span class="vn-field__help">{t('Later blocks can use it as “{name}”. Left empty, the whole answer is kept.', { name: tokenLabel('reply') })}</span>
</div>
<p class="note">{t('A 2xx answer goes on as “Succeeded”, anything else as “Failed”; later blocks get the answer either way. When a system reports errors in the answer itself, such as "success": false, put “{block}” after this block. The address, headers and keys are kept encrypted.', { block: t('Compare a value') })}</p>
<FlowSend {node} open={sending} onclose={() => (sending = false)} />

<style>
  .vn-field label, .ff-label { font-size: 13px; font-weight: 600; line-height: 18px; }
  .vn-input { height: 36px; font-size: 13px; }
  .to { display: flex; align-items: center; gap: var(--space-2); }
  .to select { flex: 0 0 96px; width: 96px; }
  .to input { flex: 1; min-width: 0; }
  .pair { display: grid; grid-template-columns: 2fr 3fr auto; align-items: center; gap: 6px; }
  .pair input { min-width: 0; width: 100%; }
  .start { align-self: flex-start; }
  .raw { height: auto; padding: 8px 10px; line-height: 19px; resize: vertical; }
  .check { display: flex; align-items: center; gap: 10px; font-size: 13px; cursor: pointer; }
  .check input { width: 18px; height: 18px; margin: 0; flex: none; accent-color: var(--brand-fill); }
  .chips { display: flex; flex-wrap: wrap; gap: 6px; }
  .chips button { display: inline-flex; align-items: center; gap: 5px; border: 1px solid var(--line-100); background: var(--bg-200); color: var(--ink); border-radius: 99px; padding: 3px 11px; font: inherit; font-size: 13px; line-height: 20px; cursor: pointer; }
  .chips code { font-family: var(--font-mono); font-size: 12px; }
  .chips span { color: var(--ink-muted); }
  .chips button:hover { border-color: var(--brand); }
  .chips :global(svg) { width: 14px; height: 14px; }
  .note { margin: 0; padding: 10px 12px; border-radius: var(--radius-md); background: var(--bg-200); font-size: 13px; line-height: 19px; }
</style>
