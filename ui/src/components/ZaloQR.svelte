<script lang="ts">
  // Signing in to Zalo Chat: the QR code of Zalo, scanned with the phone.
  import type { NotifySignIn } from '../core/index.ts';
  import { t } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { errorText } from '../lib/errors.ts';
  import { testErrorText } from '../lib/notify.ts';
  import { RpcError } from '../core/index.ts';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import RefreshCw from '@lucide/svelte/icons/refresh-cw';

  interface Props {
    /** The account to sign in again; none: a new one. */
    id?: string;
    alerts: boolean;
    ondone: (id: string) => void;
  }
  let { id, alerts, ondone }: Props = $props();

  let st = $state<NotifySignIn>({ state: 'starting' });
  let tries = $state(0);
  const going = $derived(st.state === 'starting' || st.state === 'qr' || st.state === 'scanned');

  $effect(() => {
    void tries;
    const core = app.core;
    if (!core) return;
    let gone = false, timer: ReturnType<typeof setTimeout>;
    st = { state: 'starting' };
    const look = async () => {
      try {
        const s = await core.signInStatus();
        if (gone) return;
        st = s;
        if (s.state === 'done' && s.id) return ondone(s.id);
        if (s.state !== 'starting' && s.state !== 'qr' && s.state !== 'scanned') return;
      } catch {
        // Asked again.
      }
      if (!gone) timer = setTimeout(look, 1000);
    };
    core.startSignIn(alerts, id).then(() => { if (!gone) void look(); }, (e) => { if (!gone) st = { state: 'failed', error: { code: 0, message: errorText(e) } }; });
    return () => {
      gone = true;
      clearTimeout(timer);
      // One that ended is not cancelled: that could reach the core after the next one began.
      if (st.state === 'starting' || st.state === 'qr' || st.state === 'scanned') void core.cancelSignIn().catch(() => {});
    };
  });

  const why = $derived.by(() => {
    switch (st.state) {
      case 'expired':
        return t('The QR code expired.');
      case 'declined':
        return t('The sign-in was refused on the phone.');
      case 'other':
        return t('That was another Zalo account ({name}). Scan with the account this entry belongs to, or add the other one as a new account.', { name: st.name ?? '' });
      case 'failed':
        return st.error?.code ? testErrorText('zalochat', new RpcError(st.error.code, st.error.message)) : (st.error?.message ?? t('Signing in to Zalo failed'));
      default:
        return t('The sign-in was stopped.');
    }
  });
</script>

<div class="zq" aria-live="polite">
  {#if st.state === 'qr' && st.qr}
    <img src="data:image/png;base64,{st.qr}" alt={t('QR code to sign in to Zalo')} width="220" height="220" />
    <p><b>{t('Open Zalo on your phone, choose the QR scanner, and scan this code.')}</b></p>
    <p class="note">{t('Then confirm the sign-in on the phone. Zalo shows it as a new sign-in on a computer.')}</p>
  {:else if going || st.state === 'done'}
    <LoaderCircle class="app-spin" size={32} />
    <p>{st.state === 'scanned' ? t('Scanned by {name}. Confirm the sign-in on the phone.', { name: st.name ?? '' }) : st.state === 'done' ? t('Signed in.') : t('Asking Zalo for a QR code…')}</p>
  {:else}
    <p role="alert">{why}</p>
    <button type="button" class="vn-btn vn-btn--primary" onclick={() => tries++}><RefreshCw />{t('Get a new code')}</button>
  {/if}
</div>

<style>
  .zq { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: var(--space-3); min-height: 320px; text-align: center; }
  .zq p { margin: 0; font-size: 14px; line-height: 21px; }
  .zq .note { font-size: 13px; line-height: 19px; color: var(--ink-muted); }
  img { padding: 8px; border-radius: var(--radius-md); background: #fff; border: 1px solid var(--line-100); image-rendering: pixelated; }
</style>
