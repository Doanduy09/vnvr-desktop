<script lang="ts">
  // Settings > MCP: lets agents and smart homes use this computer's cameras,
  // each with a key of its own that says what it may do.
  import { t, currentLanguage } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { errorText } from '../lib/errors.ts';
  import { toast } from '../lib/toast.svelte.ts';
  import { readNumber } from '../lib/flows/numbers.ts';
  import { noticeAge } from '../lib/notices.ts';
  import { keyAllows, mcpExamples } from '../lib/mcp.ts';
  import type { McpKey, McpState } from '../core/index.ts';
  import Dialog from './Dialog.svelte';
  import Bot from '@lucide/svelte/icons/bot';
  import KeyRound from '@lucide/svelte/icons/key-round';
  import Plug from '@lucide/svelte/icons/plug';
  import Plus from '@lucide/svelte/icons/plus';
  import Trash from '@lucide/svelte/icons/trash-2';
  import Copy from '@lucide/svelte/icons/copy';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  let st = $state<McpState | null>(null);
  let unavailable = $state(false);
  let error = $state('');
  let busy = $state(false);
  $effect(() => {
    if (!app.core) return;
    let gone = false;
    const load = () => app.core!.mcp().then((s) => { if (!gone && !busy) st = s; }, () => { if (!gone && !st) unavailable = true; });
    void load();
    const id = setInterval(load, 10_000);
    return () => { gone = true; clearInterval(id); };
  });

  async function act(f: () => Promise<void>) {
    busy = true;
    error = '';
    try {
      await f();
    } catch (e) {
      error = errorText(e);
    } finally {
      busy = false;
    }
  }

  // ---- On, for whom, port ----
  let ask = $state<'on' | 'lan' | null>(null);
  const set = (p: Partial<Pick<McpState, 'on' | 'lan' | 'port'>>, accept = false) =>
    act(async () => { st = await app.core!.setMcp({ on: st!.on, lan: st!.lan, port: st!.port, ...p, accept }); });
  let badPort = $state(false);
  function typedPort(v: string) {
    const n = readNumber(v, 1, 1024, 65535);
    badPort = n === null;
    if (n !== null && n !== st?.port) void set({ port: n });
  }
  async function agreed() {
    const p = ask === 'on' ? { on: true } : { lan: true };
    ask = null;
    await set(p, true);
  }

  // ---- Keys ----
  const cams = $derived(app.devices.filter((d) => !d.remote).flatMap((d) => d.channels.map((c) => ({ id: `${d.id}:${c.index}`, name: c.name || (d.channels.length > 1 ? `${d.name} ${c.index}` : d.name), dev: d.channels.length > 1 ? d.name : '' }))));
  const camName = (id: string) => cams.find((c) => c.id === id)?.name ?? t('Removed camera');
  let adding = $state(false);
  let name = $state('');
  let some = $state(false);
  let picked = $state<string[]>([]);
  let pictures = $state(false);
  let plates = $state(false);
  let control = $state(false);
  let made = $state<{ key: string; name: string } | null>(null);
  let removing = $state<McpKey | null>(null);
  function openAdd() {
    name = '';
    some = pictures = plates = control = false;
    picked = [];
    error = '';
    adding = true;
  }
  const add = () => act(async () => {
    const r = await app.core!.addMcpKey({ name: name.trim(), cams: some ? $state.snapshot(picked) : undefined, pictures, plates, control, accept: true });
    st = r.state;
    adding = false;
    made = { key: r.key, name: name.trim() };
  });
  const remove = () => act(async () => {
    const id = removing!.id;
    removing = null;
    st = await app.core!.removeMcpKey(id);
    toast(t('The key no longer works.'));
  });

  async function copy(s: string) {
    try {
      await navigator.clipboard.writeText(s);
      toast(t('Copied.'));
    } catch {
      toast(t('Could not copy. Select the text and copy it.'), { kind: 'danger' });
    }
  }
  const intoView = (el: HTMLElement) => el.scrollIntoView({ block: 'nearest' });
  const host = $derived(st?.lan && st.addresses[0] ? st.addresses[0] : '127.0.0.1');
