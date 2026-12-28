import { describe, expect, it } from 'vitest';
import { TileClicks } from './tile-clicks.ts';
import { app } from './app.svelte.ts';

describe('clicks on the Live grid', () => {
  it('shows the information until it is switched off', () => {
    expect(app.tileInfo).toBe(true);
  });

  it('with Info on, only a double click enlarges', () => {
    const c = new TileClicks();
    expect(c.click(true, false, 0)).toBe(false);
    expect(c.click(true, false, 200)).toBe(false);
    expect(c.double(200)).toBe(true);
  });

  it('with Info off, one click enlarges and a double click does not undo it', () => {
    const c = new TileClicks();
    expect(c.click(false, false, 1000)).toBe(true);
    expect(c.click(false, true, 1200)).toBe(false);
    expect(c.double(1200)).toBe(false);
  });

  it('with Info off, a later double click goes back to the grid', () => {
    const c = new TileClicks();
    c.click(false, false, 1000);
    c.click(false, true, 5000);
    expect(c.double(5200)).toBe(true);
  });
});
