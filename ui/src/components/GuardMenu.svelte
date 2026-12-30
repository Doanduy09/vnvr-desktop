<script module lang="ts">
  import type { GuardLayer } from '../lib/guard.svelte.ts';
  import type { AISetupPart } from '../lib/ai-cams.svelte.ts';

  export interface GuardChoice {
    id: GuardLayer;
    label: string;
    /** Why it cannot be chosen ('' : it can), and where to change that. */
    no: string;
    go?: () => void;
    /** The part of the camera's own settings that changes it: opened here, over the picture. */
    part?: AISetupPart;
  }
</script>

<script lang="ts">
  // The Monitoring switch of the Live page; the name beside it opens what to show.
  import type { Snippet } from 'svelte';
  import ChevronDown from '@lucide/svelte/icons/chevron-down';
  import { t } from '../lib/i18n.svelte.ts';
  import { clipCopy, guard } from '../lib/guard.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { aiErrorText } from '../lib/ai-text.ts';
  import { aiCams, aiOn } from '../lib/ai-cams.svelte.ts';
  import { toast } from '../lib/toast.svelte.ts';
  import Dialog from './Dialog.svelte';
  import AIChannelDialog from './AIChannelDialog.svelte';

  interface Props {
    choices: GuardChoice[];
    /** Said under the counting lines. */
    warn?: string;
    more?: Snippet<[close: () => void, setUp: (() => void) | undefined]>;
    /** The camera whose AI the menu turns on and off. */
    camera?: { deviceId: string; channel: number };
  }
  let { choices, warn = '', more, camera }: Props = $props();
  const id = $props.id();

  /** The one reason all choices share, said only once. */
  const allNo = $derived(choices.length && choices.every((c) => c.no && c.no === choices[0].no) ? choices[0] : undefined);

  const device = $derived(camera ? app.device(camera.deviceId) : undefined);
  const name = $derived(device?.channels.find((c) => c.index === camera?.channel)?.name || device?.name || '');
  const aiIsOn = $derived(!!camera && !!aiOn(aiCams.status, camera.deviceId, camera.channel));
  let busy = $state(false);
  /** The camera asked about, before its AI goes off. */
  let asking = $state<{ deviceId: string; channel: number; name: string } | null>(null);
  async function setAI(c: { deviceId: string; channel: number }, enabled: boolean) {
    if (!app.core) return;
    busy = true;
    try {
      aiCams.status = await app.core.aiSetMany([{ deviceId: c.deviceId, channel: c.channel, enabled }]);
      asking = null;
    } catch (e) {
      toast(aiErrorText(e));
    } finally {
      busy = false;
    }
  }
  function toggleAI(e: Event & { currentTarget: HTMLInputElement }) {
    if (!camera) return;
    if (e.currentTarget.checked) return void setAI(camera, true);
    // Off only after the question.
    e.currentTarget.checked = true;
    close();
    asking = { deviceId: camera.deviceId, channel: camera.channel, name };
  }

  /** The camera whose settings are open, and where. */
  let setting = $state<{ deviceId: string; channel: number; part: AISetupPart } | null>(null);
  /** Opens this camera's settings over the picture; undefined when it has none here (a Hub's camera). */
  const opener = (part: AISetupPart) => {
    const c = camera;
    if (!c || !device || device.remote) return undefined;
    return () => {
      close();
      setting = { deviceId: c.deviceId, channel: c.channel, part };
    };
  };
  const setUp = (c: GuardChoice) => (c.part && opener(c.part)) || c.go;
  function saved() {
    aiCams.saved++;
    app.core?.aiStatus().then((s) => (aiCams.status = s), () => {});
  }

  /** Asked before clips get a copy with boxes. */
  let askCopy = $state(false);
  function toggleCopy(e: Event & { currentTarget: HTMLInputElement }) {
    if (!e.currentTarget.checked) return void (clipCopy.on = false);
    // On only after the question.
    e.currentTarget.checked = false;
    close();
    askCopy = true;
  }

  let button = $state<HTMLButtonElement>();
  let pop = $state<HTMLDivElement>();
  const close = () => pop?.hidePopover();
  /** Under the button, kept inside the window. */
  function place(e: ToggleEvent) {
    if (e.newState !== 'open' || !button || !pop) return;
    const b = button.getBoundingClientRect();
    pop.style.left = `${Math.max(8, Math.min(b.left, window.innerWidth - pop.offsetWidth - 8))}px`;
    pop.style.top = `${Math.max(8, Math.min(b.bottom + 6, window.innerHeight - pop.offsetHeight - 8))}px`;
  }
</script>

