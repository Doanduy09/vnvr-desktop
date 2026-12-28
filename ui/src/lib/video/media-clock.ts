// When a picture of a live stream reached this computer, from its time inside
// the stream; core/internal/mediaclock does the same for what the AI looks at.
// Players and the AI count stream time from different starts and hold pictures
// back for different times, but "the picture that arrived at 10:15:02.340" is
// the same one for all of them, so boxes can be drawn on the very picture they
// were found on.

/** The least delayed picture of the last one to two windows sets the clock. */
const WINDOW_MS = 5000;

export class MediaClock {
  private cur = 0;
  private prev = 0;
  private since = -1;

  /** A picture of stream time `media` (seconds) came in at `now` (ms since 1970). */
  add(media: number, now: number): void {
    const zero = now - media * 1000;
    if (this.since < 0 || now < this.since || now - this.since > 2 * WINDOW_MS) {
      this.cur = this.prev = zero;
      this.since = now;
    } else if (now - this.since > WINDOW_MS) {
      this.prev = this.cur;
      this.cur = zero;
      this.since = now;
    } else this.cur = Math.min(this.cur, zero);
  }

  /** When the picture of stream time `media` came in; null: not known. */
  at(media: number): number | null {
    return this.since < 0 ? null : Math.min(this.cur, this.prev) + media * 1000;
  }
}
