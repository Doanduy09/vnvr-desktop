import { beforeEach, describe, expect, it } from 'vitest';
import type { AIChannelConfig, Flow, FlowNeed } from '../../core/types.ts';
import { defaultsOf, noData, shown, stored, story, thingsOf, type FlowData } from './blocks.ts';
import { flows } from './flows.svelte.ts';
import { closeBranches, connect, insertInto, isFirst, newId, nodeOf, portsOf, problems, ranEdges, removeNode, sendsOf, startOf, tidy, widthOf } from './graph.ts';
import { patchFor } from './needs.ts';
import { blankFlow, templates } from './templates.ts';

const h = () => 64;
const errors = (f: Flow) => problems(f).filter((p) => !p.warning).map((p) => `${p.code}${p.field ? `:${p.field}` : ''}`);
const byType = (f: Flow, type: string) => f.nodes.find((n) => n.type === type)!;

describe('samples', () => {
  for (const x of templates()) it(`${x.id} is complete once a camera and a service are chosen`, () => {
    const f = x.make();
    startOf(f).cfg.cams = [{ device: 'a', channel: 1 }];
    for (const n of f.nodes) if (n.type === 'ask') n.cfg.service = 's1';
    expect(problems(f)).toEqual([]);
    expect(story(f, noData()).length).toBeGreaterThan(0);
  });
  it('are new each time', () => {
    const [a, b] = [templates()[0]!.make(), templates()[0]!.make()];
    expect(a.nodes.some((n) => b.nodes.some((m) => m.id === n.id))).toBe(false);
  });
  it('tidies without blocks over each other', () => {
    for (const x of templates()) {
      const f = x.make();
      tidy(f, h);
      for (const a of f.nodes) for (const b of f.nodes) if (a !== b && a.y < b.y + 64 && b.y < a.y + 64)
        expect(Math.abs(a.x - b.x), `${x.id} ${a.type}/${b.type}`).toBeGreaterThanOrEqual((widthOf(a) + widthOf(b)) / 2);
    }
  });
});

describe('drawing', () => {
  it('says what is missing', () => {
    expect(errors(blankFlow())).toEqual(['no_camera', 'no_event', 'no_action']);
  });
  it('refuses loops and repeated wires', () => {
    const f = templates()[2]!.make(), see = byType(f, 'see'), snap = byType(f, 'snap');
    expect(connect(f, snap.id, 'out', see.id)).toBe('loop');
    expect(connect(f, see.id, 'yes', snap.id)).toBe('same');
  });
  it('puts a block into a wire and takes it out again', () => {
    const f = templates()[5]!.make(), before = f.edges.length;
    const e = f.edges.find((x) => x.from === byType(f, 'see').id)!, to = e.to;
    const n = { id: newId(), type: 'snap' as const, x: 0, y: 0, cfg: {} };
    f.nodes.push(n);
    insertInto(f, e.id, n);
    expect(f.edges.some((x) => x.from === n.id && x.to === to)).toBe(true);
    removeNode(f, n.id);
    expect(f.edges).toHaveLength(before);
    expect(errors(f)).toEqual(['no_camera']);
  });
  it('a detection asks yes or no only further down', () => {
    const f = templates()[0]!.make(), see = byType(f, 'see');
    expect(isFirst(f, see.id)).toBe(true);
    expect(portsOf(f, see)).toEqual(['yes']);
    f.edges = f.edges.filter((e) => e.to !== see.id);
    expect(portsOf(f, see)).toEqual(['yes', 'no']);
  });
  it('ends the open ways', () => {
    const f = templates()[0]!.make();
    const end = f.nodes.find((n) => n.type === 'end')!;
    removeNode(f, end.id);
    expect(problems(f).some((p) => p.code === 'open_branch')).toBe(true);
    closeBranches(f);
    expect(problems(f).some((p) => p.code === 'open_branch')).toBe(false);
  });
  it('shows only the wires a run took', () => {
    const f = templates()[3]!.make(), [plate, list, end] = [byType(f, 'plate'), byType(f, 'list'), byType(f, 'end')];
    const ran = ranEdges(f, [{ node: plate.id, port: 'yes', ms: 0 }, { node: list.id, port: 'yes', ms: 1 }, { node: end.id, ms: 2 }]);
    expect(ran.size).toBe(3);
  });
  it('knows what leaves the computer', () => {
    expect(sendsOf(templates()[0]!.make()).map((n) => n.type).sort()).toEqual(['ask', 'zalo']);
    expect(sendsOf(templates()[5]!.make())).toEqual([]);
  });
});

