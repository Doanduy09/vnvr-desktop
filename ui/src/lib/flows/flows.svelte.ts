// The scenarios on screen: the saved ones, what blocks may refer to, and the
// one being edited, which stays when the user looks at another page.
import type { Flow, FlowCam, FlowCfg, FlowNode, FlowNodeType, FlowRun, FlowState, FlowStep } from '../../core/types.ts';
import { app } from '../app.svelte.ts';
import { errorText } from '../errors.ts';
import { aiErrorText } from '../ai-text.ts';
import { classesOf } from '../ai-models.ts';
import { camKey, defaultsOf, noData, onlyAccount, type FlowData } from './blocks.ts';
import { MAX_NODES, SHAPES, insertInto, newId, nodeOf, prune, sourceOf, startOf, type Spot } from './graph.ts';

/** A run started from the editor, as it goes. */
export interface Live {
  /** 'sim' only shows the way; 'real' does the work. */
  kind: 'real' | 'sim';
  /** 0 until the core said it. */
  run: number;
  state: 'running' | 'ok' | 'failed' | 'stopped';
  /** Blocks at work now. */
  now: string[];
  ms: number;
  /** Why it did not begin. */
  error?: string;
}
/** What a camera's AI does, for the Start block. */
export interface CamAI {
  enabled: boolean;
  finds: string[];
}

class Flows {
  list = $state.raw<FlowState[]>([]);
  paused = $state(false);
  sealed = $state(false);
  loaded = $state(false);
  error = $state('');
  data = $state.raw<FlowData>(noData());

  /** The scenario being edited. */
  flow = $state<Flow | null>(null);
  private saved = $state('');
  past = $state.raw<string[]>([]);
  future = $state.raw<string[]>([]);
  sel = $state<string | null>(null);
  wire = $state<string | null>(null);
  tab = $state<'block' | 'try' | 'runs'>('block');
  /** Blocks are placed by the app until the user moves one. */
  auto = $state(true);
  /** A run shown on the drawing. */
  steps = $state.raw<FlowStep[] | null>(null);
  runId = $state<number | null>(null);
  live = $state.raw<Live | null>(null);
  /** The AI of the cameras of the scenario, by camKey. */
  ai = $state.raw<Record<string, CamAI>>({});

  /** What blocks last got from outside, by block, to choose values from. Until VNVR is closed. */
  private samples = $state.raw<Record<string, string>>({});
  sample(id: string, text: string): void {
    if (this.samples[id] !== text) this.samples = { ...this.samples, [id]: text };
  }
  sampleOf(id: string): string {
    return this.samples[id] ?? '';
  }
  /** What the block before id gave last; source is that block. */
  sampleFor(id: string, kind: 'reply' | 'data'): { source?: string; text: string } {
    const source = this.flow ? sourceOf(this.flow, id, kind) : undefined;
    return { source, text: source ? this.sampleOf(source) : '' };
  }
  /** Keeps what the steps of a run, the newest first, got; over: also in place of what is known. */
  learn(steps: readonly FlowStep[], over: boolean): void {
    for (const s of steps) if (s.data?.body && (over || !this.samples[s.node])) this.sample(s.node, s.data.body);
  }

  readonly dirty = $derived(!!this.flow && this.key() !== this.saved);

  private key(): string {
    const f = this.flow;
    return f ? JSON.stringify([f.name, f.nodes, f.edges]) : '';
  }

  async load(): Promise<void> {
    if (!app.core) return;
    try {
      const r = await app.core.flows();
      this.list = r.flows;
      this.paused = r.paused;
      this.sealed = r.sealed;
      this.error = '';
    } catch (e) {
      this.error = errorText(e);
    }
    this.loaded = true;
  }

  /** Re-reads models, services, people, vehicles and chats. */
  async loadData(): Promise<void> {
    const core = app.core;
    if (!core) return;
    const no = () => null;
    const [det, cloud, people, fleet, notify, speech] = await Promise.all([
      core.aiDetectors().catch(no), core.aiCloud().catch(no), core.people().catch(no), core.fleet().catch(no), core.getNotifyConfig().catch(no), core.speech().catch(no),
    ]);
    this.data = {
      ...this.data,
      devices: app.devices.filter((d) => !d.remote),
      detectors: det?.detectors ?? [],
      active: det?.active ?? '',
      services: cloud?.services ?? [],
      people: (people?.people ?? []).map((p) => ({ id: p.id, name: p.name })),
      groups: [...new Set((fleet?.vehicles ?? []).map((v) => v.group ?? '').filter(Boolean))].sort(),
      identities: notify?.identities ?? [],
      speech,
    };
    void this.loadVoices();
  }

  /** The voices of the services there is a key for. */
  async loadVoices(speech = this.data.speech): Promise<void> {
    const core = app.core;
    if (!core || !speech) return;
    this.data = { ...this.data, speech };
    const l = await Promise.all((['azure', 'google'] as const).map((s) => ((s === 'azure' ? speech.hasAzure : speech.hasGoogle) ? core.speechVoices(s).catch(() => []) : [])));
    this.data = { ...this.data, voices: l.flat() };
  }

