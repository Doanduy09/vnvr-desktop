import { expect, it } from 'vitest';
import { zoomWidth } from './picture-zoom.ts';

it('enlarges a picture by its own size, not the window\'s', () => {
  expect([42, 80, 124, 640, 1280].map(zoomWidth)).toEqual([168, 200, 248, 1280, 2560]);
  expect(zoomWidth(0)).toBe(0);
});
