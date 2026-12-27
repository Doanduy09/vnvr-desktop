import { describe, expect, it } from 'vitest';
import { addReport, reportOf } from './reports.ts';

describe('reports of the videos on screen', () => {
  it('gives the recording where one is replayed, else the live video', () => {
    expect(reportOf('d:1')).toBeNull();
    const offLive = addReport('d:1', false, () => 'live');
    const offPlayback = addReport('d:1', true, () => 'recording');
    expect(reportOf('d:1')).toBe('recording');
    offPlayback();
    expect(reportOf('d:1')).toBe('live');
    offLive();
    expect(reportOf('d:1')).toBeNull();
  });
});
