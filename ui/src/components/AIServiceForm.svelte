<script lang="ts">
  // Add or change a cloud AI service. The core asks it about a drawn picture
  // before it is saved; the key goes to the computer's vault and never back.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { aiErrorText } from '../lib/ai-text.ts';
  import { CLAUDE_MODELS, claudeHint, kindHint, kindInfo, kindName, SERVICE_KINDS, serviceHost, serviceUrlOk } from '../lib/ai-cloud.ts';
  import { openExternal, type AICloud, type AICloudKind, type AICloudService } from '../core/index.ts';
  import AIAccept from './AIAccept.svelte';
  import PasswordInput from './PasswordInput.svelte';
  import ExternalLink from '@lucide/svelte/icons/external-link';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import Network from '@lucide/svelte/icons/network';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  interface Props {
    /** Change this one; none: add. */
    service?: AICloudService;
    busy: boolean;
    onsaved: (c: AICloud, name: string) => void;
    /** A detection service on the local network instead. */
    onlan?: () => void;
  }
  let { service, busy = $bindable(), onsaved, onlan }: Props = $props();

  // svelte-ignore state_referenced_locally
  const first = service;
  let kind = $state<AICloudKind>(first?.kind ?? 'claude');
  let name = $state(first?.name ?? kindName('claude'));
  let url = $state(first?.url ?? '');
  let model = $state(first?.model ?? '');
  let key = $state('');
  let dailyMax = $state(first?.dailyMax ?? 2000);
  let accept = $state(false);
  let error = $state('');

  const keep = $derived(!!first?.hasKey && first.kind === kind && (kind !== 'custom' || first.url === url.trim()));
  const urlBad = $derived(kind === 'custom' && url.trim() !== '' && !serviceUrlOk(url));
  const maxBad = $derived(!(Number.isInteger(dailyMax) && dailyMax >= 1 && dailyMax <= 100000));
  const ready = $derived(!!name.trim() && !maxBad && accept && (kind === 'gvision' || !!model.trim()) && (kind === 'custom' ? !!url.trim() && !urlBad : !!key.trim() || keep));
  const host = $derived(serviceHost({ kind, url }));

  function pick(k: AICloudKind) {
    if (k === kind) return;
    const old = kindName(kind);
    if (!name.trim() || name === old) name = kindName(k);
    kind = k;
    model = kindInfo(k).model ?? '';
    key = '';
    error = '';
    accept = false;
  }

  async function save() {
    if (!app.core || !ready || busy) return;
    busy = true;
    error = '';
    try {
      const c = await app.core.aiCloudService({ id: first?.id, kind, name: name.trim(), url: kind === 'custom' ? url.trim() : undefined, model: kind === 'gvision' ? undefined : model.trim(), dailyMax, key: key.trim() || undefined, accept });
      onsaved(c, name.trim());
    } catch (e) {
      error = aiErrorText(e);
    } finally {
      busy = false;
    }
  }
</script>

