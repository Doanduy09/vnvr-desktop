import { describe, expect, it } from 'vitest';
import { batchable, batchParams, foundKey, runBatch, type BatchState, type Shared } from './device-batch.ts';
import type { Found } from '../core/types.ts';

const found = (host: string, more: Partial<Found> = {}): Found => ({ host, port: 80, vendor: 'hikvision', via: 'sadp', interface: 'en0', ...more }) as Found;
const shared: Shared = { username: 'admin', password: 'secret', groupId: '', pattern: 'Cam {nn}', startNumber: 3 };

describe('adding several at once', () => {
  it('sends the one login and numbers the names', () => {
    expect(batchParams(found('10.0.0.2'), shared, 1)).toMatchObject({ host: '10.0.0.2', username: 'admin', password: 'secret', name: 'Cam 04', vendor: 'hikvision', source: 'scan' });
    expect(batchParams(found('10.0.0.2', { model: 'DS-1' }), { ...shared, pattern: '' }, 0)?.name).toBe('DS-1');
  });

  it('leaves out what needs more than a login', () => {
    expect(batchable(found('10.0.0.2'))).toBe(true);
    expect(batchable(found('10.0.0.3', { activated: false }))).toBe(false);
    expect(batchable(found('10.0.0.4', { vendor: 'rtsp' }))).toBe(false);
  });

  it('goes on after a failure and says what happened to each', async () => {
    const list = [found('10.0.0.2'), found('10.0.0.3'), found('10.0.0.4')];
    const states = new Map<string, BatchState['state']>();
    const done = await runBatch(list, shared, async (p) => {
      if (p.host === '10.0.0.3') throw new Error('refused');
    }, (k, s) => states.set(k, s.state));
    expect(done).toEqual({ added: 2, failed: 1 });
    expect(list.map((f) => states.get(foundKey(f)))).toEqual(['added', 'failed', 'added']);
  });

  it('stops when told to', async () => {
    let sent = 0;
    await runBatch([found('10.0.0.2'), found('10.0.0.3')], shared, async () => void sent++, () => {}, () => sent > 0);
    expect(sent).toBe(1);
  });
});
