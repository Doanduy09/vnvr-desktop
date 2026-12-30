// Scenarios as JSON files people pass on to each other. What belongs to one
// computer (cameras, areas, people, vehicle groups, AI providers, accounts, chats, web
// addresses) is neither written nor read: a file cannot carry it out, and one
// from a stranger cannot make a scenario send pictures to an address of theirs.
import type { Flow, FlowCfg, FlowNode, FlowNodeType } from '../../core/types.ts';
import { newKey } from './call.ts';
import { goodRepo } from './project.ts';
import { HOST, MAX_CODE, PACKAGE } from './python.ts';
import { MAX_SECS } from './numbers.ts';
import { MAX_EDGES, MAX_NODES, SHAPES, connect, emptyFlow, newId, nodeOf } from './graph.ts';

export const SHARE_KIND = 'scenario';
export const SHARE_VERSION = 1;
export const MAX_SHARE = 256 * 1024;

type Check = (v: unknown) => boolean;
const text: Check = (v) => typeof v === 'string' && [...v].length <= 1000;
const time: Check = (v) => typeof v === 'string' && /^([01]\d|2[0-3]):[0-5]\d$/.test(v);
const flag: Check = (v) => typeof v === 'boolean';
const whole = (min: number, max: number): Check => (v) => Number.isInteger(v) && (v as number) >= min && (v as number) <= max;
const one = (...l: string[]): Check => (v) => l.includes(v as string);

