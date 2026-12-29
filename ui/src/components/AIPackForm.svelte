<script lang="ts">
  // Add a model of the user's own: an .onnx file, which is then described and
  // tried (AIOwnModelForm), or a finished pack as a .zip or folder; from this
  // computer or an https address. On the desktop it is chosen in a window or dropped here; a browser
  // names a path on the computer VNVR runs on.
  import { t, currentLanguage } from '../lib/i18n.svelte.ts';
  import { app } from '../lib/app.svelte.ts';
  import { aiErrorText } from '../lib/ai-text.ts';
  import { guideUrl } from '../lib/help.ts';
  import { isTauri } from '../core/tauri.ts';
  import { openExternal, RpcError, type AIDetector, type AIDraft } from '../core/index.ts';
  import AIAccept from './AIAccept.svelte';
  import AIOwnModelForm from './AIOwnModelForm.svelte';
  import AIProgress from './AIProgress.svelte';
  import FileBox from '@lucide/svelte/icons/file-box';
  import CircleHelp from '@lucide/svelte/icons/circle-question-mark';
  import FileArchive from '@lucide/svelte/icons/file-archive';
  import FolderOpen from '@lucide/svelte/icons/folder-open';
  import LoaderCircle from '@lucide/svelte/icons/loader-circle';
  import PackagePlus from '@lucide/svelte/icons/package-plus';
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert';

  interface Props {
    from: 'local' | 'link';
    busy: boolean;
    onadded: (d: AIDetector) => void;
  }
  let { from, busy = $bindable(), onadded }: Props = $props();

  const desktop = isTauri();
  let path = $state('');
  let url = $state('');
  let accept = $state(false);
  let error = $state('');
  /** A pack with this id is there already: it can be replaced. */
  let exists = $state(false);
  let over = $state(false);

  /** The .onnx file being described. */
  let draft = $state.raw<AIDraft | null>(null);

  const isOnnx = (s: string) => /\.onnx$/i.test(s.trim().replace(/[?#].*$/, ''));
  const onnx = $derived(isOnnx(from === 'local' ? path : url));
  const urlBad = $derived(url.trim() !== '' && !/^https:\/\/[^/\s]+\/\S*$/i.test(url.trim()));
  const ready = $derived((accept || onnx) && (from === 'local' ? !!path.trim() : !!url.trim() && !urlBad));
  const fileName = $derived(path.split(/[/\\]/).filter(Boolean).pop() ?? '');

  function choose(p: string) {
    path = p;
    error = '';
    exists = false;
    if (isOnnx(p)) void openOnnx();
  }

  /** Reads what the file says about itself. */
  async function openOnnx() {
    if (!app.core || busy) return;
    busy = true;
    error = '';
    try {
      draft = await app.core.aiDraftOpen(from === 'local' ? { path: path.trim() } : { url: url.trim() });
    } catch (e) {
      error = aiErrorText(e);
    } finally {
      busy = false;
    }
  }
  function dropDraft() {
    if (draft) void app.core?.aiDraftDrop(draft.id).catch(() => {});
    draft = null;
    path = '';
  }
  $effect(() => () => dropDraft());

  async function pick(what: 'folder' | 'file') {
    const { invoke } = await import('@tauri-apps/api/core');
    const p = await invoke<string | null>(what === 'file' ? 'pick_model_file' : 'pick_folder', { title: what === 'file' ? t('Choose the model’s .onnx or .zip file') : t('Choose the model’s folder') }).catch(() => null);
    if (p) choose(p);
  }

  // Tauri delivers dropped files and folders as paths (the webview never sees their content).
  $effect(() => {
    if (from !== 'local' || !desktop) return;
    let gone = false;
    let unlisten: (() => void) | undefined;
    import('@tauri-apps/api/webview')
      .then(({ getCurrentWebview }) =>
        getCurrentWebview().onDragDropEvent((ev) => {
          const p = ev.payload;
          if (p.type === 'enter' || p.type === 'over') over = true;
          else if (p.type === 'leave') over = false;
          else if (p.type === 'drop') {
            over = false;
            if (p.paths[0] && !busy && !draft) choose(p.paths[0]);
          }
        }),
      )
      .then((u) => {
        if (gone) u();
        else unlisten = u;
      })
      .catch(() => {});
    return () => {
      gone = true;
      unlisten?.();
    };
  });

  async function add(replace = false) {
    if (!app.core || !ready || busy) return;
    if (onnx) return openOnnx();
    busy = true;
    error = '';
    exists = false;
    try {
      onadded(await app.core.aiAddPack({ ...(from === 'local' ? { path: path.trim() } : { url: url.trim() }), ...(replace ? { replace } : {}), accept }));
    } catch (e) {
      exists = RpcError.from(e).message === 'A detector with this id is already added.';
      error = aiErrorText(e);
    } finally {
      busy = false;
    }
  }
</script>

{#if draft}
  <AIOwnModelForm {draft} bind:busy onback={dropDraft} {onadded} />
{:else}
{#if from === 'local'}
  {#if desktop}
    <div class="pk-drop" class:pk-drop--over={over} class:pk-drop--has={!!path}>
      {#if path}
        {#if onnx}<FileBox />{:else if /\.zip$/i.test(path)}<FileArchive />{:else}<FolderOpen />{/if}
        <b>{fileName}</b>
        <span class="pk-path">{path}</span>
      {:else}
        <PackagePlus />
        <b>{t('Drop the model’s .onnx file here')}</b>
        <span>{t('A model pack works too: a .zip or a folder')}</span>
      {/if}
      <div class="pk-pick">
        <button type="button" class="vn-btn vn-btn--primary" disabled={busy} onclick={() => void pick('file')}><FileBox />{t('Choose a file')}</button>
        <button type="button" class="vn-btn vn-btn--secondary" disabled={busy} onclick={() => void pick('folder')}><FolderOpen />{t('Choose a pack’s folder')}</button>
      </div>
    </div>
  {:else}
    <div class="vn-field">
      <label for="ai-pack-path">{t('.onnx file, .zip or folder on the computer VNVR runs on')}</label>
      <input id="ai-pack-path" class="vn-input vn-input--mono" bind:value={path} spellcheck="false" autocomplete="off" disabled={busy} oninput={() => (exists = false)} onkeydown={(e) => e.key === 'Enter' && void add()} />
    </div>
  {/if}
{:else}
  <div class="vn-field" class:vn-field--error={urlBad}>
    <label for="ai-pack-url">{t('Address of the .onnx or .zip file')}</label>
    <input id="ai-pack-url" class="vn-input vn-input--mono" type="url" bind:value={url} spellcheck="false" autocomplete="off" placeholder="https://example.com/model.onnx" disabled={busy} oninput={() => (exists = false)} onkeydown={(e) => e.key === 'Enter' && void add()} />
    <span class="vn-field__help">{urlBad ? t('Enter an address that starts with https://.') : t('A link that downloads the file itself, up to 500 MB. Only use an address you trust.')}</span>
  </div>
{/if}
<div class="vn-card pk-help">
  <span>{t('VNVR runs models that find objects: YOLOX, YOLOv5, YOLOv8 and YOLO11, as an .onnx file. A .pt file must be exported to ONNX first. The .onnx file is enough: what it does not say is asked in the next step.')}</span>
  <button type="button" class="vn-btn vn-btn--ghost" onclick={() => void openExternal(`${guideUrl(currentLanguage())}/ai-models.md`)}><CircleHelp />{t('How to export a model to ONNX')}</button>
</div>
{#if !onnx && (from === 'local' ? path.trim() : url.trim())}<AIAccept bind:checked={accept} disabled={busy} />{/if}
{#if exists}
  <div class="vn-banner vn-banner--warn" role="alert"><TriangleAlert />
    <div><b>{t('This model is already on this computer.')}</b> {t('Replacing it changes every camera that uses it. The old file is deleted.')}</div>
    <button type="button" class="vn-btn vn-btn--soft" onclick={() => void add(true)}>{t('Replace it')}</button></div>
{:else if error}<div class="vn-banner vn-banner--danger" role="alert"><div>{error}</div></div>{/if}
{#if busy && from === 'link'}<AIProgress />{/if}
<div class="pk-end">
  <button type="button" class="vn-btn vn-btn--primary" disabled={busy || !ready} onclick={() => void add()}>
    {#if busy}<LoaderCircle class="app-spin" />{onnx ? t('Reading the file…') : t('Checking…')}{:else if onnx}{t('Continue')}{:else}{t('Check and add')}{/if}
  </button>
</div>
{/if}

<style>
  .pk-drop { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: var(--space-1); min-height: 176px; padding: var(--space-5); border: 1.5px dashed var(--line-200); border-radius: var(--radius-md); color: var(--ink-muted); font-size: 13px; text-align: center; transition: border-color .15s ease, background .15s ease; }
  .pk-drop > :global(svg) { width: 28px; height: 28px; margin-bottom: var(--space-1); color: var(--brand); }
  .pk-drop b { font-size: 15px; font-weight: 600; color: var(--ink); overflow-wrap: anywhere; }
  .pk-drop--has { border-style: solid; }
  .pk-drop--over { border-color: var(--brand); background: var(--brand-soft); }
  .pk-path { font-family: var(--font-mono); font-size: 12px; overflow-wrap: anywhere; }
  .pk-pick { display: flex; flex-wrap: wrap; justify-content: center; gap: var(--space-2); margin-top: var(--space-3); }
  .pk-help { display: flex; flex-direction: column; align-items: flex-start; gap: var(--space-1); font-size: 13px; line-height: 19px; color: var(--ink-muted); }
  .pk-help .vn-btn { margin-left: calc(-1 * var(--space-4)); }
  .pk-end { display: flex; justify-content: flex-end; }
</style>
