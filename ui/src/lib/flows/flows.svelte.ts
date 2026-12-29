// The scenarios on screen: the saved ones, what blocks may refer to, and the
// one being edited, which stays when the user looks at another page.
import type { Flow, FlowCfg, FlowNode, FlowNodeType, FlowRun, FlowState, FlowStep } from '../../core/types.ts';
import { app } from '../app.svelte.ts';
import { errorText } from '../errors.ts';
import { areasOf } from '../zones.ts';
import { camKey, defaultsOf, noData, type FlowData } from './blocks.ts';
import { MAX_NODES, SHAPES, insertInto, newId, nodeOf, prune, startOf, type Spot } from './graph.ts';

export const CHAT_NAMES = 'ui.chatNames';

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
    const [det, cloud, people, fleet, notify, names] = await Promise.all([
      core.aiDetectors().catch(no), core.aiCloud().catch(no), core.people().catch(no), core.fleet().catch(no), core.getNotifyConfig().catch(no), core.getSetting(CHAT_NAMES).catch(no),
    ]);
    let chatNames: Record<string, string> = {};
    try {
      chatNames = JSON.parse(names || '{}');
    } catch {
      // Names are only a help.
    }
    this.data = {
      ...this.data,
      devices: app.devices.filter((d) => !d.remote),
      detectors: det?.detectors ?? [],
      active: det?.active ?? '',
      services: cloud?.services ?? [],
      people: (people?.people ?? []).map((p) => ({ id: p.id, name: p.name })),
      groups: [...new Set((fleet?.vehicles ?? []).map((v) => v.group ?? '').filter(Boolean))].sort(),
      zalo: notify?.zalo.hasToken ? notify.zalo.chatIds : [],
      tele: notify?.telegram.hasToken ? notify.telegram.chatIds : [],
      chatNames,
    };
  }

  /** The areas drawn on the camera of a scenario that has only one. */
  async loadZones(): Promise<void> {
    const cams = this.flow && startOf(this.flow).cfg.cams;
    if (cams?.length !== 1 || !app.core) return;
    const c = cams[0]!, s = await app.core.getAISettings(c.device, c.channel).catch(() => null);
    if (s) this.data = { ...this.data, zones: { ...this.data.zones, [camKey(c)]: areasOf(s.config.zones) } };
  }

  async nameChat(id: string, name: string): Promise<void> {
    const chatNames = { ...this.data.chatNames };
    if (name.trim()) chatNames[id] = name.trim().slice(0, 40);
    else delete chatNames[id];
    this.data = { ...this.data, chatNames };
    await app.core?.setSetting(CHAT_NAMES, JSON.stringify(chatNames));
  }

  // ---- the editor ----

  open(f: Flow, tidyFirst = false): void {
    const { id, name, icon, on, nodes, edges } = f;
    this.flow = structuredClone($state.snapshot({ id, name, icon, on, nodes, edges })) as Flow;
    this.saved = id ? this.key() : '';
    this.past = this.future = [];
    this.sel = this.wire = null;
    this.tab = 'block';
    this.auto = tidyFirst || nodes.every((n) => !n.x && !n.y);
    this.clearRun();
    void this.loadZones();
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
  clearRun(): void {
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
    const n: FlowNode = { id: newId(), type, x: 0, y: 0, cfg: full, ...('at' in where ? where.at : {}) };
    f.nodes.push(n);
    if ('edge' in where) insertInto(f, where.edge, n);
    else if ('from' in where) f.edges.push({ id: newId(), from: where.from, port: where.port, to: n.id });
    else this.auto = false;
    if (!('at' in where)) this.auto = true;
    if (type !== 'end') this.select(n.id);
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

  /** Templates leave the online service open: the first one that answers questions is filled in. */
  fill(f: Flow): Flow {
    const s = (this.data.services.find((x) => x.kind !== 'gvision') ?? this.data.services[0])?.id ?? '';
    for (const n of f.nodes) if (n.type === 'ask' && !n.cfg.service) n.cfg.service = s;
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
