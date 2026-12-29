import { afterEach, describe, expect, it } from 'vitest';
import { MAX_ZOOM, PictureZoom, panBy, zoomAt, zoomable } from './zoom.svelte.ts';

const whole = { s: 1, x: 0, y: 0 };

describe('picture zoom', () => {
  it('keeps the point under the pointer in place', () => {
    const v = zoomAt(zoomAt(whole, 2, 0.5, 0.5), 4, 0.25, 0.75);
    const before = zoomAt(whole, 2, 0.5, 0.5);
    expect(v.x + 0.25 / v.s).toBeCloseTo(before.x + 0.25 / before.s);
    expect(v.y + 0.75 / v.s).toBeCloseTo(before.y + 0.75 / before.s);
  });
  it('never shows anything outside the picture', () => {
    const v = panBy(zoomAt(whole, 2, 0.5, 0.5), 5, -5);
    expect(v).toEqual({ s: 2, x: 0, y: 0.5 });
    expect(panBy(whole, 1, 1)).toEqual(whole);
  });
  it('stops at both ends', () => {
    expect(zoomAt(whole, 99, 0, 0).s).toBe(MAX_ZOOM);
    expect(zoomAt(zoomAt(whole, 3, 1, 1), 0.2, 0, 0)).toEqual(whole);
  });
});

let stop = () => {};
afterEach(() => stop());

function tile(free: boolean) {
  const node = document.createElement('div');
  node.getBoundingClientRect = () => ({ left: 0, top: 0, width: 400, height: 200 }) as DOMRect;
  document.body.append(node);
  const zoom = new PictureZoom();
  const action = zoomable(node, { zoom, free });
  stop = () => (action.destroy(), node.remove());
  const wheel = (init: WheelEventInit) => {
    const e = new WheelEvent('wheel', { deltaY: -100, clientX: 200, clientY: 100, bubbles: true, cancelable: true, ...init });
    node.dispatchEvent(e);
    return e.defaultPrevented;
  };
  return { zoom, wheel };
}

it('leaves the wheel to the page unless Ctrl or Cmd is held', () => {
  for (const free of [true, false]) {
    const { zoom, wheel } = tile(free);
    expect(wheel({})).toBe(false);
    expect(zoom.view.s).toBe(1);
    expect(wheel({ ctrlKey: true })).toBe(true);
    const s = zoom.view.s;
    expect(s).toBeGreaterThan(1);
    // Zoomed in, the wheel alone still scrolls.
    expect(wheel({})).toBe(false);
    expect(zoom.view.s).toBe(s);
    expect(wheel({ metaKey: true, deltaY: 100 })).toBe(true);
    expect(zoom.view.s).toBeLessThan(s);
    stop();
  }
});
