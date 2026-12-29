<script lang="ts">
  // The title of a view that was opened from another one, with the button back
  // at the right end of the same row (a rule of the project, see CLAUDE.md).
  import type { Component } from 'svelte';
  import ArrowLeft from '@lucide/svelte/icons/arrow-left';

  interface Props {
    title: string;
    icon?: Component<{ class?: string }>;
    /** Where the button goes: “All models”. */
    back: string;
    onback: () => void;
    disabled?: boolean;
  }
  let { title, icon: Icon, back, onback, disabled = false }: Props = $props();
</script>

<div class="vn-section__head">
  {#if Icon}<Icon class="vn-ico--lg" />{/if}
  <h2>{title}</h2>
  <span class="app-spacer"></span>
  <button type="button" class="vn-btn vn-btn--soft" {disabled} onclick={onback}><ArrowLeft />{back}</button>
</div>