  /** The AI and the areas of the cameras of the scenario. */
  async loadZones(): Promise<void> {
    const core = app.core, cams = [...((this.flow && startOf(this.flow).cfg.cams) ?? [])];
    if (!core || !cams.length) return;
    const l = await Promise.all(cams.map((c) => core.getAISettings(c.device, c.channel).catch(() => null)));
    const zones = { ...this.data.zones }, ai = { ...this.ai };
    cams.forEach((c, i) => {
      const s = l[i];
      if (!s) return;
      const { config } = s, all = this.data.detectors.length ? classesOf(config.models ?? [], this.data.active, this.data.detectors) : (s.classes ?? []);
      zones[camKey(c)] = [...config.zones];
      ai[camKey(c)] = { enabled: s.enabled, finds: [...(config.kinds.length ? config.kinds : all)] };
    });
    this.data = { ...this.data, zones };
    this.ai = ai;
  }

  // ---- running it by hand ----

  private turn = 0;
  private begin(kind: Live['kind']): number {
    this.stopLive();
    this.steps = [];
    this.runId = null;
    this.sel = this.wire = null;
    this.live = { kind, run: 0, state: 'running', now: [], ms: 0 };
    return ++this.turn;
  }
  /** Runs what is on the drawing once, for real. */
  async run(event: string, cam: FlowCam | undefined, plate: string, accept: boolean, assume: boolean, data = ''): Promise<void> {
    const core = app.core, f = this.flow;
    if (!core || !f) return;
    const me = this.begin('real'), id = f.id || 'new', at = Date.now();
    const mine = () => this.turn === me && this.live?.state === 'running';
    const off = core.onFlowProgress((p) => {
      if (this.turn !== me || !this.live) return off();
      if (!p.test || p.flow !== id || (this.live.run && p.run !== this.live.run) || !mine()) return;
      let { now } = this.live;
      if (p.step) {
        this.steps = [...(this.steps ?? []), p.step];
        this.learn([p.step], true);
        now = now.filter((x) => x !== p.node);
      } else if (p.node) now = [...now, p.node];
      this.live = { ...this.live, run: p.run, now, ms: Date.now() - at };
      if (!p.end) return;
      off();
      this.live = { ...this.live, now: [], state: !p.done ? 'stopped' : this.steps?.some((s) => s.error) ? 'failed' : 'ok' };
    });
    try {
      const run = await core.runFlow($state.snapshot({ ...f, name: f.name.trim() || 'Test' }) as Flow, event, cam, plate, accept, assume, data);
      if (this.turn === me && this.live && !this.live.run) this.live = { ...this.live, run };
      else if (this.turn !== me) void core.stopFlow(run).catch(() => {});
    } catch (e) {
      off();
      if (this.turn === me && this.live) this.live = { ...this.live, state: 'failed', error: aiErrorText(e) };
    }
  }
  /** Shows the way of a run block by block; nothing is done. */
  async simulate(way: readonly FlowStep[]): Promise<void> {
    const me = this.begin('sim'), at = Date.now();
    for (const s of way) {
      if (this.turn !== me || !this.live) return;
      this.live = { ...this.live, now: [s.node] };
      await new Promise((r) => setTimeout(r, 420));
      if (this.turn !== me || !this.live) return;
      this.steps = [...(this.steps ?? []), s];
    }
    if (this.live) this.live = { ...this.live, now: [], state: 'ok', ms: Date.now() - at };
  }
  /** Ends the run on screen; what it already did stays done. */
  stopLive(): void {
    const l = this.live;
    if (l?.state !== 'running') return;
    this.turn++;
    if (l.run) void app.core?.stopFlow(l.run).catch(() => {});
    this.live = { ...l, now: [], state: 'stopped' };
  }

  // ---- the editor ----

  open(f: Flow, tidyFirst = false): void {
    const { id, name, icon, on, nodes, edges } = f;
    this.flow = structuredClone($state.snapshot({ id, name, icon, on, nodes, edges })) as Flow;
    this.saved = id ? this.key() : '';
    this.past = this.future = [];
    this.samples = {};
    this.sel = this.wire = null;
    this.tab = 'block';
    this.auto = tidyFirst || nodes.every((n) => !n.x && !n.y);
    this.clearRun();
    void this.loadZones();
    // What came back in past runs can be chosen from at once.
    if (id && nodes.some((n) => n.type === 'http' || n.type === 'python' || n.type === 'call')) void app.core?.flowRuns(id).then((l) => this.flow?.id === id && l.forEach((r) => this.learn(r.steps, false)), () => {});
  }
  /**
   * Opens a scenario on its past runs, with one of them shown when it is still kept.
   * What is being edited and not saved is never replaced.
   */
  async openRun(id: string, run?: number): Promise<void> {
    const core = app.core;
    if (!core || !id || (this.dirty && this.flow?.id !== id)) return;
    await Promise.all([this.load(), this.data.devices.length ? null : this.loadData()]);
    if (this.flow?.id !== id) {
      const f = this.list.find((x) => x.id === id);
      if (!f) return;
      this.open(f);
    }
    const past = (await core.flowRuns(id).catch(() => [])).find((r) => r.id === run);
    if (this.flow?.id !== id) return;
    this.clearRun();
    this.sel = this.wire = null;
    this.tab = 'runs';
    if (past) this.show(past);
  }
  /** A past run on the drawing. */
  show(r: FlowRun): void {
    this.learn(r.steps, false);
    this.steps = r.steps;
    this.runId = r.id;
  }
  close(): void {
    this.flow = null;
    this.clearRun();
  }
  /** The core's answer after a save. */
  settled(s: FlowState): void {
    if (!this.flow) return;
    this.flow.id = s.id;
    this.flow.on = s.on;
    this.saved = this.key();
    void this.load();
  }
  /** Moves blocks for the app's own reasons: not a change to save. */
  settle(move: () => void): void {
    const clean = !!this.flow?.id && this.key() === this.saved;
    move();
    if (clean) this.saved = this.key();
  }
  clearRun(): void {
    this.stopLive();
    this.live = null;
    this.steps = null;
    this.runId = null;
  }

