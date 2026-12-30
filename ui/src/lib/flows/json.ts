// JSON as people write it in a block: values to fill in ({plate}) stand where
// a value may. Says where a mistake is, colours, tidies, and lists the values
// of an answer with the way to each.

export type JsonPart = 'name' | 'text' | 'value' | 'token' | 'mark' | 'bad';
export interface JsonBit {
  kind: JsonPart | '';
  s: string;
}
export type JsonErrorCode = 'empty' | 'quote' | 'value' | 'name' | 'colon' | 'comma' | 'extra_comma' | 'end' | 'after' | 'escape';
export interface JsonError {
  code: JsonErrorCode;
  /** From 1. */
  line: number;
  at: number;
}
interface Lex {
  kind: 'text' | 'value' | 'token' | 'mark' | 'bad' | 'open';
  s: string;
  at: number;
}

const TOKEN = /\{[^\s{}":,][^{}"\n]*\}/y;
const WORD = /[^\s{}[\]:,"]+/y;
const VALUE = /^(true|false|null|-?(0|[1-9]\d*)(\.\d+)?([eE][+-]?\d+)?)$/;

/** Whether what stands between { and } is a value to fill in. */
export type Known = (inside: string) => boolean;
const any: Known = () => true;

function lex(src: string, known: Known): Lex[] {
  const out: Lex[] = [];
  for (let i = 0; i < src.length; ) {
    const c = src[i]!;
    if (/\s/.test(c)) {
      i++;
      continue;
    }
    let s = c, kind: Lex['kind'] = 'mark';
    TOKEN.lastIndex = WORD.lastIndex = i;
    if (c === '"') {
      let j = i + 1;
      while (j < src.length && src[j] !== '"' && src[j] !== '\n') j += src[j] === '\\' ? 2 : 1;
      kind = src[j] === '"' ? 'text' : 'open';
      s = src.slice(i, Math.min(j + (kind === 'text' ? 1 : 0), src.length));
    } else if (c === '{' && TOKEN.test(src) && known(src.slice(i + 1, TOKEN.lastIndex - 1))) {
      s = src.slice(i, TOKEN.lastIndex);
      kind = 'token';
    } else if (!'{}[]:,'.includes(c)) {
      s = WORD.exec(src)?.[0] ?? c;
      kind = VALUE.test(s) ? 'value' : 'bad';
    }
    out.push({ kind, s, at: i });
    i += s.length;
  }
  return out;
}

/** Where it stops being JSON; null when it is JSON. */
export function jsonError(src: string, known = any): JsonError | null {
  const l = lex(src, known);
  const err = (code: JsonErrorCode, at: number): JsonError => ({ code, at, line: src.slice(0, at).split('\n').length });
  if (!l.length) return err('empty', 0);
  const end = src.trimEnd().length;
  const stack: ('{' | '[')[] = [];
  // What may come next.
  let want: 'value' | 'name' | 'colon' | 'comma' | 'first' | 'firstName' = 'value';
  let done = false;
  for (let i = 0; i < l.length; i++) {
    const x = l[i]!;
    if (done) return err('after', x.at);
    if (x.kind === 'open') return err('quote', x.at);
    if (x.kind === 'text') {
      try {
        JSON.parse(x.s);
      } catch {
        return err('escape', x.at);
      }
    }
    const closes = x.kind === 'mark' && (x.s === '}' || x.s === ']');
    if (closes && (want === 'comma' || (want === 'first' && x.s === ']') || (want === 'firstName' && x.s === '}'))) {
      if (stack.pop() !== (x.s === '}' ? '{' : '[')) return err('end', x.at);
      want = 'comma';
      done = !stack.length;
      continue;
    }
    if (closes && (want === 'value' || want === 'name') && l[i - 1]?.s === ',') return err('extra_comma', l[i - 1]!.at);
    if (want === 'name' || want === 'firstName') {
      if (x.kind !== 'text') return err('name', x.at);
      want = 'colon';
    } else if (want === 'colon') {
      if (x.s !== ':') return err('colon', x.at);
      want = 'value';
    } else if (want === 'comma') {
      if (x.s !== ',') return err('comma', x.at);
      want = stack.at(-1) === '{' ? 'name' : 'value';
    } else if (x.kind === 'mark') {
      if (x.s !== '{' && x.s !== '[') return err('value', x.at);
      stack.push(x.s);
      want = x.s === '{' ? 'firstName' : 'first';
    } else {
      if (x.kind === 'bad') return err('value', x.at);
      want = 'comma';
      done = !stack.length;
    }
  }
  return done ? null : err('end', end);
}

/** The text in coloured pieces; joined they are the text again. */
export function jsonBits(src: string, known = any): JsonBit[] {
  const out: JsonBit[] = [];
  let at = 0;
  const l = lex(src, known);
  l.forEach((x, i) => {
    if (x.at > at) out.push({ kind: '', s: src.slice(at, x.at) });
    at = x.at + x.s.length;
    if (x.kind !== 'text') return void out.push({ kind: x.kind === 'open' ? 'bad' : x.kind, s: x.s });
    const kind = l[i + 1]?.s === ':' ? 'name' : 'text';
    // {plate} inside a text shows as one, too.
    for (const s of x.s.split(/(\{[^\s{}":,][^{}"\n]*\})/)) if (s) out.push({ kind: /^\{.+\}$/.test(s) && known(s.slice(1, -1)) ? 'token' : kind, s });
  });
  if (at < src.length) out.push({ kind: '', s: src.slice(at) });
  return out;
}

/** Set out in lines of their own; as it was while it is not JSON. */
export function tidyJson(src: string, known = any): string {
  if (jsonError(src, known)) return src;
  let out = '', deep = 0;
  const l = lex(src, known), nl = () => `\n${'  '.repeat(deep)}`;
  l.forEach((x, i) => {
    const s = x.kind === 'mark' ? x.s : '', next = l[i + 1]?.s;
    if (s === '{' || s === '[') {
      out += s;
      deep++;
      if (next !== '}' && next !== ']') out += nl();
    } else if (s === '}' || s === ']') {
      deep--;
      if (!'{['.includes(l[i - 1]!.s)) out += nl();
      out += s;
    } else if (s === ',') out += s + nl();
    else if (s === ':') out += ': ';
    else out += x.s;
  });
  return out;
}

/** One line of an answer. */
export interface JsonRow {
  /** "data.0.name" */
  path: string;
  name: string;
  deep: number;
  /** A list or an object shows how many it holds. */
  count?: number;
  list?: boolean;
  value?: string;
}
export const MAX_ROWS = 300;

/** The values of an answer in lines, at most MAX_ROWS; null when it is no JSON object or list. */
export function jsonRows(src: string): JsonRow[] | null {
  let v: unknown;
  try {
    v = JSON.parse(src);
  } catch {
    return null;
  }
  if (!v || typeof v !== 'object') return null;
  const out: JsonRow[] = [];
  const walk = (x: object, path: string, deep: number) => {
    for (const [k, y] of Object.entries(x)) {
      if (out.length >= MAX_ROWS) return;
      const p = path ? `${path}.${k}` : k, row = { path: p, name: k, deep };
      if (y && typeof y === 'object') {
        out.push({ ...row, count: Object.keys(y).length, list: Array.isArray(y) });
        walk(y, p, deep + 1);
      } else out.push({ ...row, value: JSON.stringify(y) });
    }
  };
  walk(v, '', 0);
  return out;
}
/** A path the core reads as one inside {…}. */
export const goodPath = (p: string) => p.length > 0 && p.length <= 200 && !/[{}"\\\r\n]/.test(p);
