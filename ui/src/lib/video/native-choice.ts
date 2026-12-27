// When a live tile is played by the app's own player (native.ts) instead of the
// webview's. The rule behind all of it: a camera must never be harder to watch
// because that player exists, so every kind of trouble leads back to the
// webview, where the stream plays as is or converted to H.264.

export interface Situation {
  /** The app has the player and the person did not turn it off. */
  available: boolean;
  /** The tile lets a picture under the page through (live wall only). */
  under: boolean;
  playback: boolean;
  /** Another Hub's camera: its video arrives in a form only the webview reads. */
  remote: boolean;
  /** The person listens: the own player has no sound. */
  sound: boolean;
  /** The stream is known to be H.265. */
  hevc: boolean;
  /** Our player already had its chance at this stream, and only the webview played it. */
  avoid: boolean;
}

/** A picture that lasted this long was fine: what comes next is not the player's fault. */
export const NATIVE_STEADY_MS = 30_000;
/** Pictures that broke off early before the tile stays with the webview. */
const MAX_BREAKS = 2;

/** The core or the camera had no stream to give: says nothing about our player. */
const NO_SOURCE = /Server returned|Connection re(fused|set)/i;
const MAX_REFUSED = 2;

/** One tile's experience with the own player. */
export class NativeChoice {
  /** The webview has its turn. */
  private resting = false;
  private breaks = 0;
  private refused = 0;
  private hadPicture = false;
  private noSource = false;
  private cameBack = false;

  wants(s: Situation): boolean {
    return s.available && s.under && !s.playback && !s.remote && !s.sound && s.hevc && !s.avoid && !this.resting && this.breaks < MAX_BREAKS;
  }

  /** It showed no picture, or lost it after playedMs. True: play this tile in the webview now;
   *  false: open it again as it was. */
  failed(playedMs: number, why = ''): boolean {
    this.hadPicture = playedMs > 0;
    this.noSource = NO_SOURCE.test(why);
    if (playedMs >= NATIVE_STEADY_MS) {
      this.breaks = this.refused = 0;
      this.cameBack = false;
      return false;
    }
    if (playedMs > 0) {
      if (++this.breaks < MAX_BREAKS) return false;
    } else if (this.noSource && ++this.refused <= MAX_REFUSED) return false;
    this.resting = true;
    return true;
  }

  /** The webview plays it. True: ours could not, so it need not make anyone wait again. */
  webviewPlays(): boolean {
    return this.resting && !this.hadPicture && !this.noSource;
  }

  /** The webview has played a while after the camera was away: true once, to give the tile back to ours. */
  takeBack(): boolean {
    if (!this.resting || !this.noSource || this.cameBack) return false;
    this.cameBack = true;
    this.resting = false;
    this.refused = 0;
    return true;
  }

  /** The webview got no picture either: the camera was at fault, not the player. */
  webviewFailed(): void {
    this.resting = false;
    this.refused = 0;
  }

  reset(): void {
    this.resting = this.cameBack = this.noSource = this.hadPicture = false;
    this.breaks = this.refused = 0;
  }
}

export interface Progress {
  frames: number;
  ended: boolean;
  error: string;
}

/** Longest wait for the first picture: a camera may send a whole one only every 10 s. */
export const FIRST_MS = 14_000;
/** A picture standing this long is dead. */
export const STILL_MS = 8000;

/** Learns from the failures of all tiles whether this computer can use the player at all. */
export class Machine {
  private drew = false;
  private readonly at = new Map<string, number>();
  private readonly times = new Map<string, number>();

  picture(): void {
    this.drew = true;
  }

  /** True: do not use the player again in this run of the app. */
  failed(why: string, now: number): boolean {
    // Only when nothing ever drew: another stream may just be of an odd kind.
    if (why.includes('no hardware decoder')) return !this.drew;
    if (why.includes(COVERED)) return this.often(COVERED, now, 2);
    if (why.includes(STOPPED)) return this.often(STOPPED, now, 3);
    return false;
  }

  /** Every tile fails at once: that counts once. */
  private often(what: string, now: number, limit: number): boolean {
    if (now - (this.at.get(what) ?? -Infinity) <= 3000) return false;
    this.at.set(what, now);
    this.times.set(what, (this.times.get(what) ?? 0) + 1);
    return this.times.get(what)! >= limit;
  }
}

const COVERED = 'the window is covered';
const STOPPED = 'the player stopped';

/** The last picture went with the player: nothing is left to see through the page. */
export const pictureLost = (why: string): boolean => why.includes(STOPPED) || why.includes(COVERED);

/** What is wrong with a stream, or '' when it is fine (yet). `quietMs`: since the last new picture. */
export function trouble(p: Progress, quietMs: number): string {
  if (p.ended) return p.error || 'the stream ended';
  if (!p.frames) return quietMs > FIRST_MS ? p.error || 'no picture in time' : '';
  return quietMs > STILL_MS ? p.error || 'the picture stopped' : '';
}
