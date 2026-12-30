// How wide the columns beside the drawing are, once dragged; until then the
// style sheet decides by the window's width.
const KEY = 'vnvr.flows.panes';
export const PAL = { min: 180, max: 480 };
export const INSP = { min: 280, max: 720 };
/** The drawing keeps at least this much. */
const DRAWING = 320;

type Widths = { pal?: number; insp?: number };
function stored(): Widths {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) ?? '{}') as Widths;
    const num = (x: unknown) => (typeof x === 'number' && Number.isFinite(x) ? x : undefined);
    return { pal: num(v?.pal), insp: num(v?.insp) };
  } catch {
    return {};
  }
}

export const panes = $state<Widths>(stored());

export function setPane(which: 'pal' | 'insp', width: number | undefined): void {
  panes[which] = width === undefined ? undefined : Math.round(width);
  try {
    localStorage.setItem(KEY, JSON.stringify(panes));
  } catch { /* kept until VNVR closes */ }
}

/** The most a column may take of a row `all` wide beside the other column. */
export const roomFor = (which: 'pal' | 'insp', all: number, other: number): number => {
  const l = which === 'pal' ? PAL : INSP;
  return Math.max(l.min, Math.min(l.max, all - other - DRAWING));
};
/** The width to show: what was dragged, or less in a smaller window. */
export const paneWidth = (which: 'pal' | 'insp', width: number, all: number, other: number): number =>
  Math.min(roomFor(which, all, other), Math.max((which === 'pal' ? PAL : INSP).min, width));
