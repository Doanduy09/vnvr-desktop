<script lang="ts">
  // The voice and speed for the whole app, and the user's keys at Microsoft
  // Azure and Google Cloud. The keys go to the computer's vault and never back.
  import { openExternal, type SpeechService } from '../../core/index.ts';
  import { t } from '../../lib/i18n.svelte.ts';
  import { app } from '../../lib/app.svelte.ts';
  import { aiErrorText } from '../../lib/ai-text.ts';
  import { toast } from '../../lib/toast.svelte.ts';
  import { flows } from '../../lib/flows/flows.svelte.ts';
  import { readNumber } from '../../lib/flows/numbers.ts';
  import { insteadText } from '../../lib/flows/voice.ts';
  import AIAccept from '../AIAccept.svelte';
  import Dialog from '../Dialog.svelte';
  import PasswordInput from '../PasswordInput.svelte';
  import VoiceSelect from './VoiceSelect.svelte';
  import CircleCheck from '@lucide/svelte/icons/circle-check';
  import ExternalLink from '@lucide/svelte/icons/external-link';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import Volume2 from '@lucide/svelte/icons/volume-2';

  interface Props {
    open: boolean;
    onclose: () => void;
  }
  let { open, onclose }: Props = $props();

  const s = $derived(flows.data.speech);
  let service = $state<SpeechService>('azure');
  let key = $state('');
  let region = $state('southeastasia');
  let accept = $state(false);
  let busy = $state<'' | 'key' | 'hear' | 'set'>('');
  let error = $state('');
  let heard = $state('');
  let removing = $state(false);

  const has = $derived(service === 'azure' ? !!s?.hasAzure : !!s?.hasGoogle);
  const name = $derived(service === 'azure' ? 'Microsoft Azure' : 'Google Cloud');
  const page = $derived(service === 'azure' ? 'https://portal.azure.com/#create/Microsoft.CognitiveServicesSpeechServices' : 'https://console.cloud.google.com/apis/library/texttospeech.googleapis.com');

  $effect(() => {
    if (open) pick(service);
  });
  function pick(x: SpeechService) {
    service = x;
    key = error = heard = '';
    accept = false;
    region = flows.data.speech?.azureRegion || 'southeastasia';
  }
  async function run(what: 'key' | 'hear' | 'set', f: () => Promise<void>) {
    if (busy) return;
    busy = what;
    error = heard = '';
    try {
      await f();
    } catch (e) {
      error = aiErrorText(e);
    } finally {
      busy = '';
    }
  }
  const change = (voice: string, rate: number) => run('set', async () => void (flows.data = { ...flows.data, speech: await app.core!.setSpeech(voice, rate) }));
  let badRate = $state(false);
  function typedRate(el: HTMLInputElement) {
    const v = readNumber(el.value, 1, 50, 200);
    badRate = v === null;
    if (v !== null) void change(s?.voice ?? '', v);
  }
  const hear = () => run('hear', async () => void (heard = insteadText(await app.core!.speakTest(t('Hello, this is how the scenarios will sound.'), 70))));
  const save = () => run('key', async () => {
    await flows.loadVoices(await app.core!.setSpeechKey(service, key.trim(), service === 'azure' ? region.trim() : undefined, accept));
    toast(t('The voices of {name} are ready.', { name }));
    pick(service);
  });
  const remove = () => run('key', async () => {
    removing = false;
    await flows.loadVoices(await app.core!.setSpeechKey(service, ''));
    toast(t('The key of {name} was removed.', { name }));
  });
</script>

