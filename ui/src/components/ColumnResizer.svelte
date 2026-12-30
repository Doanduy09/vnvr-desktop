<script lang="ts">
  // The right edge of the camera list.
  import { t } from '../lib/i18n.svelte.ts';
  import { side, setSideWidth, SIDE_DEFAULT, SIDE_MAX, SIDE_MIN } from '../lib/side.svelte.ts';
  import Resizer from './Resizer.svelte';
</script>

<Resizer label={t('Width of the device list')} width={side.width} min={SIDE_MIN} max={SIDE_MAX} onwidth={setSideWidth} onreset={() => setSideWidth(SIDE_DEFAULT)} />
