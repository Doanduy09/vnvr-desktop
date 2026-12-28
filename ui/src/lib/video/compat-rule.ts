// When a camera goes to compatibility mode by itself: its video arrives, and
// this computer keeps failing to show it. A camera that is away or a network
// that drops is not that.

import type { VideoStep } from './diag.ts';

/** This many failures in a row. */
export const BLIND_STRIKES = 3;

export interface Break {
  /** The core converts the video to H.264. */
  converting: boolean;
  /** Where the player was. */
  step: VideoStep;
  /** The gateway hung up. */
  closed: boolean;
  /** The player's description; holds what the core said. */
  detail: string;
  /** It had played well for a while (retry.ts STEADY_MS). */
  steady: boolean;
}

/** Whether this break counts against showing the video here. */
export function blindBreak(b: Break): boolean {
  if (b.closed) return b.converting && b.detail.includes('the converted video ended');
  // A converted video may show a picture and then stall, again and again.
  return b.step === 'decode' || (b.converting && b.step === 'screen');
}

export class BlindStrikes {
  private readonly strikes = new Map<string, number>();

  /** Notes a break; true: time for compatibility mode. */
  add(key: string, b: Break): boolean {
    if (b.steady) this.strikes.delete(key);
    if (!blindBreak(b)) return false;
    const n = (this.strikes.get(key) ?? 0) + 1;
    this.strikes.set(key, n);
    return n >= BLIND_STRIKES;
  }

  forget(key: string): void {
    this.strikes.delete(key);
  }
}
