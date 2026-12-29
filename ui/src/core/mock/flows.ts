// Scenarios of the mock core (docs/reference/scenarios.md): kept in memory,
// with the checks and answers of the core.

import { build, isFirst, mainPort, nodeOf, portsOf, problems, sendsOf, startOf, tidy, usesPlate } from '../../lib/flows/graph.ts';
import { defaultsOf } from '../../lib/flows/blocks.ts';
import { templates } from '../../lib/flows/templates.ts';
import { t } from '../../lib/i18n.svelte.ts';
import { RpcError } from '../client.ts';
import { ErrorCode, type AIChannelConfig, type AICloudService, type AIDetector, type Flow, type FlowNeed, type FlowRun, type FlowState, type FlowStep, type FlowsList, type Notification } from '../types.ts';

export interface MockFlowsDeps {
  emit: (n: Notification) => void;
  slow: (ms: number) => Promise<void>;
  config: (deviceId: string, channel: number) => AIChannelConfig;
  enabled: (deviceId: string, channel: number) => boolean;
  detectors: () => { list: AIDetector[]; active: string };
  services: () => readonly AICloudService[];
  paused: () => boolean;
}

const bad = (msg: string) => new RpcError(ErrorCode.Invalid, msg);
const VEHICLES = ['bicycle', 'car', 'motorbike', 'motorcycle', 'bus', 'truck'];

export class MockFlows {
  private list: Flow[] = [];
  private runs = new Map<string, FlowRun[]>();
  private seq = 0;
  private seed?: () => void;
  readonly handlers: Record<string, (p: any) => unknown>;

  constructor(private readonly d: MockFlowsDeps) {
    this.handlers = {
      'flows.list': (): FlowsList => (this.seed?.(), { flows: this.list.map((f) => this.state(f)), paused: d.paused(), sealed: true }),
      'flows.save': async (p: { flow: Flow; accept?: boolean }) => {
        await d.slow(150);
        const f = structuredClone(p.flow);
        this.allow(f, p.accept);
        if (!f.id) {
          if (this.list.length >= 50) throw bad('Remove a scenario first: 50 is the most.');
          f.id = `f${++this.seq}`;
          this.list = [f, ...this.list];
        } else {
          this.find(f.id);
          this.list = this.list.map((x) => (x.id === f.id ? f : x));
        }
        d.emit({ method: 'flows.changed', params: { id: f.id } });
        return this.state(f);
      },
      'flows.turn': async (p: { id: string; on: boolean; accept?: boolean }) => {
        await d.slow(150);
        const f = this.find(p.id);
        this.allow({ ...f, on: p.on }, p.accept);
        f.on = p.on;
        d.emit({ method: 'flows.changed', params: { id: f.id } });
        return this.state(f);
      },
      'flows.remove': (p: { id: string }) => {
        this.find(p.id);
        this.list = this.list.filter((f) => f.id !== p.id);
        return {};
      },
      'flows.runs': (p: { id: string }) => ({ runs: structuredClone(this.runs.get(p.id) ?? []) }),
      'flows.try': (p: { flow: Flow; event: string; answers: Record<string, string> }) => ({ steps: walk(p.flow, p.event, p.answers ?? {}) }),
      'flows.run': (p: { flow: Flow; event: string; cam?: FlowRun['cam']; accept?: boolean }) => {
        const f = structuredClone(p.flow), run = ++this.runSeq, cam = p.cam ?? startOf(f).cfg.cams![0]!;
        this.allow({ ...f, on: true }, p.accept);
        void this.play(f, run, cam, walk(f, p.event, {}));
        return { run };
      },
      'flows.stop': (p: { run: number }) => {
        this.stopped.add(p.run);
        return {};
      },
      'flows.speak': async () => {
        await d.slow(900);
        return {};
      },
    };
  }

  private runSeq = 100;
  private stopped = new Set<number>();
  private async play(f: Flow, run: number, cam: FlowRun['cam'], way: FlowStep[]): Promise<void> {
    const at = Date.now(), steps: FlowStep[] = [], base = { run, flow: f.id || 'new', cam, test: true };
    for (const s of way) {
      const type = nodeOf(f, s.node)!.type;
      this.d.emit({ method: 'flows.progress', params: { ...base, node: s.node } });
      await this.d.slow(type === 'ask' ? 1600 : type === 'speak' ? 1400 : 350);
      if (this.stopped.has(run)) break;
      const step = { ...s, ms: Date.now() - at };
      steps.push(step);
      this.d.emit({ method: 'flows.progress', params: { ...base, node: s.node, step } });
    }
    const done = !this.stopped.has(run);
    if (f.id) this.runs.set(f.id, [{ id: run, flow: f.id, at: new Date(at).toISOString(), cam, steps, done, test: true }, ...(this.runs.get(f.id) ?? [])]);
    this.d.emit({ method: 'flows.progress', params: { ...base, end: true, done } });
    if (f.id) this.d.emit({ method: 'flows.changed', params: { id: f.id } });
  }

