// Short messages at the bottom of the window, e.g. "Clip saved".

export interface Toast {
  id: number;
  text: string;
  kind: 'ok' | 'danger' | 'busy';
  /** Optional button, e.g. Show in folder. */
  action?: { label: string; run: () => void };
}

export const toasts = $state<Toast[]>([]);
let seq = 0;

/** ms 0: stays until dismissed. Returns its id, for retext and dismiss. */
export function toast(text: string, opts: { kind?: Toast['kind']; action?: Toast['action']; ms?: number } = {}): number {
  const id = ++seq;
  toasts.push({ id, text, kind: opts.kind ?? 'ok', action: opts.action });
  if (opts.ms !== 0) setTimeout(() => dismiss(id), opts.ms ?? 6000);
  return id;
}

/** Changes the words of a message still on screen. */
export function retext(id: number, text: string): void {
  const m = toasts.find((x) => x.id === id);
  if (m) m.text = text;
}

export function dismiss(id: number): void {
  const i = toasts.findIndex((t) => t.id === id);
  if (i >= 0) toasts.splice(i, 1);
}