</script>

{#snippet line(s: string, label: string)}
  <div class="line"><code>{s}</code><button type="button" class="vn-btn vn-btn--ghost vn-btn--icon" aria-label={label} title={label} onclick={() => void copy(s)}><Copy /></button></div>
{/snippet}
{#snippet examples(key: string)}
  {#each mcpExamples(host, st?.port ?? 8486, key) as x (x.title)}
    <div class="vn-field"><span class="label">{x.title}</span>{@render line(x.text, t('Copy the command'))}</div>
  {/each}
{/snippet}
{#snippet perm(checked: boolean, title: string, help: string, change: (v: boolean) => void)}
  <label class="perm"><input type="checkbox" {checked} onchange={(e) => change(e.currentTarget.checked)} /><span><b>{title}</b><small>{help}</small></span></label>
{/snippet}

{#if unavailable}
  <div class="vn-banner vn-banner--warn"><TriangleAlert /><div>{t('Not available in this version of the VNVR service.')}</div></div>
{:else if st}
  {#if error && !adding}<div class="vn-banner vn-banner--danger" role="alert"><TriangleAlert /><div>{error}</div></div>{/if}
  <section class="vn-section">
    <div class="vn-section__head"><Bot class="vn-ico--lg" /><h2>{t('Agents and smart homes')}</h2></div>
    <div class="vn-card">
      <div class="app-setting">
        <div class="app-setting__label" id="mcp-on"><b>{t('Let other programs use VNVR')}</b><span>{t('An AI agent (over MCP) or a smart home (over HTTP) can ask about cameras and events, and do what its key allows.')}</span></div>
        <label class="vn-switch"><input type="checkbox" role="switch" aria-labelledby="mcp-on" checked={st.on} disabled={busy} onclick={(e) => { e.preventDefault(); if (st!.on) void set({ on: false }); else ask = 'on'; }} /><span class="vn-switch__track"></span></label>
      </div>
      <div class="app-setting">
        <div class="app-setting__label" id="mcp-who"><b>{t('Who can connect')}</b><span>{st.lan ? t('Programs on this computer and on your own network.') : t('Only programs on this computer.')}</span></div>
        <div class="vn-seg" role="group" aria-labelledby="mcp-who">
          <button type="button" disabled={busy} aria-pressed={!st.lan} onclick={() => st!.lan && void set({ lan: false })}>{t('This computer')}</button>
          <button type="button" disabled={busy} aria-pressed={st.lan} onclick={() => { if (!st!.lan) { if (st!.on) ask = 'lan'; else void set({ lan: true }); } }}>{t('Own network')}</button>
        </div>
      </div>
      <div class="app-setting">
        <div class="app-setting__label"><b><label for="mcp-port">Port</label></b><span class:bad={badPort}>{badPort ? t('Enter a number from {min} to {max}.', { min: 1024, max: 65535 }) : t('Programs already connected need the new address after a change.')}</span></div>
        <input id="mcp-port" class="vn-input port" inputmode="numeric" autocomplete="off" disabled={busy} aria-invalid={badPort} value={st.port} onchange={(e) => typedPort(e.currentTarget.value)} />
      </div>
      {#if st.error}<div class="vn-banner vn-banner--danger" role="alert"><TriangleAlert /><div>{t('Another program uses port {port}, so nothing can connect. Choose another port.', { port: st.port })}</div></div>{/if}
    </div>
  </section>

  <section class="vn-section">
    <div class="vn-section__head"><KeyRound class="vn-ico--lg" /><h2>{t('Keys')}</h2></div>
    <div class="vn-card">
      <div class="head"><p>{t('Give each program its own key, so you can take one back without touching the others.')}</p>
        <button class="vn-btn vn-btn--primary" disabled={busy || st.keys.length >= 20} onclick={openAdd}><Plus />{t('Create a key')}</button></div>
      {#if st.keys.length}
        <ul class="keys">
          {#each st.keys as k (k.id)}
            <li><span><b>{k.name}</b><small>{keyAllows(k).join(' · ')}</small><small>{k.cams?.length ? k.cams.map(camName).join(', ') : t('Every camera')} · {k.usedAt ? t('Used {time} from {address}', { time: noticeAge(k.usedAt, currentLanguage()), address: k.usedBy ?? '' }) : t('Not used since VNVR was started')}</small></span>
              <button class="vn-btn vn-btn--ghost vn-btn--icon" disabled={busy} aria-label={t('Take back the key of {name}', { name: k.name })} title={t('Take back the key')} onclick={() => (removing = k)}><Trash /></button></li>
          {/each}
        </ul>
      {/if}
    </div>
  </section>

  <section class="vn-section">
    <div class="vn-section__head"><Plug class="vn-ico--lg" /><h2>{t('How to connect')}</h2></div>
    <div class="vn-card">
      {@render examples('<key>')}
      <p class="note">{t('A key never gives passwords, settings, backups or the audit log, and cannot add, remove or delete anything. What a key does to cameras and scenarios is written in the audit log.')}</p>
      <p class="note">{t('To use it from the internet, put a tunnel or a VPN in front of it. Do not open the port on your router.')}</p>
    </div>
  </section>
{/if}

<Dialog open={!!ask} title={ask === 'lan' ? t('Let your own network connect?') : t('Let other programs use VNVR?')} onclose={() => (ask = null)}>
  <div class="ask">
    {#if ask === 'on'}
      <p>{t('VNVR opens port {port} on this computer. Any program that has a key can connect at any time, without asking you again.', { port: st?.port ?? '' })}</p>
      <p>{t('An AI agent sends what it reads, pictures of people included, to its AI provider. You are responsible for telling the people your cameras see.')}</p>
    {/if}
    {#if ask === 'lan' || st?.lan}
      <p>{t('Every device on your network can reach the port. Over plain HTTP the key and the pictures travel unencrypted, so use HTTPS or a network you trust.')}</p>
    {/if}
  </div>
  {#snippet footer()}
    <button class="vn-btn" onclick={() => (ask = null)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" onclick={() => void agreed()}>{t('Let them connect')}</button>
  {/snippet}
</Dialog>

<Dialog open={adding} title={t('Create a key')} persistent onclose={() => (adding = false)}>
  <div class="ask">
    {#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
    <div class="vn-field"><label for="mcp-name">{t('Program')}</label><input id="mcp-name" class="vn-input" maxlength="60" autocomplete="off" placeholder={t('For example Claude, Home Assistant')} bind:value={name} /></div>
    <div class="vn-field">
      <span class="label" id="mcp-cams">{t('Cameras')}</span>
      <div class="vn-seg" role="group" aria-labelledby="mcp-cams"><button type="button" aria-pressed={!some} onclick={() => (some = false)}>{t('Every camera')}</button><button type="button" aria-pressed={some} onclick={() => (some = true)}>{t('Chosen ones')}</button></div>
      {#if some}
        <ul class="cams">{#each cams as c (c.id)}<li><label><input type="checkbox" value={c.id} bind:group={picked} /><span>{c.name}{#if c.dev}<small>{c.dev}</small>{/if}</span></label></li>{/each}</ul>
      {:else}<span class="vn-field__help">{t('Cameras you add later are included.')}</span>{/if}
    </div>
    <div class="vn-field">
      <span class="label">{t('What it may do')}</span>
      <label class="perm"><input type="checkbox" checked disabled /><span><b>{t('Read')}</b><small>{t('Names of cameras, events, counts of people and vehicles, scenarios.')}</small></span></label>
      {@render perm(pictures, t('See pictures'), t('Takes pictures from the cameras at any time, and opens those of events.'), (v) => (pictures = v))}
      {@render perm(plates, t('Search number plates'), t('Which vehicles passed, where and when.'), (v) => (plates = v))}
      {@render perm(control, t('Control'), t('Turns cameras, turns scenarios on or off, runs them, speaks on this computer and shows notices.'), (v) => (control = v))}
    </div>
    {#if control}<div class="vn-banner vn-banner--warn" use:intoView><TriangleAlert /><div>{t('Your scenarios may send pictures and messages out or call other systems. This program can start them without asking you. An AI agent can misunderstand or be misled by text it reads.')}</div></div>{/if}
  </div>
  {#snippet footer()}
    <button class="vn-btn" disabled={busy} onclick={() => (adding = false)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" disabled={busy || !name.trim() || (some && !picked.length)} onclick={() => void add()}>{t('Create the key')}</button>
  {/snippet}
</Dialog>

<Dialog open={!!made} title={t('Key for {name}', { name: made?.name ?? '' })} size="lg" persistent onclose={() => (made = null)}>
  {#if made}
    <div class="ask">
      <div class="vn-banner vn-banner--warn"><TriangleAlert /><div>{t('Copy the key now. VNVR keeps no copy and cannot show it again. Whoever has it can do what it allows.')}</div></div>
      {@render line(made.key, t('Copy the key'))}
      {@render examples(made.key)}
      {#if st && !st.on}<p class="note">{t('Nothing can connect yet: turn on “{name}” above first.', { name: t('Let other programs use VNVR') })}</p>{/if}
    </div>
  {/if}
  {#snippet footer()}<button class="vn-btn vn-btn--primary" onclick={() => (made = null)}>{t('I have copied it')}</button>{/snippet}
</Dialog>

<Dialog open={!!removing} title={t('Take back the key of {name}?', { name: removing?.name ?? '' })} size="sm" onclose={() => (removing = null)}>
  <p class="p">{t('The program is cut off at once. To let it in again, create a new key.')}</p>
  {#snippet footer()}
    <button class="vn-btn" onclick={() => (removing = null)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--danger" onclick={() => void remove()}>{t('Take back the key')}</button>
  {/snippet}
</Dialog>

<style>
  .label, .vn-field label { font-size: 13px; font-weight: 600; line-height: 18px; }
  .line { display: flex; align-items: center; gap: 4px; padding: 6px 4px 6px 10px; border: 1px solid var(--line-100); border-radius: var(--radius-md); background: var(--bg-200); }
  .line code { flex: 1; min-width: 0; font-family: var(--font-mono); font-size: 12px; line-height: 18px; overflow-wrap: anywhere; white-space: pre-wrap; user-select: text; }
  .port { width: 110px; }
  .bad { color: var(--danger); }
  .head { display: flex; align-items: center; justify-content: space-between; gap: var(--space-4); }
  .head p, .p { margin: 0; }
  .head button { flex: none; }
  .keys, .cams { list-style: none; margin: 0; padding: 0; }
  .keys li { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); padding: 10px 0; border-top: 1px solid var(--line-100); }
  .keys b, .keys small, .perm b, .perm small, .cams small { display: block; }
  small { font-size: 12px; line-height: 17px; opacity: .75; }
  .cams { max-height: 190px; overflow: auto; border: 1px solid var(--line-100); border-radius: var(--radius-md); }
  .cams label, .perm { display: flex; align-items: center; gap: 10px; padding: 7px 10px; font-weight: 400; }
  .vn-field .perm { padding: 6px 0; font-weight: 400; }
  .ask { display: flex; flex-direction: column; gap: var(--space-4); }
  .ask p, .note { margin: 0; }
  .note { padding: 10px 12px; border-radius: var(--radius-md); background: var(--bg-200); font-size: 13px; line-height: 19px; }
  .vn-seg { align-self: flex-start; }
</style>
