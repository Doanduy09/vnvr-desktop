import { describe, expect, it } from 'vitest';
import { MediaClock } from './media-clock.ts';

describe('MediaClock', () => {
  it('names a picture by its arrival, whatever held up some of them', () => {
    const c = new MediaClock();
    expect(c.at(1)).toBeNull();
    for (let i = 0; i < 400; i++) c.add(100 + i * 0.04, 1_000_000 + i * 40 + (i % 4) * 30);
    expect(c.at(110)).toBeCloseTo(1_010_000);
  });
  it('follows a stream that comes later from now on', () => {
    const c = new MediaClock();
    for (let i = 0; i < 60; i++) c.add(i, 1_000_000 + i * 1000 + (i < 30 ? 0 : 700));
    expect(c.at(60)).toBeCloseTo(1_060_700);
  });
});
