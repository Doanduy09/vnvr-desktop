// Pictures and clips the user saves. The core writes them to Pictures/VNVR
// and Movies/VNVR (Videos/VNVR on Windows) one file each;
// a toast names the file and offers to show it in its folder.

import { revealLabel } from './reveal.ts';
import { app } from './app.svelte.ts';
import { dismiss, retext, toast } from './toast.svelte.ts';
import { t } from './i18n.svelte.ts';
import { errorText } from './errors.ts';
import { revealPath, type ClipBoxes, type ClipBoxesState } from '../core/index.ts';

const fileName = (p: string) => p.split(/[\\/]/).pop() ?? p;
const reveal = (path: string) => ({ label: revealLabel(), run: () => void revealPath(path).catch(() => undefined) });

/** Saves a JPEG/PNG given as base64 (no data: prefix). */
export async function savePicture(deviceId: string, channel: number, data: string): Promise<boolean> {
  try {
    const f = await app.core!.saveImage(deviceId, channel, data);
    toast(t('Picture saved: {name}', { name: fileName(f.path) }), { action: reveal(f.path) });
    return true;
  } catch (e) {
    toast(errorText(e), { kind: 'danger' });
    return false;
  }
}

/** Asks the device for a snapshot and saves it (when no video frame is on screen). */
export async function saveSnapshot(deviceId: string, channel: number): Promise<boolean> {
  try {
    const snap = await app.core!.snapshot(deviceId, channel);
    return await savePicture(deviceId, channel, snap.data);
  } catch (e) {
    toast(errorText(e), { kind: 'danger' });
    return false;
  }
}

export interface ClipHandle {
  id: string;
  /** When recording started (ms). */
  at: number;
}

function sizeText(bytes: number): string {
  const mb = bytes / 1e6;
  return mb >= 1 ? `${mb.toFixed(1)} MB` : `${Math.ceil(bytes / 1e3)} kB`;
}

/** Starts saving what a track carries; null (and a toast) on failure. boxes: a copy with them drawn follows. */
export async function startClip(trackId: string, boxes?: ClipBoxes): Promise<ClipHandle | null> {
  try {
    const c = await app.core!.clipStart(trackId, boxes);
    return { id: c.clipId, at: Date.now() };
  } catch (e) {
    toast(errorText(e), { kind: 'danger' });
    return null;
  }
}

export async function stopClip(clip: ClipHandle): Promise<void> {
  const core = app.core!;
  // Listening before the stop: the first word can come before its answer.
  let show: ((s: ClipBoxesState) => void) | null = null;
  const early: ClipBoxesState[] = [];
  const off = core.onClipBoxes((s) => {
    if (s.clipId !== clip.id) return;
    if (show) show(s);
    else early.push(s);
  });
  try {
    const r = await core.clipStop(clip.id);
    toast(t('Clip saved: {name} ({size})', { name: fileName(r.path), size: sizeText(r.bytes) }), { action: reveal(r.path) });
    if (!r.boxes) return off();
    const words = (p: number) => t('Making the copy with AI boxes: {percent}%', { percent: Math.floor(p * 100) });
    const id = toast(words(0), { kind: 'busy', ms: 0, action: { label: t('Stop'), run: () => void core.clipBoxesCancel(clip.id).catch(() => undefined) } });
    show = (s) => {
      if (s.state === 'running') return retext(id, words(s.progress));
      off();
      dismiss(id);
      if (s.state === 'done' && s.path) toast(t('Copy with AI boxes saved: {name} ({size})', { name: fileName(s.path), size: sizeText(s.bytes ?? 0) }), { action: reveal(s.path), ms: 12000 });
      else if (s.state === 'empty') toast(t('No copy with AI boxes: the AI saw nothing during this clip.'));
      else if (s.state === 'cancelled') toast(t('The copy with AI boxes was stopped. The clip itself is saved.'));
      else toast(t('Could not make the copy with AI boxes. The clip itself is saved.'), { kind: 'danger' });
    };
    early.forEach(show);
  } catch (e) {
    off();
    toast(errorText(e), { kind: 'danger' });
  }
}

/** mm:ss since `at`. */
export function elapsed(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000));
  return `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`;
}