describe('words', () => {
  it('keeps the tokens through the shown text', () => {
    const s = 'x {camera} {time} {person} {plate} {answer}';
    expect(shown(s)).not.toBe(s);
    expect(stored(shown(s))).toBe(s);
  });
});

const det = (id: string, classes: string[]) => ({ id, kind: 'pack', name: id, classes }) as FlowData['detectors'][number];
const data = (): FlowData => ({ ...noData(), active: 'main', detectors: [det('main', ['person', 'car', 'motorcycle']), det('pets', ['cat', 'dog'])] });
const cam = { device: 'a', channel: 1 };
const need = (what: FlowNeed['what'], cls?: string): FlowNeed => ({ cam, node: 'n', what, class: cls });

describe('setting up a camera', () => {
  const cfg = (p: Partial<AIChannelConfig>) => ({ kinds: [], zones: [], models: [], ...p }) as unknown as AIChannelConfig;
  it('offers vehicles as one thing', () => {
    expect(thingsOf(data()).map((x) => x.cls)).toEqual(['person', 'vehicle', 'cat', 'dog']);
  });
  it('adds a model beside the default one', () => {
    const p = patchFor(cfg({}), [need('ai'), need('model', 'dog')], data())!;
    expect(p.enabled).toBe(true);
    expect(p.models!.map((m) => m.id)).toEqual(['main', 'pets']);
  });
  it('turns a kind back on and leaves the others', () => {
    const p = patchFor(cfg({ kinds: ['person'] }), [need('kind', 'vehicle')], data())!;
    expect(p.kinds!.length === 0 || (p.kinds!.includes('person') && p.kinds!.some((k) => k === 'car'))).toBe(true);
    expect(p.models ?? []).toEqual([]);
  });
  it('gives up when the camera is full', () => {
    const models = ['m1', 'm2', 'm3', 'm4'].map((id) => ({ id, zones: [] }));
    expect(patchFor(cfg({ models }), [need('model', 'dog')], data())).toBeNull();
  });
});

describe('editor', () => {
  beforeEach(() => {
    flows.data = data();
    flows.open(templates()[5]!.make(), true);
  });
  it('undoes and redoes', () => {
    const n = flows.flow!.nodes.length;
    flows.add('snap', {}, { edge: flows.flow!.edges[1]!.id });
    expect(flows.flow!.nodes).toHaveLength(n + 1);
    flows.undo();
    expect(flows.flow!.nodes).toHaveLength(n);
    flows.redo();
    expect(flows.flow!.nodes).toHaveLength(n + 1);
  });
  it('makes typing one step', () => {
    const say = byType(flows.flow!, 'speak');
    flows.select(say.id);
    for (const x of ['a', 'ab', 'abc']) flows.set({ text: x }, 'text');
    expect(flows.past).toHaveLength(1);
    flows.stopTyping();
    flows.set({ text: 'abcd' }, 'text');
    expect(flows.past).toHaveLength(2);
    expect(nodeOf(flows.flow!, say.id)!.cfg.text).toBe('abcd');
  });
  it('is new until saved, then clean', () => {
    expect(flows.dirty).toBe(true);
    flows.settled({ ...flows.flow!, id: 'f1', problems: [], needs: [], sends: [] });
    expect(flows.dirty).toBe(false);
    flows.flow!.name = 'Other';
    expect(flows.dirty).toBe(true);
  });
  it('fills in the only camera and a service', () => {
    flows.data = { ...data(), services: [{ id: 's9', kind: 'gemini' } as FlowData['services'][number]] };
    const f = flows.fill(templates()[4]!.make());
    expect(byType(f, 'ask').cfg.service).toBe('s9');
    expect(defaultsOf('ask').service).toBe('');
  });
});
