// @vitest-environment jsdom
import { afterEach, expect, it } from 'vitest';
import { PictureZoom, zoomable } from './zoom.svelte.ts';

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
