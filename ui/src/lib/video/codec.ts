// A webview without an H.265 decoder (many Windows computers: it needs one in
// the graphics hardware) never shows an H.265 stream as it is.

import type { StreamKind } from '../../core/types.ts';

/** The codec string offered to the gateway (mse.ts). */
const HEVC = 'video/mp4; codecs="hvc1.1.6.L153.B0"';

export function canPlayHevc(): boolean {
  const w = globalThis as unknown as { ManagedMediaSource?: typeof MediaSource; MediaSource?: typeof MediaSource };
  const ms = w.ManagedMediaSource ?? w.MediaSource;
  // Without MediaSource nothing plays; that fails on its own, with its own words.
  return !ms || ms.isTypeSupported(HEVC);
}

/** A decoder gives up on a good stream now and then; this often in a row it cannot. */
const STRIKES = 2;

export interface DecodeFailure {
  /** The video element's error code; 0: no error, and no picture either. */
  code: number;
  /** A picture came out before it failed. */
  pictures: boolean;
  /** It had played well for a while (retry.ts STEADY_MS). */
  steady: boolean;
}

/**
 * The H.265 streams this computer failed to decode although the webview says
 * it plays H.265. That answer is about the format in general: whether the
 * graphics hardware takes a stream shows only when its decoder is started
 * (two graphics cards, a driver, the picture size). Kept until the app closes
 * and shared by every tile, so a stream is not tried in vain each time.
 */
export class HevcFailures {
  private readonly strikes = new Map<string, number>();
  private readonly failed = new Set<string>();

  /** Notes that H.265 played as it is failed; true: do not try it again. */
  add(key: string, f: DecodeFailure): boolean {
    const n = (f.steady ? 0 : (this.strikes.get(key) ?? 0)) + 1;
    this.strikes.set(key, n);
    // 4 (source not supported) before any picture: no decoder took the stream.
    if ((f.code === 4 && !f.pictures) || n >= STRIKES) this.failed.add(key);
    return this.failed.has(key);
  }

  has(key: string): boolean {
    return this.failed.has(key);
  }

  /** Lets it be tried again: nothing else could show it either. */
  forget(key: string): void {
    this.strikes.delete(key);
    this.failed.delete(key);
  }
}

export interface Plan {
  stream: StreamKind;
  /** Ask the core to convert it to H.264. */
  transcode: boolean;
}

/**
 * What to open for the stream wanted. H.265 that cannot play here (hevc) is
 * converted; where that failed for the HD stream the SD one is taken. null:
 * nothing can be shown.
 */
export function plan(wanted: StreamKind, isH265: (s: StreamKind) => boolean, hevc: (s: StreamKind) => boolean, convertFailed: (s: StreamKind) => boolean): Plan | null {
  for (const stream of wanted === 'main' ? (['main', 'sub'] as const) : (['sub'] as const)) {
    if (!isH265(stream) || hevc(stream)) return { stream, transcode: false };
    if (!convertFailed(stream)) return { stream, transcode: true };
  }
  return null;
}
