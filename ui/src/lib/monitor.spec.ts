import { describe, expect, it } from 'vitest';
import { monitorGrid, monitorQuery, monitorStream, parseMonitor, type MonitorTarget } from './monitor.ts';
import type { Device } from '../core/types.ts';
import type { WallView } from './wall.ts';

const device = (id: string, n: number) => ({ id, name: id, channels: Array.from({ length: n }, (_, index) => ({ index })) }) as unknown as Device;

describe('second-screen window', () => {
  it('keeps its target in the address', () => {
    const targets: MonitorTarget[] = [
      { kind: 'camera', key: 'a b&c:2' },
      { kind: 'wall', view: 'v1', unit: null, layout: '9', page: 2 },
      { kind: 'wall', view: 'v1', unit: 'g:yard', layout: '1+5', page: 0 },
    ];
    for (const t of targets) expect(parseMonitor(`?${monitorQuery(t)}`)).toEqual(t);
  });

  it('is not one for the main window or a broken address', () => {
    expect(parseMonitor('')).toBeNull();
    expect(parseMonitor('?empty')).toBeNull();
    expect(parseMonitor('?monitor=camera')).toBeNull();
    expect(parseMonitor('?monitor=wall&layout=nope&page=-3')).toEqual({ kind: 'wall', view: '', unit: null, layout: '4', page: 0 });
  });

  const view: WallView = { id: 'v1', name: 'View 1', layout: '4', slots: ['a:0', null, 'gone:0', 'a:1', 'a:2'], extraRows: 0 };

  it('shows the view as saved, without cameras that no longer exist', () => {
    const g = monitorGrid(view, null, '9', [device('a', 3)], 0);
    expect(g).toMatchObject({ layout: '4', pages: 2, page: 0 });
    expect(g.slots).toEqual(['a:0', null, null, 'a:1']);
    // A page past the end wraps, as Auto-tour does.
    expect(monitorGrid(view, null, '4', [device('a', 3)], 2).page).toBe(0);
    expect(monitorGrid(view, null, '4', [device('a', 3)], 1).slots).toEqual(['a:2', null, null, null]);
  });

  it('shows one recorder on the grid chosen for it', () => {
    const g = monitorGrid(view, ['b:0', 'b:1', 'b:2'], '4', [device('b', 3)], 0);
    expect(g).toMatchObject({ layout: '4', pages: 1, cols: 2, rows: 2 });
    expect(g.slots).toEqual(['b:0', 'b:1', 'b:2', null]);
  });

  it('plays the main stream on a big tile', () => {
    expect(monitorStream('1+5', 0, false)).toBe('main');
    expect(monitorStream('1+5', 1, false)).toBe('sub');
    expect(monitorStream('1', 0, false)).toBe('main');
  });
});
