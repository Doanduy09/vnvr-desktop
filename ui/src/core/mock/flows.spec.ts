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
    const run = (await c.flowRuns(f.id))[0]!;
    expect(run.test).toBe(true);
    // What each block knew, from the one before it.
    expect(run.steps[0]!.from).toBeUndefined();
    expect(run.steps[1]!.from).toBe(run.steps[0]!.node);
    expect(run.steps.every((s) => s.data?.camera && s.data.time)).toBe(true);
    m.dispose();
  });
});

it('sends words out once there is an online voice', async () => {
  const m = new MockCore({ aiDemo: true }), c = new CoreClient(m);
  const f = structuredClone((await c.flows()).flows[0]!);
  f.id = '';
  f.nodes = f.nodes.filter((n) => n.type === 'start');
  f.nodes.push({ id: 'k', type: 'speak', x: 0, y: 0, cfg: { text: 'x', where: 'computer' } });
  f.edges = [];
  f.on = false;
  expect((await c.saveFlow(f)).sends).toEqual([]);
  await expect(c.setSpeechKey('azure', 'k', 'eastasia')).rejects.toThrow('Confirm');
  expect((await c.setSpeechKey('azure', 'k', 'eastasia', true)).used).toContain('HoaiMy');
  expect((await c.saveFlow(f)).sends).toEqual(['speak']);
  expect(await c.speakTest('x', 50, 'google:vi-VN-X')).toBe('nokey');
  m.dispose();
});
