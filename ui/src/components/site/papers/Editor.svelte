<script lang="ts">
  // The frame of a paper: back, what is being written on the left, the preview on the right.
  import type { Snippet } from 'svelte';
  import { t } from '../../../lib/i18n.svelte.ts';
  import Preview from './Preview.svelte';
  import ArrowLeft from '@lucide/svelte/icons/arrow-left';

  let { title, html, onback, children }: { title: string; html: string; onback: () => void; children: Snippet } = $props();
</script>

<div class="head">
  <h2 class="vn-text-title">{title}</h2>
  <span class="app-spacer"></span>
  <button class="vn-btn vn-btn--soft" onclick={onback}><ArrowLeft />{t('All documents')}</button>
</div>
<div class="cols">
  <div class="form">{@render children()}</div>
  <div class="preview"><Preview {html} /></div>
</div>

<style>
  .head { display: flex; align-items: center; gap: var(--space-3); }
  h2 { margin: 0; }
  .cols { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: var(--space-6); align-items: start; }
  .form { display: flex; flex-direction: column; gap: var(--space-4); min-width: 0; }
  .preview { position: sticky; top: var(--space-4); }
  @media (max-width: 1100px) { .cols { grid-template-columns: minmax(0, 1fr); } .preview { position: static; } }
</style>
