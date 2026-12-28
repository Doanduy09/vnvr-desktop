// Words of the AI page: states, providers, detector kinds and the core's messages.

import { t } from './i18n.svelte.ts';
import { unavailableText } from './errors.ts';
import { RpcError } from '../core/client.ts';
import { ErrorCode, type AIChannelState, type AIDetector, type AIState } from '../core/types.ts';

export function aiStateLabel(s: AIState): string {
  switch (s) {
    case 'off':
      return t('Off');
    case 'missing':
      return t('Not downloaded');
    case 'downloading':
      return t('Downloading…');
    case 'starting':
      return t('Starting…');
    case 'running':
      return t('Running');
    case 'paused':
      return t('Paused');
    default:
      return t('Stopped');
  }
}

export const aiStateTone: Record<AIState, '' | 'ok' | 'warn' | 'danger' | 'brand'> = {
  off: '',
  missing: '',
  downloading: 'brand',
  starting: 'brand',
  running: 'ok',
  failed: 'danger',
  paused: 'warn',
};

export function providerLabel(p: string | undefined): string {
  switch (p) {
    case 'cpu':
      return t('CPU');
    case 'coreml':
      return 'CoreML';
    case 'directml':
      return 'DirectML';
    case 'http':
      return t('Plugin');
    default:
      return p ?? '';
  }
}

/** The model doing the detection, by name. The built-in one is YOLOX-s, and
 *  YOLOX-Nano where only the CPU runs it. */
export function modelName(d: AIDetector, model?: string): string {
  if (d.kind !== 'builtin') return `${d.name}${d.version ? ` ${d.version}` : ''}`;
  return t('{model} (built-in)', { model: d.id === 'builtin-nano' || model === 'yolox_nano' ? 'YOLOX-Nano 416' : 'YOLOX-s 416' });
}

/** The models of a camera, by name. */
export function cameraModels(c: AIChannelState | undefined): string {
  return (c?.models ?? []).map((m) => (m.id === 'builtin' || m.id === 'builtin-nano' ? modelName({ id: m.id, kind: 'builtin', name: m.name, classes: [] }, m.model) : m.name)).join(', ');
}

export function detectorKindLabel(k: AIDetector['kind']): string {
  switch (k) {
    case 'builtin':
      return t('Built-in');
    case 'pack':
      return t('Model pack');
    default:
      return t('Plugin');
  }
}

/**
 * The core's message for detector and AI-file errors. It is an English t()
 * key saying what is wrong with a pack or a plugin, with `data` for its
 * placeholders, so it is shown instead of the generic "not valid" text.
 */
export function aiErrorText(e: unknown): string {
  const err = RpcError.from(e);
  if (err.code === ErrorCode.CoreUnavailable) return unavailableText(err);
  if (err.message === 'Invalid parameters.') return t('Some details are missing or not valid.');
  if (err.message === 'Not found.') return t('This item no longer exists.');
  return t(err.message, err.data);
}
