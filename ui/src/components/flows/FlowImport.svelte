<script lang="ts">
  // Opens a scenario somebody shared: a JSON file, or its text.
  import type { Flow } from '../../core/index.ts';
  import { t } from '../../lib/i18n.svelte.ts';
  import { flows } from '../../lib/flows/flows.svelte.ts';
  import { phrase } from '../../lib/flows/blocks.ts';
  import { SHAPES } from '../../lib/flows/graph.ts';
  import { MAX_SHARE, readShared } from '../../lib/flows/share.ts';
  import Dialog from '../Dialog.svelte';
  import FileUp from '@lucide/svelte/icons/file-up';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  interface Props {
    open: boolean;
    onclose: () => void;
    onopen: (f: Flow) => void;
  }
  let { open, onclose, onopen }: Props = $props();
  let text = $state('');
  let file = $state<HTMLInputElement>();
  $effect(() => {
    if (open) text = '';
  });
  const read = $derived(text.trim() ? readShared(text) : null);
  const flow = $derived(read && typeof read === 'object' ? read : null);
  const acts = $derived(flow ? [...new Set(flow.nodes.filter((n) => SHAPES[n.type].action && !n.off).map((n) => phrase(n, flows.data)))] : []);
  const wrong = $derived(
    read === 'none' ? t('This is not a VNVR scenario. Choose the .json file, or paste all of its text.')
    : read === 'newer' ? t('This scenario was made with a newer VNVR. Update VNVR, then import it again.')
    : read === 'broken' ? t('This scenario is damaged or was changed by hand, so it cannot be opened.') : '');

  async function picked() {
    const f = file?.files?.[0];
    if (!f) return;
    text = f.size > MAX_SHARE ? '-' : await f.text();
    file!.value = '';
  }
</script>

<Dialog {open} title={t('Import a scenario')} {onclose} persistent={!!text}>
  <input bind:this={file} type="file" accept=".json,application/json" hidden onchange={() => void picked()} />
  <button class="vn-btn vn-btn--soft pick" onclick={() => file?.click()}><FileUp />{t('Choose a .json file')}</button>
  <div class="vn-field"><label for="flow-import">{t('Or paste its text')}</label>
    <textarea id="flow-import" class="vn-input" rows="5" spellcheck="false" bind:value={text}></textarea></div>
  {#if wrong}<div class="vn-banner vn-banner--danger" role="alert"><TriangleAlert /><div>{wrong}</div></div>{/if}
  {#if flow}
    <div class="vn-card found">
      <b>{flow.name}</b>
      <span>{t('{count, plural, one {# block} other {# blocks}}', { count: flow.nodes.length })}</span>
      {#if acts.length}<span>{t('What it does:')}</span><ul>{#each acts as a (a)}<li>{a}</li>{/each}</ul>{/if}
    </div>
    {#if flow.nodes.some((n) => n.type === 'python')}<div class="vn-banner vn-banner--warn"><TriangleAlert /><div>{t('This scenario brings Python code from somebody else. It does not run until you have read it in its block and confirmed it. If you do not understand it, do not confirm it.')}</div></div>{/if}
    <p>{t('It opens as a drawing that is off. Look through each block, choose your cameras, AI provider and chats, then try it. Nothing runs until you save it and turn it on.')}</p>
  {/if}
  {#snippet footer()}
    <button class="vn-btn" onclick={onclose}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--primary" disabled={!flow} onclick={() => { const f = flow!; onclose(); onopen(f); }}>{t('Open the drawing')}</button>
  {/snippet}
</Dialog>

<style>
  .pick { align-self: flex-start; }
  textarea { height: auto; padding: 8px 12px; font-family: var(--font-mono, monospace); font-size: 12px; line-height: 18px; resize: vertical; }
  .found { gap: 4px; }
  .found span { color: var(--ink-muted); font-size: 13px; }
  ul { margin: 0; padding-left: 20px; font-size: 13px; line-height: 20px; overflow-wrap: anywhere; }
  p { margin: 0; }
</style>
