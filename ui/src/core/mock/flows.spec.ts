import { describe, expect, it } from 'vitest';
import { CoreClient } from '../client.ts';
import { MockCore } from './index.ts';

describe('mock scenarios', () => {
  it('asks before one that sends is turned on', async () => {
    const m = new MockCore({ aiDemo: true }), c = new CoreClient(m);
    const f = (await c.flows()).flows.find((x) => !x.on && x.sends.length)!;
    await expect(c.turnFlow(f.id, true)).rejects.toThrow('Confirm');
    const s = await c.turnFlow(f.id, true, true);
    expect(s.on).toBe(true);
    expect(s.needs.length).toBeGreaterThan(0);
    m.dispose();
  });
});
