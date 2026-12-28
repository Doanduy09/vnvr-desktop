import { describe, expect, it } from 'vitest';
import type { AITrackBox } from '../core/index.ts';
import { boxesAt, push, type Sample } from './box-delay.ts';

const car = (x: number, id = 1, plate?: string): AITrackBox => ({ id, class: 'car', box: [x, 0, x + 0.1, 0.1], ...(plate ? { plate } : {}) });
const seen = (...list: Array<[number, ...AITrackBox[]]>): Sample[] => {
  const out: Sample[] = [];
  for (const [at, ...boxes] of list) push(out, { at, boxes });
  return out;
};
const left = (samples: Sample[], time: number) => boxesAt(samples, time).map((b) => Number(b.box[0].toFixed(3)));

describe('boxesAt', () => {
  const two = seen([1000, car(0.1)], [1200, car(0.3)]);

  it('shows nothing before the picture reaches the first frame', () => {
    expect(left(two, 900)).toEqual([]);
  });
  it('is exact on an analysed picture and even in between', () => {
    expect(left(two, 1000)).toEqual([0.1]);
    expect(left(two, 1050)).toEqual([0.15]);
    expect(left(two, 1100)).toEqual([0.2]);
  });
  it('goes on for a moment when the AI is late, then lets go', () => {
    expect(left(two, 1300)).toEqual([0.4]);
    expect(left(two, 1500)).toEqual([0.6]);
    expect(left(two, 1650)).toEqual([0.6]);
    expect(left(two, 1800)).toEqual([]);
  });
  it('follows an object missed once, without a flicker', () => {
    const s = seen([1000, car(0.1)], [1200], [1400, car(0.5)]);
    expect(left(s, 1100)).toEqual([0.2]);
    expect(left(s, 1300)).toEqual([0.4]);
  });
  it('drops an object that is gone from the next analysed picture on', () => {
    const s = seen([1000, car(0.1), car(0.5, 2)], [1200, car(0.3)], [1400, car(0.5)]);
    expect(left(s, 1100)).toEqual([0.2]);
    expect(left(s, 1300)).toEqual([0.4]);
  });
  it('shows a plate as soon as the next picture has it', () => {
    const s = seen([1000, car(0.1)], [1200, car(0.3, 1, '72A43268')]);
    expect(boxesAt(s, 1100)[0]!.plate).toBe('72A43268');
  });
  it('sorts a sample that comes out of order', () => {
    expect(left(seen([1200, car(0.3)], [1000, car(0.1)]), 1100)).toEqual([0.2]);
  });
});
