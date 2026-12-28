import { describe, expect, it } from 'vitest';
import type { AITrackBox } from '../core/index.ts';
import { LINE_MS, PlateFeed } from './plate-feed.ts';

const car = (id: number, plate?: string): AITrackBox => ({ id, class: 'car', box: [0, 0, 1, 1], ...(plate ? { plate } : {}) });
const plates = (f: PlateFeed, now: number, ...boxes: AITrackBox[]) => f.see(boxes, now).map((l) => l.plate);

describe('PlateFeed', () => {
  it('waits until a plate reads the same for a moment', () => {
    const f = new PlateFeed(5);
    expect(plates(f, 0, car(1, '51A1'))).toEqual([]);
    expect(plates(f, 300, car(1, '51A12345'))).toEqual([]);
    expect(plates(f, 600, car(1, '51A12345'))).toEqual([]);
    expect(plates(f, 750, car(1, '51A12345'))).toEqual(['51A12345']);
  });
  it('corrects a line in place, and shows a vehicle once', () => {
    const f = new PlateFeed(5);
    f.see([car(1, '51A12345')], 0);
    f.see([car(1, '51A12345')], 500);
    f.see([car(1, '51A12346')], 600);
    expect(plates(f, 1100, car(1, '51A12346'))).toEqual(['51A12346']);
    // The same plate on a new track.
    f.see([car(2, '51A12346')], 1200);
    expect(plates(f, 1700, car(2, '51A12346'))).toEqual(['51A12346']);
  });
  it('keeps the newest and lets old lines go', () => {
    const f = new PlateFeed(2);
    const three = [car(1, 'A1'), car(2, 'B2'), car(3, 'C3')];
    f.see(three, 0);
    expect(plates(f, 500, ...three)).toEqual(['B2', 'C3']);
    expect(plates(f, 500 + LINE_MS)).toEqual(['B2', 'C3']);
    expect(plates(f, 501 + LINE_MS)).toEqual([]);
  });
  it('returns the same array while nothing changed', () => {
    const f = new PlateFeed(5);
    f.see([car(1, 'A1')], 0);
    const a = f.see([car(1, 'A1')], 500);
    expect(f.see([car(1, 'A1')], 600)).toBe(a);
  });
});
