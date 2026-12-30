<script lang="ts">
  // The edge between two columns: drag it, or use the arrow keys. Double click
  // puts the usual width back.
  import { t } from '../lib/i18n.svelte.ts';

  interface Props {
    label: string;
    width: number;
    min: number;
    max: number;
    /** The column is to the right of its edge. */
    right?: boolean;
    onwidth: (width: number) => void;
    onreset: () => void;
  }
  let { label, width, min, max, right = false, onwidth, onreset }: Props = $props();

  let from: { x: number; width: number } | null = $state(null);
  const dir = $derived(right ? -1 : 1);
  const set = (w: number) => onwidth(Math.min(Math.max(min, max), Math.max(min, w)));

  function down(e: PointerEvent) {
    if (e.button !== 0) return;
    e.preventDefault();
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    from = { x: e.clientX, width };
  }

  function key(e: KeyboardEvent) {
    const to =
      e.key === 'ArrowLeft' ? width - 16 * dir
      : e.key === 'ArrowRight' ? width + 16 * dir
      : e.key === 'Home' ? min
      : e.key === 'End' ? max
      : null;
    if (to === null) return;
    // The same arrows page through the wall.
    e.preventDefault();
    e.stopPropagation();
    set(to);
  }
</script>

<!-- A focusable separator is the ARIA pattern for a splitter. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div
  class="app-resizer"
  class:app-resizer--on={from}
  role="separator"
  aria-orientation="vertical"
  aria-label={label}
  aria-valuenow={width}
  aria-valuemin={min}
  aria-valuemax={max}
  tabindex="0"
  title={t('Drag to resize; double-click to reset')}
  onpointerdown={down}
  onpointermove={(e) => from && set(from.width + (e.clientX - from.x) * dir)}
  onpointerup={() => (from = null)}
  onpointercancel={() => (from = null)}
  onlostpointercapture={() => (from = null)}
  ondblclick={onreset}
  onkeydown={key}
></div>
