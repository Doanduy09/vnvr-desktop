<script lang="ts">
  // The right edge of the camera list: drag it, or use the arrow keys. Double
  // click puts the usual width back.
  import { t } from '../lib/i18n.svelte.ts';
  import { side, setSideWidth, SIDE_DEFAULT, SIDE_MAX, SIDE_MIN } from '../lib/side.svelte.ts';

  let from: { x: number; width: number } | null = $state(null);

  function down(e: PointerEvent) {
    if (e.button !== 0) return;
    e.preventDefault();
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    from = { x: e.clientX, width: side.width };
  }

  function key(e: KeyboardEvent) {
    const to =
      e.key === 'ArrowLeft' ? side.width - 16
      : e.key === 'ArrowRight' ? side.width + 16
      : e.key === 'Home' ? SIDE_MIN
      : e.key === 'End' ? SIDE_MAX
      : null;
    if (to === null) return;
    // The same arrows page through the wall.
    e.preventDefault();
    e.stopPropagation();
    setSideWidth(to);
  }
</script>

<!-- A focusable separator is the ARIA pattern for a splitter. -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div
  class="app-resizer"
  class:app-resizer--on={from}
  role="separator"
  aria-orientation="vertical"
  aria-label={t('Width of the device list')}
  aria-valuenow={side.width}
  aria-valuemin={SIDE_MIN}
  aria-valuemax={SIDE_MAX}
  tabindex="0"
  title={t('Drag to resize; double-click to reset')}
  onpointerdown={down}
  onpointermove={(e) => from && setSideWidth(from.width + e.clientX - from.x)}
  onpointerup={() => (from = null)}
  onpointercancel={() => (from = null)}
  onlostpointercapture={() => (from = null)}
  ondblclick={() => setSideWidth(SIDE_DEFAULT)}
  onkeydown={key}
></div>
