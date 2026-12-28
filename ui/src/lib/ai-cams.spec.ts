import { expect, it } from 'vitest';
import type { AIStatus } from '../core/index.ts';
import { aiOn } from './ai-cams.svelte.ts';

const status = { channels: [
  { deviceId: 'a', channel: 1, enabled: true, running: true },
  { deviceId: 'a', channel: 2, enabled: false, running: false },
  { deviceId: 'b', channel: 1, enabled: true, running: false, error: 'No video from the camera' },
] } as unknown as AIStatus;

it('finds a camera only while AI is on for it', () => {
  expect(aiOn(status, 'a', 1)?.running).toBe(true);
  expect(aiOn(status, 'a', 2)).toBeUndefined();
  expect(aiOn(status, 'b', 1)?.running).toBe(false);
  expect(aiOn(status, 'c', 1)).toBeUndefined();
  expect(aiOn(null, 'a', 1)).toBeUndefined();
});
