import { describe, expect, it } from 'vitest';
import { INSP, PAL, paneWidth, roomFor } from './panes.svelte.ts';

describe('columns beside the drawing', () => {
  it('keeps the dragged width while there is room', () => {
    expect(paneWidth('pal', 300, 1400, 332)).toBe(300);
    expect(paneWidth('insp', 5000, 2000, 236)).toBe(INSP.max);
    expect(paneWidth('pal', 10, 1400, 332)).toBe(PAL.min);
  });
  it('leaves the drawing its room in a smaller window', () => {
    expect(roomFor('insp', 1000, 200)).toBe(480);
    expect(paneWidth('insp', 700, 1000, 200)).toBe(480);
    expect(paneWidth('insp', 700, 500, 200)).toBe(INSP.min);
  });
});
