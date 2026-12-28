// What a click on a camera of the Live grid does. With Info on, a click
// selects and a double click enlarges. With Info off, one click enlarges; the
// second click of a double click must then not take it back to the grid.

const DOUBLE_MS = 600;

export class TileClicks {
  private enlargedAt = -Infinity;

  /** Whether this click enlarges the camera. */
  click(info: boolean, maximized: boolean, now: number): boolean {
    if (info || maximized) return false;
    this.enlargedAt = now;
    return true;
  }

  /** Whether this double click switches between the grid and one camera. */
  double(now: number): boolean {
    return now - this.enlargedAt > DOUBLE_MS;
  }
}