  private find(id: string): Flow {
    const f = this.list.find((x) => x.id === id);
    if (!f) throw new RpcError(ErrorCode.NotFound, 'This scenario no longer exists.');
    return f;
  }
  private allow(f: Flow, accept?: boolean): void {
    if (!f.on) return;
    if (problems(f).some((p) => !p.warning)) throw bad('Finish the scenario before turning it on.');
    if (sendsOf(f).length && !accept) throw bad('Confirm what this scenario sends out of this computer.');
  }
  private state(f: Flow): FlowState {
    return structuredClone({ ...f, problems: problems(f), needs: this.needs(f), sends: [...new Set(sendsOf(f).map((n) => n.type))] as FlowState['sends'], lastRun: this.runs.get(f.id)?.[0] });
  }
  private needs(f: Flow): FlowNeed[] {
    const res: FlowNeed[] = [];
    const { list, active } = this.d.detectors();
    for (const cam of startOf(f).cfg.cams ?? []) {
      const c = this.d.config(cam.device, cam.channel);
      const models = c.models?.length ? c.models.map((m) => m.id) : [active];
      const finds = list.filter((x) => models.includes(x.id)).flatMap((x) => x.classes);
      const has = (l: string[], cls: string) => (cls === 'vehicle' ? l.some((x) => VEHICLES.includes(x)) : l.includes(cls));
      for (const n of f.nodes) {
        if (n.off) continue;
        const add = (what: FlowNeed['what'], more: Partial<FlowNeed> = {}) => res.push({ cam, node: n.id, what, ...more });
        if ((['see', 'behave', 'face'].includes(n.type) || usesPlate(n)) && !this.d.enabled(cam.device, cam.channel) && !res.some((x) => x.what === 'ai' && x.cam === cam)) add('ai');
        const cls = n.cfg.class ?? '';
        if (n.type === 'see' && !has(finds, cls)) add('model', { class: cls });
        else if (n.type === 'see' && c.kinds.length && !has(c.kinds, cls)) add('kind', { class: cls });
        if (usesPlate(n) && !c.plates) add('plates');
        if (n.type === 'face' && !c.people) add('people');
        if (n.type === 'behave' && !c.rules?.some((r) => r.type === n.cfg.rule)) add('rule', { rule: n.cfg.rule });
      }
    }
    return res;
  }

  /** Demo data: one that runs, one that is off, one unfinished. Made when first asked for, in the language chosen by then. */
  seedDemo(): void {
    this.seed = () => {
      this.seed = undefined;
      this.demo();
    };
  }
  private demo(): void {
    const [stranger, , , car] = templates().map((x) => x.make());
    const cam = { device: 'dwh01', channel: 1 }, service = this.d.services()[0]?.id ?? '';
    startOf(car!).cfg.cams = [cam];
    startOf(stranger!).cfg.cams = [{ device: 'dip01', channel: 1 }];
    for (const n of stranger!.nodes) if (n.type === 'ask') n.cfg.service = service;
    const loss = build(t('Camera lost'), 'workflow', { rest: 0 }, ['device', { kind: 'loss' }, ['notice', { text: t('No picture from the camera'), loud: true }, ['end']]], defaultsOf);
    this.list = [car!, stranger!, loss];
    for (const f of this.list) {
      f.id = `f${++this.seq}`;
      tidy(f, (n) => ({ end: 44, ask: 102, plate: 64, list: 64, face: 64, notice: 64 } as Record<string, number>)[n.type] ?? 84);
    }
    car!.on = true;
    const list = car!.nodes.find((n) => n.type === 'list')!;
    const plates = ['51F-123.45', '30A-678.90', '51F-123.45'];
    this.runs.set(car!.id, plates.map((plate, i) => {
      const steps = walk(car!, '', { [list.id]: i === 1 ? 'yes' : 'no' }).map((s, j) => ({ ...s, ms: j * 420, ...(j === 0 ? { note: plate } : {}) }));
      return { id: 9 - i, flow: car!.id, at: new Date(Date.now() - (i * 47 + 6) * 60_000).toISOString(), cam, steps, done: true };
    }));
  }
}

/** The way a run takes, as Try of the core. */
function walk(f: Flow, event: string, answers: Record<string, string>): FlowStep[] {
  const next = (id: string, port: string) => f.edges.filter((e) => e.from === id && e.port === port).map((e) => nodeOf(f, e.to)!);
  let level = next(startOf(f).id, 'out').filter((n) => !n.off);
  level = [level.find((n) => n.id === event) ?? level[0]!].filter(Boolean);
  const seen = new Set<string>(), out: FlowStep[] = [];
  while (level.length) {
    const more = [];
    for (const n of level) {
      if (seen.has(n.id)) continue;
      seen.add(n.id);
      const ports = isFirst(f, n.id) || n.type !== 'start' ? portsOf(f, n) : [];
      const port = n.off ? mainPort(f, n) : ports.includes(answers[n.id] ?? '') ? answers[n.id]! : ports[0];
      out.push({ node: n.id, port, ms: out.length, ...(n.off ? { skip: true } : {}) });
      if (port) more.push(...next(n.id, port));
    }
    level = more;
  }
  return out;
}