// Any length of time up to a year, as the core.
const secs = (min: number) => whole(min, MAX_SECS);
const tries = { limit: secs(0), retry: whole(0, 1000) };
const message = { text, picture: flag, ...tries };
const words = (re: RegExp): Check => (v) => Array.isArray(v) && v.length <= 30 && v.every((x) => typeof x === 'string' && re.test(x));
/** Names of inputs, each with nothing or with one value to fill in: what else was typed may be a password. */
const inputs: Check = (v) => Array.isArray(v) && v.length <= 50 && v.every((x) => isObject(x) && typeof x.name === 'string' && x.name.length <= 200 && typeof x.value === 'string' && (x.value === '' || ONE_VALUE.test(x.value)));
const ONE_VALUE = /^\{[^{}"\\\r\n]{1,210}\}$/;
/** What a file may hold of each block; everything else stays on the computer. */
const FIELDS: Record<FlowNodeType, Partial<Record<keyof FlowCfg, Check>>> = {
  start: { rest: secs(0), busy: one('skip', 'queue', 'both'), from: time, to: time },
  see: { class: text, hold: secs(0) },
  behave: { rule: text },
  plate: {},
  device: { kind: one('loss', 'tamper', 'motion') },
  clock: { every: secs(1), at: time, days: (v) => Array.isArray(v) && v.length <= 7 && new Set(v).size === v.length && v.every(whole(0, 6)) },
  call: { pick: text },
  face: { wait: secs(1) },
  ask: { question: text, fail: one('yes', 'no', 'unsure'), ...tries },
  list: {},
  hours: { from: time, to: time },
  snap: { object: flag, ...tries },
  zalo: message,
  tele: message,
  zchat: message,
  notice: { text, loud: flag },
  hook: message,
  // The rest of a request may hold keys, so whoever gets the file writes it anew.
  http: { method: one('GET', 'POST', 'PUT', 'PATCH', 'DELETE'), body: one('json', 'form', 'multi', 'text'), selfSigned: flag, pick: text, picture: flag, ...tries },
  // The code goes along to be read; it runs nowhere before a person there says yes to it.
  python: { code: (v) => typeof v === 'string' && v.length <= MAX_CODE, packages: words(PACKAGE), internet: flag, hosts: words(HOST), repo: goodRepo, fields: inputs, picture: flag, ...tries },
  cond: { left: one('data', 'answer', 'reply', 'status', 'person', 'plate', 'camera'), op: one('is', 'not', 'has', 'hasnot', 'more', 'less', 'empty', 'filled'), value: text, pick: text },
  mark: { label: text },
  speak: { where: one('computer', 'remote'), text, volume: whole(1, 100), rate: whole(50, 200), voice: (v) => typeof v === 'string' && /^(computer|(google|azure):[a-z]{2,3}-[A-Za-z0-9-]{2,90})$/.test(v), ...tries },
  wait: { secs: secs(1) },
  once: { gap: secs(1) },
  end: {},
};
/** The core refuses these blocks without them. */
const NEEDED: Partial<Record<FlowNodeType, FlowCfg>> = { start: { rest: 60, busy: 'skip' }, device: { kind: 'loss' }, clock: { every: 300 }, wait: { secs: 30 }, once: { gap: 600 }, http: { method: 'POST' }, cond: { left: 'answer', op: 'has' } };

const isObject = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v);

/** The file of a scenario. */
export function shareText(f: Pick<Flow, 'name' | 'icon' | 'nodes' | 'edges'>): string {
  const nodes = f.nodes.map((n) => {
    const cfg: Record<string, unknown> = {};
    // An empty time is no time.
    for (const k of Object.keys(FIELDS[n.type]) as (keyof FlowCfg)[]) if (n.cfg[k] !== undefined && n.cfg[k] !== '') cfg[k] = n.cfg[k];
    if (n.type === 'python' && n.cfg.fields) cfg.fields = n.cfg.fields.map((p) => ({ name: p.name, value: ONE_VALUE.test(p.value) ? p.value : '' }));
    return { id: n.id, type: n.type, x: Math.round(n.x), y: Math.round(n.y), cfg, ...(n.off ? { off: true } : {}) };
  });
  const edges = f.edges.map(({ from, port, to }) => ({ from, port, to }));
  return JSON.stringify({ vnvr: SHARE_KIND, version: SHARE_VERSION, name: f.name, icon: f.icon, nodes, edges }, null, 2) + '\n';
}

export const shareFile = (name: string) => `${name.trim().replace(/[\\/:*?"<>|\s]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 60) || 'scenario'}.json`;

/** 'none': not a scenario; 'newer': of a newer VNVR; 'broken': something in it cannot be right. */
export type ShareError = 'none' | 'newer' | 'broken';

/** Reads a file or pasted text into a new scenario, off and not saved. */
export function readShared(src: string): Flow | ShareError {
  // Pasted from a chat or a web page, it may stand between other words.
  const a = src.indexOf('{'), b = src.lastIndexOf('}');
  if (a < 0 || b < a || src.length > MAX_SHARE) return 'none';
  let x: unknown;
  try {
    x = JSON.parse(src.slice(a, b + 1));
  } catch {
    return 'none';
  }
  if (!isObject(x) || x.vnvr !== SHARE_KIND) return 'none';
  if (typeof x.version !== 'number' || x.version > SHARE_VERSION) return 'newer';
  const { name, icon, nodes, edges } = x;
  if (typeof name !== 'string' || !name.trim() || !Array.isArray(nodes) || !Array.isArray(edges) || nodes.length > MAX_NODES || edges.length > MAX_EDGES) return 'broken';
  const f = emptyFlow([...name.trim()].slice(0, 60).join(''), typeof icon === 'string' && icon.length <= 40 ? icon : 'workflow', {});
  f.nodes = [];
  const ids = new Map<unknown, string>();
  for (const n of nodes as unknown[]) {
    if (!isObject(n) || typeof n.id !== 'string' || ids.has(n.id)) return 'broken';
    if (typeof n.type !== 'string' || !Object.hasOwn(SHAPES, n.type)) return 'newer';
    const type = n.type as FlowNodeType, given = isObject(n.cfg) ? n.cfg : {}, cfg: Record<string, unknown> = { ...NEEDED[type], ...(type === 'call' || type === 'python' ? { key: newKey() } : {}) };
    for (const [k, ok] of Object.entries(FIELDS[type])) {
      if (given[k] === undefined) continue;
      if (!ok(given[k])) return 'broken';
      cfg[k] = k === 'fields' ? (given[k] as { name: string; value: string }[]).map(({ name, value }) => ({ name, value })) : given[k];
    }
    const at = (v: unknown) => (typeof v === 'number' && Math.abs(v) < 1e5 ? v : 0);
    const made: FlowNode = { id: newId(), type, x: at(n.x), y: at(n.y), cfg: cfg as FlowCfg };
    if (n.off === true && type !== 'start' && type !== 'end') made.off = true;
    ids.set(n.id, made.id);
    f.nodes.push(made);
  }
  if (f.nodes.filter((n) => n.type === 'start').length !== 1) return 'broken';
  for (const e of edges as unknown[]) {
    if (!isObject(e)) return 'broken';
    const from = ids.get(e.from), to = ids.get(e.to);
    if (!from || !to || typeof e.port !== 'string' || !SHAPES[nodeOf(f, from)!.type].ports.includes(e.port) || connect(f, from, e.port, to) !== 'ok') return 'broken';
  }
  return f;
}
