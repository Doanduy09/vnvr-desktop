<script lang="ts">
  // The voices there are: of this computer, and of the services with a key.
  import { t } from '../../lib/i18n.svelte.ts';
  import { flows } from '../../lib/flows/flows.svelte.ts';
  import { serviceLabel, usedVoice, voiceLabel } from '../../lib/flows/blocks.ts';

  interface Props {
    id: string;
    value: string;
    /** Empty means the voice of the app, else what VNVR picks. */
    inherit?: boolean;
    disabled?: boolean;
    onchange: (v: string) => void;
  }
  let { id, value, inherit = false, disabled = false, onchange }: Props = $props();
  const d = $derived(flows.data);
  const groups = $derived((['azure', 'google'] as const).map((s) => ({ s, list: d.voices.filter((v) => v.id.startsWith(`${s}:`)) })).filter((g) => g.list.length));
  const lost = $derived(!!value && value !== 'computer' && !d.voices.some((v) => v.id === value));
  const auto = $derived(d.speech?.hasAzure ? (d.speech.lang === 'vi' ? 'azure:vi-VN-HoaiMyNeural' : 'azure:en-US-AvaNeural') : 'computer');
</script>

<select {id} class="vn-input" {value} {disabled} onchange={(e) => onchange(e.currentTarget.value)}>
  <option value="">{inherit ? t('As set for the app: {voice}', { voice: voiceLabel(d, usedVoice(d)) }) : t('Chosen by VNVR: {voice}', { voice: voiceLabel(d, auto) })}</option>
  <option value="computer">{t('Voice of this computer')}</option>
  {#if lost}<option {value}>{t('{service} {voice}: no key yet', { service: serviceLabel(value), voice: voiceLabel(d, value) })}</option>{/if}
  {#each groups as g (g.s)}
    <optgroup label={serviceLabel(`${g.s}:`)}>
      {#each g.list as v (v.id)}<option value={v.id}>{voiceLabel(d, v.id)}</option>{/each}
    </optgroup>
  {/each}
</select>