<div class="gm">
  <label class="vn-switch">
    <input type="checkbox" role="switch" bind:checked={guard.on} aria-label={t('Monitoring')} />
    <span class="vn-switch__track"></span>
  </label>
  <button bind:this={button} class="vn-btn vn-btn--sm vn-btn--ghost gm-more" popovertarget="{id}-pop" aria-haspopup="dialog" title={t('What to show')}>{t('Monitoring')}<ChevronDown /></button>
  <div id="{id}-pop" bind:this={pop} class="gm-pop" popover="auto" role="dialog" aria-label={t('What to show')} ontoggle={place}>
    {#if camera && device && !device.remote && aiCams.status}
      <label class="gm-ai">
        <span><b>{t('AI for this camera')}</b><small>{name}</small></span>
        <span class="vn-switch"><input type="checkbox" role="switch" checked={aiIsOn} disabled={busy} aria-label={t('AI detection for {name}', { name })} onchange={toggleAI} /><span class="vn-switch__track"></span></span>
      </label>
    {/if}
    <b>{t('What to show')}</b>
    <ul>
      {#each choices as c (c.id)}
        <li>
          <label class="gm-row" class:gm-row--no={!!c.no}>
            <input type="checkbox" checked={!c.no && guard[c.id]} disabled={!!c.no} onchange={(e) => (guard[c.id] = e.currentTarget.checked)} />
            <span>{c.label}</span>
          </label>
          {#if c.id === 'count' && !c.no && warn}<p class="gm-note gm-note--warn">{warn}</p>{/if}
          {#if c.no && !allNo}<p class="gm-note">{c.no}{#if setUp(c)}{' '}<button class="gm-link" onclick={setUp(c)}>{t('Set up')}</button>{/if}</p>{/if}
        </li>
      {/each}
    </ul>
    {#if allNo}<p class="gm-note gm-note--all">{allNo.no}{#if setUp(allNo)}{' '}<button class="gm-link" onclick={setUp(allNo)}>{t('Set up')}</button>{/if}</p>{/if}
    {#if clipCopy.possible}
      <label class="gm-ai gm-copy">
        <span><b>{t('Clips with AI boxes')}</b><small>{t('Each clip gets a second file with what is shown here drawn on it.')}</small></span>
        <span class="vn-switch"><input type="checkbox" role="switch" checked={clipCopy.on} aria-label={t('Clips with AI boxes')} onchange={toggleCopy} /><span class="vn-switch__track"></span></span>
      </label>
    {/if}
    {@render more?.(close, opener('detect'))}
  </div>
</div>

{#if setting}<AIChannelDialog open deviceId={setting.deviceId} channel={setting.channel} start={setting.part} onclose={() => (setting = null)} onsaved={saved} />{/if}

<Dialog open={!!asking} size="sm" title={t('Turn off AI for {name}?', { name: asking?.name ?? '' })} onclose={() => (asking = null)}>
  <p>{t('Until AI is on again, this camera detects nothing: no count, no plate, no visit and no alert. What passes meanwhile is missing from the logs.')}</p>
  <p>{t('Past results, their pictures and the camera\'s settings are kept. Recording is not affected.')}</p>
  {#snippet footer()}
    <button class="vn-btn" onclick={() => (asking = null)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" disabled={busy} onclick={() => asking && void setAI(asking, false)}>{t('Turn off')}</button>
  {/snippet}
</Dialog>

<Dialog open={askCopy} size="sm" title={t('Save clips with AI boxes?')} onclose={() => (askCopy = false)}>
  <p>{t('Each clip you record from live video is saved as now, unchanged. When you stop, VNVR also makes a second file, ending in ‑AI, with the boxes, names, plates, lines and zones shown under Monitoring.')}</p>
  <p>{t('That file marks people and vehicles and spells out their plates. Look at it before you share it, and share it only with those who may see this.')}</p>
  <p>{t('Making it takes time and keeps this computer busier. It stays on until you turn it off or close VNVR.')}</p>
  {#snippet footer()}
    <button class="vn-btn" onclick={() => (askCopy = false)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" onclick={() => { clipCopy.on = true; askCopy = false; }}>{t('Turn on')}</button>
  {/snippet}
</Dialog>

<style>
  .gm { display: flex; align-items: center; gap: var(--space-2); }
  .gm-more { padding-inline: 4px; gap: 4px; margin-left: calc(-1 * var(--space-1)); }
  .gm-pop { position: fixed; margin: 0; width: 260px; max-height: calc(100vh - 16px); overflow-y: auto; padding: var(--space-3); border: 1px solid var(--line-100); border-radius: var(--radius-md); background: var(--bg-100); color: var(--ink); font-size: 13px; box-shadow: 0 8px 24px rgb(0 0 0 / 0.35); }
  .gm-pop ul { list-style: none; margin: var(--space-2) 0 0; padding: var(--space-2) 0 0; border-top: 1px solid var(--line-100); display: flex; flex-direction: column; gap: var(--space-2); }
  .gm-ai { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); margin-bottom: var(--space-3); padding-bottom: var(--space-3); border-bottom: 1px solid var(--line-100); cursor: pointer; }
  .gm-ai > span:first-child { display: flex; flex-direction: column; min-width: 0; overflow-wrap: anywhere; }
  .gm-copy { margin: var(--space-3) 0 0; padding: var(--space-3) 0 0; border-top: 1px solid var(--line-100); border-bottom: 0; }
  .gm-ai small { font-size: 11px; color: var(--ink-muted); }
  .gm-row { display: flex; align-items: center; gap: var(--space-2); cursor: pointer; }
  .gm-row--no { color: var(--ink-muted); cursor: default; }
  .gm-note { margin: 2px 0 0 22px; font-size: 11px; color: var(--ink-muted); }
  .gm-note--warn { color: var(--warn, #d97706); }
  .gm-note--all { margin: var(--space-2) 0 0; }
  .gm-link { padding: 0; border: 0; background: none; color: var(--brand); font: inherit; text-decoration: underline; cursor: pointer; }
</style>
