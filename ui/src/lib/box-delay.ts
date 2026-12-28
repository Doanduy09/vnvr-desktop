// Which boxes belong on the picture on screen. The AI looks at some five
// pictures a second and says when each reached this computer; the player says
// the same of the one it shows (video/media-clock.ts). Between two analysed
// pictures a box moves evenly from one place to the next.
import type { AITrackBox } from '../core/index.ts';

export interface Sample {
  /** When the analysed picture reached this computer, ms. */
  at: number;
  boxes: AITrackBox[];
}

/** Older samples than this are never shown. */
const KEEP_MS = 8000;
/** An object missed for this long between two sightings is still followed. */
const BRIDGE_MS = 700;
/** The box goes on by itself this long after the last sighting, */
const AHEAD_MS = 300;
/** and stands still until this long after it. */
const STALE_MS = 500;
/** Speed is taken over at least this long: one box jitters. */
const SPEED_MS = 150;

export function push(samples: Sample[], s: Sample): void {
  // They come in order; a corrected clock may step back a little.
  let i = samples.length;
  while (i > 0 && samples[i - 1]!.at > s.at) i--;
  samples.splice(i, 0, s);
  const newest = samples[samples.length - 1]!.at;
  while (newest - samples[0]!.at > KEEP_MS) samples.shift();
}

const move = (b: AITrackBox, to: AITrackBox, f: number): AITrackBox['box'] => b.box.map((v, k) => v + (to.box[k]! - v) * f) as AITrackBox['box'];

/** The boxes as they were at `time`. */
export function boxesAt(samples: Sample[], time: number): AITrackBox[] {
  let i = samples.length - 1;
  while (i >= 0 && samples[i]!.at > time) i--;
  if (i < 0) return [];
  const out: AITrackBox[] = [];
  const seen = new Set<number>();
  // Everything sighted shortly before, newest sighting first.
  for (let k = i; k >= 0 && time - samples[k]!.at <= BRIDGE_MS; k--) {
    const from = samples[k]!;
    for (const b of from.boxes) {
      if (seen.has(b.id)) continue;
      seen.add(b.id);
      let next: { at: number; b: AITrackBox } | null = null;
      for (let n = i + 1; n < samples.length && samples[n]!.at - from.at <= BRIDGE_MS && !next; n++) {
        const to = samples[n]!.boxes.find((x) => x.id === b.id);
        if (to) next = { at: samples[n]!.at, b: to };
      }
      if (next) {
        // The plate, once read, stays.
        out.push({ ...b, plate: next.b.plate ?? b.plate, box: move(b, next.b, (time - from.at) / (next.at - from.at)) });
        continue;
      }
      const age = time - from.at;
      // Looked at again since, and not there: gone.
      if (k < i || i + 1 < samples.length || age > STALE_MS) continue;
      let before: { at: number; b: AITrackBox } | null = null;
      for (let n = k - 1; n >= 0 && from.at - samples[n]!.at <= BRIDGE_MS && !before; n--) {
        if (from.at - samples[n]!.at < SPEED_MS) continue;
        const was = samples[n]!.boxes.find((x) => x.id === b.id);
        if (was) before = { at: samples[n]!.at, b: was };
      }
      out.push(before ? { ...b, box: move(before.b, b, 1 + Math.min(age, AHEAD_MS) / (from.at - before.at)) } : b);
    }
  }
  return out.sort((a, b) => a.id - b.id);
}
