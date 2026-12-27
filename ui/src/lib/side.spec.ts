import { describe, expect, it } from 'vitest';
import { clampSide, SIDE_DEFAULT, SIDE_MAX, SIDE_MIN } from './side.svelte.ts';

describe('side column width', () => {
  it('stays within what keeps names readable and the video usable', () => {
    expect(clampSide(100)).toBe(SIDE_MIN);
    expect(clampSide(2000)).toBe(SIDE_MAX);
    expect(clampSide(300.4)).toBe(300);
    expect(clampSide(Number('wide'))).toBe(SIDE_DEFAULT);
  });
});