<p>{t('The provider’s model answers a question about a camera’s picture from time to time, such as “Is someone on the phone?”. Yes becomes an event. It does not watch the video.')}</p>
<div class="sv-kinds" role="radiogroup" aria-label={t('AI provider')}>
  {#each SERVICE_KINDS as k (k.kind)}
    <button type="button" role="radio" aria-checked={kind === k.kind} class="sv-kind" disabled={busy} onclick={() => pick(k.kind)}><b>{kindName(k.kind)}</b><span>{kindHint(k.kind)}</span></button>
  {/each}
  {#if onlan}
    <button type="button" class="sv-kind" disabled={busy} onclick={onlan}><b class="app-inline"><Network />{t('Detector on your network')}</b><span>{t('DeepStack, CodeProject.AI: checks every frame')}</span></button>
  {/if}
</div>
<div class="sv-form">
  {#if kind === 'custom'}
    <div class="vn-field sv-full" class:vn-field--error={urlBad}>
      <label for="sv-url">{t('Address')}</label>
      <input id="sv-url" class="vn-input vn-input--mono" bind:value={url} spellcheck="false" autocomplete="off" placeholder="http://192.168.1.50:11434/v1" disabled={busy} />
      <span class="vn-field__help">{urlBad ? t('Enter an address that starts with https://. http:// works only on your local network.') : t('The part before /chat/completions. The model must be able to read pictures.')}</span>
    </div>
  {/if}
  <div class="vn-field sv-full">
    <label for="sv-key">{t('API key')}</label>
    <PasswordInput id="sv-key" bind:value={key} autocomplete="off" disabled={busy} placeholder={keep ? t('Saved. Leave empty to keep it.') : kind === 'custom' ? t('Leave empty if the server needs none') : ''} />
    <span class="sv-help">{t('Kept locked on this computer, sent only to {host}.', { host: host || t('the provider') })}
      {#if kindInfo(kind).keyUrl}<button type="button" class="sv-link" onclick={() => void openExternal(kindInfo(kind).keyUrl!)}>{t('Get a key')}<ExternalLink /></button>{/if}</span>
  </div>
  <div class="vn-field">
    <label for="sv-name">{t('Name')}</label>
    <input id="sv-name" class="vn-input" bind:value={name} maxlength="64" disabled={busy} />
  </div>
  {#if kind === 'claude'}
    <div class="vn-field sv-full">
      <span class="sv-label" id="sv-claude">{t('Choose a Claude model')}</span>
      <div class="sv-kinds" role="radiogroup" aria-labelledby="sv-claude">
        {#each CLAUDE_MODELS as m (m.id)}<button type="button" role="radio" aria-checked={model === m.id} class="sv-kind" disabled={busy} onclick={() => (model = m.id)}><b>{m.name}</b><span>{claudeHint(m.id)}</span></button>{/each}
        {#if model && !CLAUDE_MODELS.some((m) => m.id === model)}<button type="button" role="radio" aria-checked="true" class="sv-kind"><b>{model}</b></button>{/if}
      </div>
    </div>
  {:else if kind !== 'gvision'}
    <div class="vn-field">
      <label for="sv-model">{t('Model')}</label>
      <input id="sv-model" class="vn-input vn-input--mono" bind:value={model} spellcheck="false" autocomplete="off" placeholder={kind === 'openrouter' ? 'provider/model' : kind === 'custom' ? 'llava' : ''} disabled={busy} />
    </div>
  {/if}
  <div class="vn-field" class:vn-field--error={maxBad}>
    <label for="sv-max">{t('Most pictures a day')}</label>
    <input id="sv-max" class="vn-input" type="number" min="1" max="100000" step="1" bind:value={dailyMax} disabled={busy} />
  </div>
</div>
<div class="vn-banner vn-banner--warn" role="note"><TriangleAlert /><div>
  {kind === 'custom'
    ? t('Pictures of the cameras you choose are sent to this server. Who can see them there is up to whoever runs it.')
    : t('Pictures of the cameras you choose leave this computer and go to {name}, which charges your account by its own prices. How long it keeps them and whether it learns from them is in its terms: read them first.', { name: kindName(kind) })}
</div></div>
<AIAccept bind:checked={accept} disabled={busy} text={t('I agree to send pictures there. I take responsibility for the cost, for telling the people on camera, and for following the law.')} />
{#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
<div class="sv-end">
  <span class="app-ai-small">{t('A drawn test picture is sent first, not one from your cameras.')}</span>
  <button type="button" class="vn-btn vn-btn--primary" disabled={busy || !ready} onclick={() => void save()}>
    {#if busy}<LoaderCircle class="app-spin" />{t('Testing…')}{:else}{first ? t('Test and save') : t('Test and add')}{/if}
  </button>
</div>

<style>
  .sv-kinds { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: var(--space-2); }
  .sv-kind { display: flex; flex-direction: column; gap: 2px; padding: var(--space-3); border: 1px solid var(--line-100); border-radius: var(--radius-md); background: var(--bg-100); color: var(--ink); font: inherit; font-size: 14px; text-align: left; cursor: pointer; }
  .sv-kind:hover { background: var(--bg-200); }
  .sv-kind:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .sv-kind[aria-checked='true'] { border-color: var(--brand); background: var(--brand-soft); }
  .sv-kind b { font-weight: 600; }
  .sv-kind b :global(svg) { width: 16px; height: 16px; }
  .sv-kind span { font-size: 12px; line-height: 17px; color: var(--ink-muted); }
  .sv-form { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: var(--space-3); }
  .sv-label { font-size: 14px; font-weight: 500; }
  .sv-full { grid-column: 1 / -1; }
  .sv-help { display: flex; flex-wrap: wrap; align-items: center; gap: 0 var(--space-2); font-size: 13px; color: var(--ink-muted); }
  .sv-link { display: inline-flex; align-items: center; gap: 4px; padding: 0; border: 0; background: none; color: var(--brand); font: inherit; cursor: pointer; }
  .sv-link:hover { text-decoration: underline; }
  .sv-link :global(svg) { width: 13px; height: 13px; }
  .sv-end { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--space-2) var(--space-4); }
</style>