  private shot(): string {
    return JSON.stringify({ nodes: this.flow?.nodes, edges: this.flow?.edges });
  }
  /** Call before a change. */
  push(): void {
    this.past = [...this.past, this.shot()].slice(-60);
    this.future = [];
    this.clearRun();
  }
  undo(): void {
    this.swap('past', 'future');
  }
  redo(): void {
    this.swap('future', 'past');
  }
  private swap(a: 'past' | 'future', b: 'past' | 'future'): void {
    const s = this[a].at(-1);
    if (!s || !this.flow) return;
    this[b] = [...this[b], this.shot()];
    this[a] = this[a].slice(0, -1);
    Object.assign(this.flow, JSON.parse(s));
    this.sel = this.wire = null;
    this.clearRun();
  }

  select(id: string | null): void {
    this.sel = id;
    this.wire = null;
    if (id) this.tab = 'block';
  }

  get full(): boolean {
    return (this.flow?.nodes.length ?? 0) >= MAX_NODES;
  }

  /** Adds a block into a wire, onto an output, or loose on the canvas. */
  add(type: FlowNodeType, cfg: FlowCfg, where: Spot | { at: { x: number; y: number } }): void {
    const f = this.flow;
    if (!f || this.full) return;
    this.push();
    const full = { ...defaultsOf(type), ...cfg };
    const d = this.data;
    if (type === 'ask' && !full.service) full.service = (d.services.find((s) => s.kind !== 'gvision') ?? d.services[0])?.id ?? '';
    full.identity ??= onlyAccount(type, d);
    if (!full.identity) delete full.identity;
    const n: FlowNode = { id: newId(), type, x: 0, y: 0, cfg: full, ...('at' in where ? where.at : {}) };
    f.nodes.push(n);
    if ('edge' in where) insertInto(f, where.edge, n);
    else if ('from' in where) f.edges.push({ id: newId(), from: where.from, port: where.port, to: n.id });
    else this.auto = false;
    if (!('at' in where)) this.auto = true;
    if (type !== 'end') this.select(n.id);
  }

  /** The switch on a block. */
  flip(id: string): void {
    const n = this.flow && nodeOf(this.flow, id);
    if (!n) return;
    this.push();
    if (n.off) delete n.off;
    else n.off = true;
  }

  /** Changes a field of the chosen block. Typing is one step to undo. */
  private typing = '';
  set(patch: Partial<FlowCfg>, typing = ''): void {
    const n = this.flow && this.sel ? nodeOf(this.flow, this.sel) : undefined;
    if (!n || !this.flow) return;
    const key = typing && `${n.id}/${typing}`;
    if (!key || key !== this.typing || this.steps) this.push();
    this.typing = key;
    n.cfg = { ...n.cfg, ...patch };
    prune(this.flow);
  }
  stopTyping(): void {
    this.typing = '';
  }

  /** Templates and files leave the AI provider and the account open: the first one that answers questions, and the only account, are filled in. */
  fill(f: Flow): Flow {
    const s = (this.data.services.find((x) => x.kind !== 'gvision') ?? this.data.services[0])?.id ?? '';
    for (const n of f.nodes) if (n.type === 'ask' && !n.cfg.service) n.cfg.service = s;
    for (const n of f.nodes) if (!n.cfg.identity && onlyAccount(n.type, this.data)) n.cfg.identity = onlyAccount(n.type, this.data);
    const cams = this.data.devices.flatMap((d) => d.channels.map((c) => ({ device: d.id, channel: c.index })));
    if (cams.length === 1) startOf(f).cfg.cams = cams;
    return f;
  }
}

export const flows = new Flows();

/** The actions a run took. */
export function didActions(f: Flow, r: Pick<FlowRun, 'steps'>): FlowNode[] {
  return r.steps.flatMap((s) => {
    const n = nodeOf(f, s.node);
    return n && SHAPES[n.type].action ? [n] : [];
  });
}
