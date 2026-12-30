import { describe, expect, it } from 'vitest';
import type { Flow } from '../../core/types.ts';
import { outsideHours, problems, startOf } from './graph.ts';
import { readShared, shareFile, shareText } from './share.ts';
import { templates } from './templates.ts';

const file = (change: (x: any) => void, f: Flow = templates()[0]!.make()) => {
  const x = JSON.parse(shareText(f));
  change(x);
  return JSON.stringify(x);
};

describe('sharing', () => {
  for (const t of templates()) it(`${t.id} comes back the same`, () => {
    const f = t.make(), back = readShared(shareText(f)) as Flow;
    expect(back.nodes.map((n) => n.type)).toEqual(f.nodes.map((n) => n.type));
    expect(back.edges.map((e) => e.port)).toEqual(f.edges.map((e) => e.port));
    expect(back.id).toBe('');
    expect(back.on).toBe(false);
    expect(back.nodes.some((n) => f.nodes.some((m) => m.id === n.id))).toBe(false);
    expect(JSON.parse(shareText(back)).nodes.map((n: any) => n.cfg)).toEqual(JSON.parse(shareText(f)).nodes.map((n: any) => n.cfg));
  });
  it('neither writes nor reads what belongs to a computer', () => {
    const mine = { cams: [{ device: 'secret', channel: 1 }], zone: 'secret', people: ['secret'], group: 'secret', service: 'secret', identity: 'secret', chats: ['secret'], alarm: 'zchat' as const, url: 'https://secret.example', cam: { device: 'secret', channel: 1 } };
    const f = templates()[0]!.make();
    f.id = 'secret';
    for (const n of f.nodes) Object.assign(n.cfg, mine);
    expect(shareText(f)).not.toContain('secret');
    const back = readShared(file((x) => x.nodes.forEach((n: any) => Object.assign(n.cfg, mine)))) as Flow;
    expect(JSON.stringify(back)).not.toContain('secret');
    expect(startOf(back).cfg.alarm).toBeUndefined();
    expect(problems(back).map((p) => p.code)).toContain('no_camera');
  });
  it('keeps blocks that are off', () => {
    const f = templates()[2]!.make();
    f.nodes[2]!.off = true;
    expect((readShared(shareText(f)) as Flow).nodes[2]!.off).toBe(true);
  });
  it('keeps waiting, not repeating, time limits and tries', () => {
    const f = templates().find((x) => x.id === 'fall')!.make();
    const ask = f.nodes.find((n) => n.type === 'ask')!;
    Object.assign(ask.cfg, { limit: 20, retry: 1 });
    const back = readShared(shareText(f)) as Flow;
    expect(back.nodes.find((n) => n.type === 'once')!.cfg.gap).toBe(600);
    expect(back.nodes.find((n) => n.type === 'ask')!.cfg).toMatchObject({ limit: 20, retry: 1 });
    expect(readShared(file((x) => (x.nodes.find((n: any) => n.type === 'once').cfg.gap = 'soon'), f))).toBe('broken');
  });
  it('keeps the kind of an API call, never what may hold a key', () => {
    const f = templates()[2]!.make();
    Object.assign(f.nodes[3]!, { type: 'http', cfg: { method: 'PUT', url: 'https://secret/', query: [{ name: 'secret', value: 'secret' }], headers: [{ name: 'X', value: 'secret' }], auth: 'basic', user: 'secret', secret: 'secret', body: 'json', raw: '"secret"', pick: 'a.b' } });
    f.edges = f.edges.filter((e) => e.from !== f.nodes[3]!.id);
    expect(shareText(f)).not.toContain('secret');
    expect((readShared(shareText(f)) as Flow).nodes[3]!.cfg).toEqual({ method: 'PUT', body: 'json', pick: 'a.b' });
  });
  it('reads it from between other words', () => {
    expect(typeof readShared('Try mine:\n```json\n' + shareText(templates()[5]!.make()) + '```\n')).toBe('object');
  });
  it('says what is wrong', () => {
    expect(readShared('hello')).toBe('none');
    expect(readShared('{"nodes":[],"connections":{}}')).toBe('none');
    expect(readShared(file((x) => (x.version = 2)))).toBe('newer');
    expect(readShared(file((x) => (x.nodes[1].type = 'constructor')))).toBe('newer');
    expect(readShared(file((x) => (x.nodes[1].cfg.hold = -1)))).toBe('broken');
    expect(readShared(file((x) => (x.nodes[1].type = 'start')))).toBe('broken');
    expect(readShared(file((x) => (x.edges[0].to = 'nowhere')))).toBe('broken');
    expect(readShared(file((x) => x.edges.push({ from: x.edges[1].to, port: 'known', to: x.edges[0].to })))).toBe('broken');
  });
  it('names the file', () => {
    expect(shareFile('Có người bị ngã / nhà')).toBe('Có-người-bị-ngã-nhà.json');
    expect(shareFile('//')).toBe('scenario.json');
  });
});

it('knows when it is outside the hours', () => {
  const at = (h: number, m = 0) => new Date(2026, 0, 1, h, m), day = { from: '08:00', to: '17:30' }, night = { from: '22:00', to: '06:00' };
  expect([at(7, 59), at(8), at(17, 29), at(17, 30)].map((x) => outsideHours(day, x))).toEqual([true, false, false, true]);
  expect([at(21, 59), at(22), at(5), at(6)].map((x) => outsideHours(night, x))).toEqual([true, false, false, true]);
  expect(outsideHours(startOf(templates()[4]!.make()).cfg, at(3))).toBe(false);
});
