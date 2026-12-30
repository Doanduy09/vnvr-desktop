<script lang="ts">
  // Passes a scenario on as a JSON file or as text.
  import type { Flow } from '../../core/index.ts';
  import { t } from '../../lib/i18n.svelte.ts';
  import { app } from '../../lib/app.svelte.ts';
  import { aiErrorText } from '../../lib/ai-text.ts';
  import { copyText } from '../../lib/clipboard.ts';
  import { toast } from '../../lib/toast.svelte.ts';
  import { shown } from '../../lib/flows/blocks.ts';
  import { saveShared } from '../../lib/export-file.ts';
  import { shareFile, shareText } from '../../lib/flows/share.ts';
  import { isTauri, revealPath } from '../../core/tauri.ts';
  import Dialog from '../Dialog.svelte';
  import Copy from '@lucide/svelte/icons/copy';
  import Download from '@lucide/svelte/icons/download';

  interface Props {
    flow: Pick<Flow, 'name' | 'icon' | 'nodes' | 'edges'> | null;
    onclose: () => void;
  }
  let { flow, onclose }: Props = $props();
  let error = $state('');
  $effect(() => {
    if (flow) error = '';
  });
  /** The user's own words go along: they are shown, to be read once more. */
  const words = $derived([...new Set((flow?.nodes ?? []).flatMap((n) => [n.cfg.question, n.cfg.text, n.cfg.label]).filter((x): x is string => !!x?.trim()).map(shown))]);

  async function copy() {
    await copyText(shareText(flow!));
    toast(t('Copied. Paste it where you want to share it.'));
    onclose();
  }
  async function save() {
    if (!app.core) return;
    error = '';
    try {
      const path = await saveShared(app.core, shareFile(flow!.name), shareText(flow!));
      toast(t('Saved {name}', { name: path }), isTauri() ? { action: { label: t('Show in folder'), run: () => void revealPath(path).catch(() => undefined) } } : undefined);
      onclose();
    } catch (e) {
      error = aiErrorText(e);
    }
  }
</script>

<Dialog open={!!flow} title={t('Share {name}', { name: flow?.name ?? '' })} {onclose}>
  <p>{t('The blocks, how they are joined and their settings go along. Whoever gets it opens it with “Import” on their Scenarios page.')}</p>
  <p><b>{t('Not in the file')}</b><br />{t('Cameras and zones, saved people, vehicle groups, AI providers, chats, and web addresses with their headers and content. They choose their own.')}</p>
  {#if words.length}
    <div><b>{t('In the file: what you wrote')}</b>
      <ul>{#each words as w (w)}<li>{w}</li>{/each}</ul>
      <p class="fg-muted">{t('Read it once more: take out names, phone numbers and addresses before sharing.')}</p></div>
  {/if}
  {#if flow?.nodes.some((n) => n.type === 'python')}<div class="vn-banner vn-banner--warn"><div>{t('The Python code goes along word for word. Take passwords and keys out of it first.')}</div></div>{/if}
  {#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
  {#snippet footer()}
    <button class="vn-btn" onclick={() => void copy()}><Copy />{t('Copy as text')}</button>
    <button class="vn-btn vn-btn--primary" onclick={() => void save()}><Download />{t('Save the file')}</button>
  {/snippet}
</Dialog>

<style>
  p { margin: 0; }
  ul { margin: 4px 0; padding-left: 20px; overflow-wrap: anywhere; }
</style>
