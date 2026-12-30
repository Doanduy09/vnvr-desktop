import { describe, expect, it } from 'vitest';
import { jsonBits, jsonError, jsonRows, tidyJson } from './json.ts';
import { isToken, shown, stored } from './blocks.ts';
import { badJson, build, sourceOf, tokensIn } from './graph.ts';
import { defaultsOf } from './blocks.ts';

const code = (s: string) => {
  const e = jsonError(s, isToken);
  return e ? `${e.code}@${e.line}` : 'ok';
};

describe('JSON in a block', () => {
  it('says what is wrong and in which line', () => {
    for (const [s, want] of [
      ['{"a": 1}', 'ok'], ['[]', 'ok'], ['{}', 'ok'], ['"x"', 'ok'], ['{"a": {plate}, "b": "{reply.x.0}"}', 'ok'], ['{"a": [{reply.l}, null, -1.5e3]}', 'ok'],
      ['', 'empty@1'], ['{\n"a": 1,\n}', 'extra_comma@2'], ['{\n"a": 1\n"b": 2}', 'comma@3'], ['{"a" 1}', 'colon@1'], ['{a: 1}', 'name@1'], ['{"a": An}', 'value@1'],
      ['{"a": "An}', 'quote@1'], ['{"a": 1', 'end@1'], ['{"a": [1}', 'end@1'], ['{} {}', 'after@1'], ['{"a": "\\x"}', 'escape@1'], ['{"a": 01}', 'value@1'], ['{"a": }', 'value@1'], ['{"a": {nothing}}', 'name@1'],
    ] as const) expect(code(s), s).toBe(want);
  });
  it('agrees with JSON.parse', () => {
    const parts = ['{', '}', '[', ']', ',', ':', '"a"', '1', 'true', ' '];
    let seed = 7;
    const next = () => (seed = (seed * 48271) % 2147483647);
    for (let i = 0; i < 20000; i++) {
      const s = Array.from({ length: 1 + (next() % 7) }, () => parts[next() % parts.length]).join('');
      let ok = true;
      try {
        JSON.parse(s);
      } catch {
        ok = false;
      }
      expect(jsonError(s, isToken) === null, s).toBe(ok);
    }
  });
  it('tidies without changing anything, values to fill in included', () => {
    const s = '{"a":{reply.n},"b":[1,{"c":"x, {plate}: y"}],"d":{},"e":[]}', out = tidyJson(s, isToken);
    expect(out).toBe('{\n  "a": {reply.n},\n  "b": [\n    1,\n    {\n      "c": "x, {plate}: y"\n    }\n  ],\n  "d": {},\n  "e": []\n}');
    expect(tidyJson(out, isToken)).toBe(out);
    expect(tidyJson('{"a":', isToken)).toBe('{"a":');
    for (const x of [s, out, '{"a": "un', 'x {']) expect(jsonBits(x, isToken).map((b) => b.s).join('')).toBe(x);
  });
  it('lists the values of an answer with the way to each', () => {
    expect(jsonRows('{"ok":false,"l":[{"n":1}]}')?.map((r) => [r.path, r.value ?? r.count])).toEqual([['ok', 'false'], ['l', 1], ['l.0', 1], ['l.0.n', '1']]);
    expect(jsonRows('"x"')).toBeNull();
    expect(jsonRows('<html>')).toBeNull();
  });
  it('keeps a value inside an answer through the shown text', () => {
    const s = '{"a": {reply.data.0.name}, "b": "{data.door}"}';
    expect(shown(s)).not.toContain('{reply.');
    expect(stored(shown(s))).toBe(s);
    expect(tokensIn(s)).toEqual(['reply', 'data']);
    expect(code(shown(s))).toBe('ok');
    expect(badJson({ type: 'http', cfg: { method: 'POST', body: 'json', raw: s } })).toBe(false);
  });
  it('takes the nearest block before that called', () => {
    const f = build('x', 'workflow', {}, ['call', {}, ['http', { url: 'http://a' }, { yes: ['http', { url: 'http://b' }, { no: ['notice', { text: 'x' }] }] }]], defaultsOf);
    const id = (u: string) => f.nodes.find((n) => n.cfg.url === u)!.id, last = f.nodes.find((n) => n.type === 'notice')!.id;
    expect([sourceOf(f, last, 'reply'), sourceOf(f, id('http://b'), 'reply'), sourceOf(f, id('http://a'), 'reply')]).toEqual([id('http://b'), id('http://a'), undefined]);
    expect(sourceOf(f, last, 'data')).toBe(f.nodes.find((n) => n.type === 'call')!.id);
  });
});
