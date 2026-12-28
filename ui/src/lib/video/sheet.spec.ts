import { describe, expect, it } from 'vitest';
import { hole, sheetPath } from './sheet.ts';

const box = (left: number, top: number, right: number, bottom: number) => ({ left, top, right, bottom });

describe('the page background around our own pictures', () => {
  it('is the whole window without a picture', () => {
    expect(sheetPath(800, 600, [])).toBe('path(evenodd, "M0 0H800V600H0Z")');
  });

  it('cuts out a square tile', () => {
    expect(hole(box(10, 20, 110, 80), box(10, 20, 110, 80), 0)).toBe('M10 20H110V80H10V20Z');
  });

  it('keeps the round corners covered', () => {
    expect(hole(box(0, 0, 100, 50), box(0, 0, 100, 50), 8)).toBe('M8 0H92A8 8 0 0 1 100 8V42A8 8 0 0 1 92 50H8A8 8 0 0 1 0 42V8A8 8 0 0 1 8 0Z');
  });

  it('is square where the wall cuts the tile off', () => {
    // The upper half is scrolled out of sight.
    expect(hole(box(0, 25, 100, 50), box(0, 0, 100, 50), 8)).toBe('M0 25H100V42A8 8 0 0 1 92 50H8A8 8 0 0 1 0 42V25Z');
  });
});
