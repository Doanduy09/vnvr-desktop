// How the H.265 of a camera is shown on this computer: decided here (auto), or
// by the user, who can tell better when that goes wrong. Kept per camera.

import type { StreamKind } from '../../core/types.ts';
import type { ChannelKey } from '../wall.ts';
import { canPlayHevc, HevcFailures, type DecodeFailure } from './codec.ts';

/** direct: played as it comes; converted: to H.264 by the core. */
export const DECODINGS = ['auto', 'direct', 'converted'] as const;
export type Decoding = (typeof DECODINGS)[number];

const KEY = 'vnvr.live.decoding';

/** The stored choices; anything unknown is left out. */
export function parseDecodings(text: string | null | undefined): Record<ChannelKey, Decoding> {
  try {
    const v: unknown = JSON.parse(text ?? '{}');
    if (!v || typeof v !== 'object' || Array.isArray(v)) return {};
    return Object.fromEntries(Object.entries(v).filter(([, x]) => x === 'direct' || x === 'converted')) as Record<ChannelKey, Decoding>;
  } catch {
    return {};
  }
}

function stored(): string | null {
  try {
    return globalThis.localStorage?.getItem(KEY) ?? null;
  } catch {
    return null;
  }
}

const id = (key: ChannelKey, stream: StreamKind) => `${key}/${stream}`;

class DecodingChoices {
  private chosen = $state<Record<ChannelKey, Decoding>>(parseDecodings(stored()));
  /** Cameras that sent H.265 although they are on record as something else. */
  private seen = $state<Record<ChannelKey, true>>({});
  private readonly failures = new HevcFailures();
  /** The same for H.264: streams the webview's decoder gives up on. */
  private readonly damaged = new HevcFailures();
  private readonly repairs = new Map<string, number>();
  /** Counts up with every change of `failures`. */
  private changes = $state(0);

  of(key: ChannelKey): Decoding {
    return this.chosen[key] ?? 'auto';
  }

  set(key: ChannelKey, how: Decoding): void {
    const next = { ...this.chosen };
    if (how === 'auto') delete next[key];
    else next[key] = how;
    this.chosen = next;
    try {
      globalThis.localStorage?.setItem(KEY, JSON.stringify(next));
    } catch {
      // Not kept after closing; it still counts now.
    }
  }

  saw(key: ChannelKey): void {
    if (!this.seen[key]) this.seen = { ...this.seen, [key]: true };
  }

  sawHevc(key: ChannelKey): boolean {
    return !!this.seen[key];
  }

  /** Whether H.265 of the stream plays here as it comes, as far as known. */
  plays(key: ChannelKey, stream: StreamKind): boolean {
    void this.changes;
    return canPlayHevc() && !this.failures.has(id(key, stream));
  }

  /** Notes a failure to decode it; true: it does not play here. */
  failed(key: ChannelKey, stream: StreamKind, f: DecodeFailure): boolean {
    const gone = this.failures.add(id(key, stream), f);
    this.changes++;
    return gone;
  }

  /** Notes that H.264 broke the decoder; true: have the core repair it. */
  brokeOn(key: ChannelKey, stream: StreamKind, f: DecodeFailure): boolean {
    const k = id(key, stream);
    if (!this.damaged.add(k, f)) return false;
    this.repairs.set(k, 1);
    return true;
  }

  /** H.264 no chip can read was seen: repaired from now on. True: it was not yet. */
  glued(key: ChannelKey, stream: StreamKind): boolean {
    const k = id(key, stream);
    if (this.repairs.get(k)) return false;
    this.repairs.set(k, 1);
    return true;
  }

  /** How the core is to repair the H.264 stream (core/types.ts); 0: not at all. */
  repair(key: ChannelKey, stream: StreamKind): number {
    return this.repairs.get(id(key, stream)) ?? 0;
  }

  /** This repair did not help. True: there is a stronger one; false: as it is again. */
  unrepaired(key: ChannelKey, stream: StreamKind): boolean {
    const k = id(key, stream);
    const next = (this.repairs.get(k) ?? 0) + 1;
    if (next <= 2) {
      this.repairs.set(k, next);
      return true;
    }
    this.repairs.delete(k);
    this.damaged.forget(k);
    return false;
  }

  forget(key: ChannelKey): void {
    for (const s of ['main', 'sub'] as const) this.failures.forget(id(key, s));
    this.changes++;
  }
}

export const decoding = new DecodingChoices();
