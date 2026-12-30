<script lang="ts">
  import { dismiss, toasts } from '../lib/toast.svelte.ts';
  import { notices } from '../lib/notices.svelte.ts';
  import { noticeText } from '../lib/notices.ts';
  import { t } from '../lib/i18n.svelte.ts';
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import CircleAlert from '@lucide/svelte/icons/circle-alert';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import Bell from '@lucide/svelte/icons/bell';
  import ChevronRight from '@lucide/svelte/icons/chevron-right';
  import X from '@lucide/svelte/icons/x';

  // A modal dialog is in the top layer, above any z-index. The toasts go there
  // too, and are shown again for each new one so that it lies above a dialog
  // opened since.
  let el: HTMLDivElement;
  let last = '';
  $effect(() => {
    const toast = toasts.at(-1)?.id ?? 0, card = notices.cards.at(-1)?.id ?? 0, newest = `${toast}/${card}`;
    if (!el.showPopover) return; // jsdom
    const open = el.matches(':popover-open');
    if (open && newest !== last) el.hidePopover();
    if ((toast || card) && (!open || newest !== last)) el.showPopover();
    last = newest;
  });
</script>

<div bind:this={el} class="app-toasts" popover="manual" role="status" aria-live="polite">
  {#each notices.cards as n (n.id)}
    {@const text = noticeText(n)}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="app-notecard app-notecard--{n.level}" onpointerenter={() => notices.hold(n)} onpointerleave={() => notices.release(n)}>
      <button class="app-notecard__open" onclick={() => notices.follow(n)}>
        <span class="app-notecard__icon"><Bell /></span>
        <span class="app-notecard__text">
          <b>{text.title}</b>
          {#if text.body}<span>{text.body}</span>{/if}
          {#if n.link}<span class="app-notecard__go">{t('View details')}<ChevronRight /></span>{/if}
        </span>
      </button>
      <button class="app-toast__close" aria-label={t('Close')} onclick={() => notices.dismiss(n)}><X size={14} /></button>
    </div>
  {/each}
  {#each toasts as m (m.id)}
    <div class="app-toast" class:app-toast--danger={m.kind === 'danger'} class:app-toast--action={m.action}>
      {#if m.kind === 'danger'}<CircleAlert />{:else if m.kind === 'busy'}<LoaderCircle class="app-spin" />{:else}<CircleCheck />{/if}
      <span class="app-toast__text">{m.text}</span>
      {#if m.action}
        {@const act = m.action}
        <button class="vn-btn vn-btn--sm app-toast__action" onclick={() => { act.run(); dismiss(m.id); }}>{act.label}</button>
      {/if}
      <button class="app-toast__close" aria-label={t('Close')} onclick={() => dismiss(m.id)}><X size={14} /></button>
    </div>
  {/each}
</div>
