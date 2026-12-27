// How wide the camera list on the left of Live and Playback is: one width for
// both, dragged by its edge and remembered.
export const SIDE_DEFAULT = 264;
export const SIDE_MIN = 220;
export const SIDE_MAX = 520;
const KEY = 'vnvr.side.width';

export const clampSide = (width: number): number =>
  Number.isFinite(width) ? Math.round(Math.min(SIDE_MAX, Math.max(SIDE_MIN, width))) : SIDE_DEFAULT;

function stored(): number {
  try {
    const v = localStorage.getItem(KEY);
    return v === null ? SIDE_DEFAULT : clampSide(Number(v));
  } catch {
    return SIDE_DEFAULT;
  }
}

export const side = $state({ width: stored() });

export function setSideWidth(width: number): void {
  side.width = clampSide(width);
  try {
    localStorage.setItem(KEY, String(side.width));
  } catch { /* kept until VNVR closes */ }
}
