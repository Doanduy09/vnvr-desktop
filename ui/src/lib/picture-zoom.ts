/**
 * How wide a picture is shown when enlarged, in CSS pixels. A stored picture
 * has only the pixels the camera saw: stretched over the window it turns to
 * blocks, so it grows to twice its size, and a tiny one (a far plate) a
 * little more, to be read at all.
 */
export function zoomWidth(natural: number): number {
  if (!(natural > 0)) return 0;
  return Math.round(Math.max(natural * 2, Math.min(natural * 4, 200)));
}
