// Shapes for the page's background while the app's own player shows through it
// (native.svelte.ts): the whole window, less the pictures.

export interface Box {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

/** What of a tile is in sight, as an SVG path. A corner is round where the tile's own corner is in sight. */
export function hole(seen: Box, tile: Box, radius: number): string {
  const { left: l, top: t, right: r, bottom: b } = seen;
  const max = Math.min(radius, (r - l) / 2, (b - t) / 2);
  const at = (x: boolean, y: boolean): number => (x && y ? Math.max(0, max) : 0);
  const [cl, ct, cr, cb] = [l <= tile.left, t <= tile.top, r >= tile.right, b >= tile.bottom];
  const [tl, tr, br, bl] = [at(cl, ct), at(cr, ct), at(cr, cb), at(cl, cb)];
  const arc = (n: number, x: number, y: number): string => (n ? `A${n} ${n} 0 0 1 ${x} ${y}` : '');
  return `M${l + tl} ${t}H${r - tr}${arc(tr, r, t + tr)}V${b - br}${arc(br, r - br, b)}H${l + bl}${arc(bl, l, b - bl)}V${t + tl}${arc(tl, l + tl, t)}Z`;
}

export function sheetPath(width: number, height: number, holes: readonly string[]): string {
  return `path(evenodd, "M0 0H${width}V${height}H0Z${holes.join('')}")`;
}
