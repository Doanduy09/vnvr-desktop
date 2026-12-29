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
  it('runs by hand, telling each block, and stops', async () => {
    const m = new MockCore({ aiDemo: true }), c = new CoreClient(m);
    const f = (await c.flows()).flows.find((x) => x.sends.length)!;
    await expect(c.runFlow(f, '', undefined, '', false)).rejects.toThrow('Confirm');
    const said: string[] = [];
    const end = new Promise<boolean>((ok) => c.onFlowProgress((p) => (p.end ? ok(!!p.done) : said.push(p.step ? 'end' : 'begin'))));
    await c.runFlow(f, '', undefined, '', true);
    expect(await end).toBe(true);
    expect(said.slice(0, 2)).toEqual(['begin', 'end']);
    expect((await c.flowRuns(f.id))[0]!.test).toBe(true);
    m.dispose();
  });
});
