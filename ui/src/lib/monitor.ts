// The second-screen window: a separate window that shows only the grid of a
// view (or of one recorder), or one camera. What it opens on travels in its
// address, so the shell and the browser open it the same way.
import type { StreamKind } from '../core/types.ts';
import { isBigTile, isLayout, pageCount, pageSize, pageSlots, reconcileSlots, slotPages, streamFor, tileCount, TEMPLATES, type ChannelKey, type Layout, type WallView } from './wall.ts';
import type { Device } from '../core/types.ts';

export type MonitorTarget =
  | { kind: 'wall'; view: string; unit: string | null; layout: Layout; page: number }
  | { kind: 'camera'; key: ChannelKey };

export function monitorQuery(target: MonitorTarget): string {
  const q = new URLSearchParams({ monitor: target.kind });
  if (target.kind === 'camera') q.set('key', target.key);
  else {
    q.set('view', target.view);
    if (target.unit !== null) q.set('unit', target.unit);
    q.set('layout', target.layout);
    q.set('page', String(target.page));
  }
  return q.toString();
}

/** The target in a window's address; null for the app's main window. */
export function parseMonitor(search: string): MonitorTarget | null {
  const q = new URLSearchParams(search);
  const kind = q.get('monitor');
  if (kind === 'camera') {
    const key = q.get('key');
    return key ? { kind, key } : null;
  }
  if (kind !== 'wall') return null;
  const layout = q.get('layout');
  const page = Number(q.get('page'));
  return { kind, view: q.get('view') ?? '', unit: q.get('unit'), layout: isLayout(layout) ? layout : '4', page: Number.isInteger(page) && page > 0 ? page : 0 };
}

export interface MonitorGrid {
  layout: Layout;
  cols: number;
  rows: number;
  /** Rows added below the template. */
  extra: number;
  pages: number;
  /** The page shown, within range. */
  page: number;
  slots: (ChannelKey | null)[];
}

/**
 * The tiles of one page. `unitKeys` is the recorder or group shown on its own
 * (null: the view's own wall, followed as it is edited in the main window).
 */
export function monitorGrid(view: WallView | undefined, unitKeys: ChannelKey[] | null, unitLayout: Layout, devices: readonly Device[], wanted: number): MonitorGrid {
  const layout = unitKeys ? unitLayout : (view?.layout ?? unitLayout);
  const extra = unitKeys ? 0 : (view?.extraRows ?? 0);
  const perPage = unitKeys ? tileCount(layout) : pageSize(layout, extra);
  const wall = unitKeys ? [] : reconcileSlots(view?.slots ?? [], devices);
  const pages = unitKeys ? pageCount(unitKeys.length, perPage) : slotPages(wall, perPage);
  const page = ((wanted % pages) + pages) % pages;
  const slots = unitKeys ? pageSlots(unitKeys, perPage, page) : Array.from({ length: perPage }, (_, i) => wall[page * perPage + i] ?? null);
  return { layout, cols: TEMPLATES[layout].cols, rows: TEMPLATES[layout].rows + extra, extra, pages, page, slots };
}

/** The stream of a grid tile, as on the main wall: a big tile plays the main stream. */
export const monitorStream = (layout: Layout, tile: number, unit: boolean): StreamKind => (!unit && isBigTile(layout, tile) ? 'main' : streamFor(layout));
