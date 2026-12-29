<script lang="ts">
  // The AI providers this computer may send pictures to.
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { aiErrorText } from '../lib/ai-text.ts';
  import { kindName, serviceHost } from '../lib/ai-cloud.ts';
  import type { AICloud, AICloudService } from '../core/index.ts';
  import ProviderLogo from './ProviderLogo.svelte';
  import Dialog from './Dialog.svelte';
  import AIServiceForm from './AIServiceForm.svelte';
  import Cloud from '@lucide/svelte/icons/cloud';
  import Plus from '@lucide/svelte/icons/plus';
  import Trash from '@lucide/svelte/icons/trash';

  interface Props {
    /** Grows when a service was added elsewhere: read again. */
    version: number;
    onadd: () => void;
  }
  let { version, onadd }: Props = $props();

  let cloud = $state<AICloud | null>(null);
  let editing = $state<AICloudService | null>(null);
  let removing = $state<AICloudService | null>(null);
  let busy = $state(false);
  let error = $state('');

  $effect(() => {
    void version;
    app.core?.aiCloud().then((c) => (cloud = c), () => {});
  });
  /** Scenarios that ask each service. */
  let asked = $state<Record<string, number>>({});
  $effect(() => {
    app.core?.flows().then((r) => {
      const n: Record<string, number> = {};
      for (const f of r.flows) for (const id of new Set(f.nodes.filter((x) => x.type === 'ask').map((x) => x.cfg.service ?? ''))) n[id] = (n[id] ?? 0) + 1;
      asked = n;
    }, () => {});
  });
  const uses = (s: AICloudService) => (cloud?.checks ?? []).filter((c) => c.service === s.id);

  async function remove() {
    if (!app.core || !removing) return;
    busy = true;
    error = '';
    try {
      cloud = await app.core.aiCloudServiceRemove(removing.id);
    } catch (e) {
      error = aiErrorText(e);
    } finally {
      removing = null;
      busy = false;
    }
  }
</script>

{#if cloud}
  <section class="vn-section">
    <div class="vn-section__head">
      <Cloud class="vn-ico--lg" /><h2>{t('AI providers')}</h2><span class="app-spacer"></span>
      {#if cloud.services.length}<button class="vn-btn vn-btn--soft" onclick={onadd}><Plus />{t('Add an AI provider')}</button>{/if}
    </div>
    <div class="vn-card app-ai-card">
      {#each cloud.services as s (s.id)}
        {@const n = uses(s).length}
        {@const m = asked[s.id] ?? 0}
        <div class="vn-row app-ai-det">
          <span class="app-ai-det__icon"><ProviderLogo kind={s.kind} /></span>
          <div class="vn-row__main">
            <div class="app-ai-det__title"><b>{s.name}</b>{#if s.name !== kindName(s.kind)}<span class="vn-badge">{kindName(s.kind)}</span>{/if}
              {#if n}<span class="vn-badge">{t('{count, plural, one {# question} other {# questions}}', { count: n })}</span>{/if}
              {#if m}<span class="vn-badge">{t('{count, plural, one {# scenario} other {# scenarios}}', { count: m })}</span>{/if}
              {#if !s.hasKey && s.kind !== 'custom'}<span class="vn-badge vn-badge--danger">{t('Key missing')}</span>{/if}</div>
            <span class="app-ai-det__meta">{t('Today: {n} of {max} pictures', { n: s.today.toLocaleString(), max: s.dailyMax.toLocaleString() })} · <span class="vn-mono">{s.model ? `${s.model} · ` : ''}{serviceHost(s)}</span></span>
          </div>
          <div class="app-ai-det__actions">
            <button class="vn-btn vn-btn--ghost" onclick={() => (editing = s)}>{t('Change')}</button>
            <button class="vn-btn vn-btn--ghost vn-btn--icon" disabled={n > 0 || m > 0} aria-label={t('Remove {name}', { name: s.name })} title={m ? t('In use: take it out of the scenarios first.') : n ? t('In use: remove its questions from the cameras first.') : t('Remove {name}', { name: s.name })} onclick={() => (removing = s)}><Trash /></button>
          </div>
        </div>
      {:else}
        <p class="app-ai-small">{t('Claude, Gemini, OpenAI, OpenRouter, Google Cloud Vision or your own server can answer questions about a camera’s picture, such as “Is someone asleep?”. Pictures are sent only for the cameras and times you choose.')}</p>
        <div><button class="vn-btn vn-btn--soft" onclick={onadd}><Plus />{t('Add an AI provider')}</button></div>
      {/each}
      {#if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
    </div>
  </section>
{/if}

<Dialog open={!!editing} size="lg" title={t('Change {name}', { name: editing?.name ?? '' })} onclose={() => !busy && (editing = null)}>
  {#if editing}<AIServiceForm service={editing} bind:busy onsaved={(c) => { cloud = c; editing = null; }} />{/if}
</Dialog>
<Dialog open={!!removing} size="sm" title={t('Remove {name}?', { name: removing?.name ?? '' })} onclose={() => (removing = null)}>
  <p>{t('Its key is deleted from this computer. The account at the provider stays; delete the key there too if you no longer need it.')}</p>
  {#snippet footer()}
    <button class="vn-btn" onclick={() => (removing = null)}>{t('Cancel')}</button>
    <button class="vn-btn vn-btn--danger" disabled={busy} onclick={() => void remove()}>{t('Remove')}</button>
  {/snippet}
</Dialog>
