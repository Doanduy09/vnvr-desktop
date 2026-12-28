// The plates that float up over a live picture: one line per vehicle, the
// newest last, each for a few seconds.
import type { AITrackBox } from '../core/index.ts';

export interface PlateLine {
  /** The vehicle's track. */
  id: number;
  class: string;
  plate: string;
  at: number;
}

/** How long a line stays, */
export const LINE_MS = 20_000;
/** how long a plate has to read the same before it is shown, */
const STEADY_MS = 400;
/** and how long one seen again (a new track of the same vehicle) is not new. */
const AGAIN_MS = 30_000;

export class PlateFeed {
  private lines: PlateLine[] = [];
  private pending = new Map<number, { plate: string; since: number; last: number }>();
  private said = new Map<string, number>();
  private readonly max: number;

  constructor(max: number) {
    this.max = max;
  }

  /** Takes what is on screen now; returns the lines to show, the same array while nothing changed. */
  see(boxes: AITrackBox[], now: number): PlateLine[] {
    let next = this.lines;
    for (const b of boxes) {
      if (!b.plate) continue;
      const p = this.pending.get(b.id);
      if (p?.plate !== b.plate) {
        this.pending.set(b.id, { plate: b.plate, since: now, last: now });
        continue;
      }
      p.last = now;
      if (now - p.since < STEADY_MS) continue;
      const line = next.find((l) => l.id === b.id);
      if (line) {
        // Read better since: the line is corrected where it stands.
        if (line.plate !== b.plate) next = next.map((l) => (l === line ? { ...l, plate: b.plate! } : l));
      } else if (now - (this.said.get(b.plate) ?? -Infinity) > AGAIN_MS) {
        next = [...next, { id: b.id, class: b.class, plate: b.plate, at: now }];
      }
      this.said.set(b.plate, now);
    }
    if (next.length > this.max) next = next.slice(-this.max);
    if (next.some((l) => now - l.at > LINE_MS)) next = next.filter((l) => now - l.at <= LINE_MS);
    for (const [id, p] of this.pending) if (now - p.last > AGAIN_MS) this.pending.delete(id);
    for (const [plate, at] of this.said) if (now - at > AGAIN_MS) this.said.delete(plate);
    this.lines = next;
    return next;
  }
}
