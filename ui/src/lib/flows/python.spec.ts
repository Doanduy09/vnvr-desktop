import { describe, expect, it } from 'vitest';
import type { Flow, FlowCfg } from '../../core/types.ts';
import { defaultsOf } from './blocks.ts';
import { build, problems, sendsOf, sourceOf } from './graph.ts';
import { HOST, PACKAGE, allows, grave, look, pyBits, readHosts, readList } from './python.ts';
import { readShared, shareText } from './share.ts';

const signs = (c: FlowCfg) => look(c).map((f) => f.sign);

describe('a Python block', () => {
  it('colours without losing a letter', () => {
    const src = 'def run(data):  # hi\n  x = f"a{1}" + \'\'\'b\nc\'\'\' if 12 else None\n';
    expect(pyBits(src).map((b) => b.s).join('')).toBe(src);
    expect(pyBits(src).filter((b) => b.kind === 'name').map((b) => b.s)).toEqual(['run']);
  });
  it('reads packages and sites as people write them', () => {
    expect(readList('requests, numpy>=1,<3  bs4')).toEqual(['requests', 'numpy>=1,<3', 'bs4']);
    expect(['requests', 'a[b]==1.*', '--index-url=x', 'git+https://x', '../x'].map((x) => PACKAGE.test(x))).toEqual([true, true, false, false, false]);
    expect(readHosts('https://API.example.com/v1?x, *.a.vn')).toEqual(['api.example.com', 'a.vn']);
    expect(['a.vn', '*', '10.0.0.1', 'localhost'].map((x) => HOST.test(x))).toEqual([true, true, false, false]);
    expect([allows(['a.vn'], 'x.a.vn'), allows(['a.vn'], 'xa.vn')]).toEqual([true, false]);
  });
  it('points at what harmful code tends to do', () => {
    expect(signs(defaultsOf('python'))).toEqual([]);
    expect(signs({ code: 'import json\nx = evaluate(1)\nre.compile_all' })).toEqual([]);
    expect(look({ code: `a = 1\nexec(b64decode("${'QUJD'.repeat(50)}"))` })).toEqual([{ sign: 'packed', lines: [2] }, { sign: 'made', lines: [2] }]);
    expect(signs({ code: 'x = "\u202e"' })).toEqual(['hidden']);
    expect(signs({ code: 'os.system("ls")\nopen("~/.ssh/id")' })).toEqual(['programs', 'private']);
    expect(look({ code: 'get("https://a.vn/x"); get("http://evil.com/y")', internet: true, hosts: ['a.vn'] })).toEqual([{ sign: 'sites', lines: [], what: ['evil.com'] }]);
    expect(signs({ code: '', internet: true, hosts: ['*'], picture: true })).toEqual(['any_site', 'picture']);
    expect(look({ code: 'eval(x)' }).some(grave)).toBe(true);
  });
  it('is shared without what was typed as a value, and with a key of its own', () => {
    const f = build('x', 'workflow', {}, ['clock', {}, ['python', { ...defaultsOf('python'), fields: [{ name: 'token', value: 'secret' }, { name: 'c', value: '{camera}' }], packages: ['requests'], internet: true, hosts: ['a.vn'] }, { yes: ['cond', { left: 'reply', op: 'filled' }] }]], defaultsOf);
    const py = (x: Flow) => x.nodes.find((n) => n.type === 'python')!, text = shareText(f);
    expect(text).not.toContain('secret');
    expect(text).not.toContain(py(f).cfg.key);
    const back = readShared(text) as Flow;
    expect(py(back).cfg).toMatchObject({ code: py(f).cfg.code, packages: ['requests'], hosts: ['a.vn'], fields: [{ name: 'token', value: '' }, { name: 'c', value: '{camera}' }] });
    expect(py(back).cfg.key).not.toBe(py(f).cfg.key);
    expect(readShared(text.replace('"requests"', '"--index-url=http://x"'))).toBe('broken');
    expect(sourceOf(f, f.nodes.find((n) => n.type === 'cond')!.id, 'reply')).toBe(py(f).id);
    expect(sendsOf(f)).toHaveLength(1);
    py(f).cfg.hosts = undefined;
    expect(problems(f)).toContainEqual({ node: py(f).id, code: 'empty', field: 'hosts' });
  });
});
