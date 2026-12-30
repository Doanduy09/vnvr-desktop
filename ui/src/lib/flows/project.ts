// A project from GitHub in a Python block: what of it can be called, the few
// lines that call it, and what changed between two states of it.
import type { PythonFile, PythonRepo } from '../../core/types.ts';

const PATH = /^(?!\/)(?!.*(^|\/)\.\.?(\/|$))[^\\\p{C}]{1,400}$/u;
/** As in the core (pybox.Repo.Valid). */
export function goodRepo(v: unknown): boolean {
  const r = v as PythonRepo;
  return !!r && typeof r === 'object' && Object.keys(r).every((k) => ['name', 'commit', 'sum', 'ref', 'dir'].includes(k)) &&
    /^[A-Za-z0-9][A-Za-z0-9-]{0,38}\/(?!\.\.?$)[A-Za-z0-9._-]{1,100}$/.test(String(r.name)) && /^[0-9a-f]{40}$/.test(String(r.commit)) && /^[0-9a-f]{64}$/.test(String(r.sum)) &&
    (r.ref === undefined || (typeof r.ref === 'string' && /^\w[\w.@+/-]{0,400}$/.test(r.ref) && !r.ref.includes('..'))) && (r.dir === undefined || (typeof r.dir === 'string' && PATH.test(r.dir)));
}
/** The address that brings in what the project is now. */
export const repoLink = (r: PythonRepo) => `https://github.com/${r.name}${r.ref || r.dir ? `/tree/${r.ref || 'HEAD'}` : ''}${r.dir ? `/${r.dir.split('/').map(encodeURIComponent).join('/')}` : ''}`;
export const shortCommit = (r: PythonRepo) => r.commit.slice(0, 7);

export interface PyCall {
  /** The file, and in it the function; without: the file runs as a command. */
  path: string;
  fn?: string;
  /** What has to be given to it. */
  needs: string[];
  wait?: boolean;
}

/** The parts between brackets that open at i, split at commas. */
function between(s: string, i: number): string[] {
  const out: string[] = [];
  let deep = 0, from = i + 1, quote = '';
  for (let at = i; at < s.length; at++) {
    const c = s[at]!;
    if (quote) {
      if (c === '\\') at++;
      else if (c === quote) quote = '';
    } else if (c === '"' || c === "'") quote = c;
    else if (c === '#') at = (s.indexOf('\n', at) + 1 || s.length + 1) - 1;
    else if ('([{'.includes(c)) deep++;
    else if (')]}'.includes(c)) {
      if (!--deep) return [...out, s.slice(from, at)];
    } else if (c === ',' && deep === 1) {
      out.push(s.slice(from, at));
      from = at + 1;
    }
  }
  return [];
}

