<script lang="ts">
  // Nobody adds a model without taking responsibility for it.
  import { t } from '../lib/i18n.svelte.ts';
  interface Props {
    checked: boolean;
    disabled?: boolean;
    text?: string;
  }
  let { checked = $bindable(), disabled = false, text }: Props = $props();
</script>

<label class="app-accept">
  <input type="checkbox" bind:checked {disabled} />
  <span>{text ?? t('I have the right to use this model and I take responsibility for it: its licence, what it detects and what is done with the results.')}</span>
</label>

<style>
  .app-accept { display: grid; grid-template-columns: auto 1fr; align-items: center; gap: var(--space-3); padding: var(--space-3) var(--space-4); border-radius: var(--radius-md); background: var(--bg-200); font-size: 14px; line-height: 20px; cursor: pointer; }
  .app-accept input { width: 16px; height: 16px; margin: 0; }
</style>