<Dialog {open} title={t('Voices')} onclose={() => busy || onclose()}>
  <section class="vn-card vs">
    <h3>{t('For the whole app')}</h3>
    <div class="vs-two">
      <div class="vn-field">
        <label for="vs-voice">{t('Voice')}</label>
        <VoiceSelect id="vs-voice" value={s?.voice ?? ''} disabled={!!busy} onchange={(v) => void change(v, s?.rate ?? 100)} />
      </div>
      <div class="vn-field">
        <label for="vs-rate">{t('Reading speed')}</label>
        <div class="vs-speed"><input class="vs-range" aria-label={t('Reading speed')} type="range" min="50" max="200" step="10" value={s?.rate ?? 100} disabled={!!busy} onchange={(e) => void change(s?.voice ?? '', Number(e.currentTarget.value))} />
          <input id="vs-rate" class="vn-input" inputmode="numeric" autocomplete="off" value={s?.rate ?? 100} disabled={!!busy} onchange={(e) => typedRate(e.currentTarget)} /><span>%</span></div>
        {#if badRate}<span class="vn-field__help vs-bad" role="alert">{t('Enter a number from {min} to {max}.', { min: 50, max: 200 })}</span>{/if}
      </div>
    </div>
    <div class="app-inline">
      <button type="button" class="vn-btn vn-btn--soft" disabled={!!busy} onclick={() => void hear()}>{#if busy === 'hear'}<LoaderCircle class="app-spin" />{:else}<Volume2 />{/if}{t('Listen')}</button>
      <span class="vs-muted">{t('A block can have its own voice, speed and volume.')}</span>
    </div>
    {#if heard}<div class="vn-banner vn-banner--warn" role="status"><div>{heard}</div></div>{/if}
  </section>

  <section class="vn-card vs">
    <h3>{t('Natural voices with your own key')}</h3>
    <div class="vn-seg" role="group" aria-label={t('Voice service')}>
      <button type="button" aria-pressed={service === 'azure'} disabled={!!busy} onclick={() => pick('azure')}>Microsoft Azure</button>
      <button type="button" aria-pressed={service === 'google'} disabled={!!busy} onclick={() => pick('google')}>Google Cloud</button>
    </div>
    <p>{service === 'azure' ? t('Hoài My (female) and Nam Minh (male), the same Vietnamese voices as in Microsoft Edge. Once there is a key, Hoài My reads unless you choose another.') : t('Chirp 3 HD, Neural2, WaveNet and the others Google has for your language.')}</p>
    {#if has}
      <div class="vs-has"><span class="app-inline"><CircleCheck />{t('The key is saved.')}{#if service === 'azure' && s?.azureRegion}{' '}{t('Region: {region}', { region: s.azureRegion })}{/if}</span>
        <button type="button" class="vn-btn" disabled={!!busy} onclick={() => (removing = true)}>{t('Remove the key')}</button></div>
    {:else}
      <div class="vs-two" class:vs-one={service === 'google'}>
        <div class="vn-field">
          <label for="vs-key">{t('API key')}</label>
          <PasswordInput id="vs-key" bind:value={key} autocomplete="off" disabled={!!busy} />
        </div>
        {#if service === 'azure'}
          <div class="vn-field">
            <label for="vs-region">{t('Region')}</label>
            <input id="vs-region" class="vn-input vn-input--mono" bind:value={region} maxlength="40" spellcheck="false" autocomplete="off" autocapitalize="off" disabled={!!busy} />
          </div>
        {/if}
      </div>
      <button type="button" class="vn-btn vn-btn--soft vs-start" onclick={() => void openExternal(page)}><ExternalLink />{t('Get a key from {name}', { name })}</button>
      <AIAccept bind:checked={accept} disabled={!!busy} text={t('I agree that the words to be read, which may hold names and number plates, are sent to {name}, and that it may charge my account.', { name })} />
      <button type="button" class="vn-btn vn-btn--primary vs-start" disabled={!!busy || !key.trim() || !accept || (service === 'azure' && !region.trim())} onclick={() => void save()}>{#if busy === 'key'}<LoaderCircle class="app-spin" />{/if}{t('Test and save')}</button>
    {/if}
    {#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
    <p class="vs-muted">{t('The key is kept locked on this computer. When the service does not answer, the voice of this computer reads instead.')}</p>
  </section>
  {#snippet footer()}<button class="vn-btn" disabled={!!busy} onclick={onclose}>{t('Close')}</button>{/snippet}
</Dialog>

<Dialog open={removing} size="sm" title={t('Remove the key of {name}?', { name })} onclose={() => (removing = false)}>
  <p>{t('Scenarios that use its voices go on, read by the voice of this computer. To use them again you need the key once more.')}</p>
  {#snippet footer()}
    <button class="vn-btn" onclick={() => (removing = false)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--danger" onclick={() => void remove()}>{t('Remove')}</button>
  {/snippet}
</Dialog>

<style>
  .vs { display: flex; flex-direction: column; gap: var(--space-4); padding: var(--space-4); }
  .vs + .vs { margin-top: var(--space-4); }
  .vs h3 { margin: 0; font-size: 15px; line-height: 22px; }
  .vs p { margin: 0; }
  .vs-two { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-4); align-items: start; }
  .vs-one { grid-template-columns: 1fr; }
  .vs-speed { display: flex; align-items: center; gap: var(--space-2); }
  .vs-speed .vn-input { flex: 0 0 64px; width: 64px; }
  .vs-bad { color: var(--danger); }
  .vs-range { flex: 1; min-width: 0; height: 40px; margin: 0; accent-color: var(--brand-fill); }
  .vs-start, .vs .vn-seg { align-self: flex-start; }
  .vs-has { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); }
  .vs-has :global(svg) { color: var(--ok); }
  .vs-muted { color: var(--ink-muted); font-size: 13px; font-weight: 400; }
</style>