/** Where the file is for Python, from the folder used; null: outside of it. */
const inside = (path: string, dir = '') => (!dir ? path : path.startsWith(`${dir}/`) ? path.slice(dir.length + 1) : null);
function moduleOf(path: string, dir?: string): string | null {
  const p = inside(path, dir)?.replace(/^src\//, '').replace(/\.py$/, '').replace(/(^|\/)__init__$/, '');
  return p && p.split('/').every((x) => /^[A-Za-z_]\w*$/.test(x)) ? p.replaceAll('/', '.') : null;
}

const ASIDE = /(^|\/)(tests?|docs?|\.[^/]+)\/|(^|\/)(setup|conftest|noxfile|test_\w+|\w+_test)\.py$/;
/** What of the project a block can call, file by file. */
export function callsOf(files: readonly PythonFile[], dir?: string): PyCall[] {
  const out: PyCall[] = [];
  for (const f of files) {
    if (!f.path.endsWith('.py') || !f.text || ASIDE.test(f.path) || inside(f.path, dir) === null) continue;
    if (/^if\s+__name__\s*==/m.test(f.text)) out.push({ path: f.path, needs: [] });
    if (!moduleOf(f.path, dir)) continue;
    for (const m of f.text.matchAll(/^(async[ \t]+)?def[ \t]+([A-Za-z]\w*)[ \t]*\(/gm)) {
      const needs: string[] = [];
      let named = false;
      for (const raw of between(f.text, m.index + m[0].length - 1)) {
        const p = raw.replace(/#.*$/gm, '').trim();
        if (p === '*' || (p.startsWith('*') && !p.startsWith('**'))) named = true;
        else if (p && p !== '/' && !p.startsWith('*') && !p.replace(/[=!<>]=/g, '').includes('=')) needs.push((named ? '=' : '') + /^\w+/.exec(p)?.[0]);
      }
      out.push({ path: f.path, fn: m[2]!, needs, ...(m[1] ? { wait: true } : {}) });
    }
  }
  return out;
}

/** The names a call takes from data. */
export const namesOf = (c: PyCall) => (takesData(c) ? [] : c.needs.map((n) => n.replace('=', '')));
/** Written for VNVR: def run(data). */
const takesData = (c: PyCall) => c.fn === 'run' && !c.wait && c.needs.length === 1 && c.needs[0] === 'data';

/** The code of the block that makes this call. */
export function codeFor(c: PyCall, dir?: string): string {
  if (!c.fn) return `from vnvr import script\n\ndef run(data):\n    return script(${JSON.stringify(inside(c.path, dir))})\n`;
  const from = `from ${moduleOf(c.path, dir)} import ${c.fn}`;
  if (takesData(c)) return `${from}\n`;
  const as = c.fn === 'run' ? 'project_run' : c.fn;
  const args = c.needs.map((n) => (n[0] === '=' ? `${n.slice(1)}=data["${n.slice(1)}"]` : `data["${n}"]`)).join(', ');
  const call = `${as}(${args})`;
  return `${c.wait ? 'import asyncio\n' : ''}${from}${as === c.fn ? '' : ` as ${as}`}\n\ndef run(data):\n    return ${c.wait ? `asyncio.run(${call})` : call}\n`;
}

/** The packages chosen before, and those the project asks for. */
export function joinPackages(mine: readonly string[] = [], asked: readonly string[] = []): string[] {
  const name = (s: string) => /^[\w.-]+/.exec(s)![0].toLowerCase().replace(/[-_.]+/g, '-');
  const have = new Set(mine.map(name));
  return [...mine, ...asked.filter((x) => !have.has(name(x)))].slice(0, 30);
}

export interface LineChange {
  kind: '+' | '-' | ' ' | '…';
  s: string;
}
/** What to take out and put in to get from a to b, with two lines around. */
export function lineChanges(a: string, b: string): LineChange[] {
  const x = a.split('\n'), y = b.split('\n');
  let head = 0, tail = 0;
  while (head < x.length && head < y.length && x[head] === y[head]) head++;
  while (tail < x.length - head && tail < y.length - head && x.at(-1 - tail) === y.at(-1 - tail)) tail++;
  const p = x.slice(head, x.length - tail), q = y.slice(head, y.length - tail), mid: LineChange[] = [];
  let i = 0, j = 0;
  if (p.length * q.length <= 4e6) {
    const w = q.length + 1, len = new Uint16Array((p.length + 1) * w);
    for (let m = p.length - 1; m >= 0; m--) for (let n = q.length - 1; n >= 0; n--) len[m * w + n] = p[m] === q[n] ? len[(m + 1) * w + n + 1]! + 1 : Math.max(len[(m + 1) * w + n]!, len[m * w + n + 1]!);
    while (i < p.length && j < q.length) {
      if (p[i] === q[j]) mid.push({ kind: ' ', s: p[i++]! }), j++;
      else if (len[(i + 1) * w + j]! >= len[i * w + j + 1]!) mid.push({ kind: '-', s: p[i++]! });
      else mid.push({ kind: '+', s: q[j++]! });
    }
  }
  while (i < p.length) mid.push({ kind: '-', s: p[i++]! });
  while (j < q.length) mid.push({ kind: '+', s: q[j++]! });
  if (!mid.length) return [];
  const all: LineChange[] = [...x.slice(0, head).map((s) => ({ kind: ' ' as const, s })), ...mid, ...x.slice(x.length - tail).map((s) => ({ kind: ' ' as const, s }))];
  const near = all.map((_, k) => all.slice(Math.max(0, k - 2), k + 3).some((c) => c.kind !== ' ')), out: LineChange[] = [];
  all.forEach((c, k) => {
    if (near[k]) out.push(c);
    else if (out.at(-1)?.kind !== '…') out.push({ kind: '…', s: '' });
  });
  return out;
}

export interface FileChange {
  path: string;
  how: 'new' | 'gone' | 'changed';
  lines: LineChange[];
}
export function fileChanges(a: readonly PythonFile[], b: readonly PythonFile[]): FileChange[] {
  const old = new Map(a.filter((f) => !f.out).map((f) => [f.path, f])), out: FileChange[] = [];
  for (const f of b) {
    if (f.out) continue;
    const o = old.get(f.path);
    old.delete(f.path);
    if (!o) out.push({ path: f.path, how: 'new', lines: (f.text ?? '').split('\n').map((s) => ({ kind: '+', s })) });
    // A file nobody can read shows a change only in its size.
    else if (o.text !== f.text || o.size !== f.size) out.push({ path: f.path, how: 'changed', lines: o.text !== undefined && f.text !== undefined ? lineChanges(o.text, f.text) : [] });
  }
  for (const f of old.values()) out.push({ path: f.path, how: 'gone', lines: [] });
  const py = (c: FileChange) => (c.path.endsWith('.py') ? 0 : 1);
  return out.sort((x, y) => py(x) - py(y) || (x.path < y.path ? -1 : 1));
}
