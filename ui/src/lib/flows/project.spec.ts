import { describe, expect, it } from 'vitest';
import type { Flow, FlowCfg, PythonFile } from '../../core/types.ts';
import { callsOf, codeFor, fileChanges, goodRepo, joinPackages, lineChanges, namesOf, repoLink } from './project.ts';
import { look } from './python.ts';
import { readShared, shareText } from './share.ts';

const file = (path: string, text: string): PythonFile => ({ path, text, size: text.length });
const repo = { name: 'an/news', commit: 'a'.repeat(40), sum: 'b'.repeat(64) };

describe('a project from GitHub', () => {
  it('takes only what the core takes', () => {
    expect(goodRepo(repo)).toBe(true);
    expect(goodRepo({ ...repo, ref: 'feature/x', dir: 'a b/c' })).toBe(true);
    for (const x of [null, 'an/news', { ...repo, name: 'an/..' }, { ...repo, commit: 'main' }, { ...repo, dir: '../x' }, { ...repo, dir: '/x' }, { ...repo, ref: '../x' }, { ...repo, url: 'x' }, { ...repo, name: undefined }]) expect(goodRepo(x), JSON.stringify(x)).toBe(false);
    expect(repoLink({ ...repo, ref: 'dev', dir: 'a b' })).toBe('https://github.com/an/news/tree/dev/a%20b');
    expect(repoLink(repo)).toBe('https://github.com/an/news');
    expect(repoLink({ ...repo, dir: 'x' })).toBe('https://github.com/an/news/tree/HEAD/x');
  });
  it('finds what can be called and writes the call', () => {
    const files = [
      file('src/news/top.py', 'def top(city: str, n=(1, 2), *,\n        lang: "a,b", unit="c"):  # x\n  pass\nasync def load(url, **kw): pass\n  def inner(): pass\ndef _own(): pass\n'),
      file('cli.py', 'if __name__ == "__main__":\n  pass\n'),
      file('plug.py', 'def run(data): return 1\ndef other(): pass\n'),
      file('tests/test_x.py', 'def test_x(): pass'), file('my-tool.py', 'def f(): pass'), file('setup.py', 'def f(): pass'),
    ];
    const l = callsOf(files);
    expect(l.map((c) => `${c.path}:${c.fn ?? ''}(${c.needs.join()})`)).toEqual(['src/news/top.py:top(city,=lang)', 'src/news/top.py:load(url)', 'cli.py:()', 'plug.py:run(data)', 'plug.py:other()']);
    expect(codeFor(l[0]!)).toBe('from news.top import top\n\ndef run(data):\n    return top(data["city"], lang=data["lang"])\n');
    expect(namesOf(l[0]!)).toEqual(['city', 'lang']);
    expect(codeFor(l[1]!)).toContain('return asyncio.run(load(data["url"]))');
    expect(codeFor(l[2]!)).toContain('script("cli.py")');
    expect([codeFor(l[3]!), namesOf(l[3]!)]).toEqual(['from plug import run\n', []]);
    const deep = callsOf([file('a/b/c.py', 'def run(): pass'), file('a/x.py', 'def f(): pass')], 'a/b');
    expect(deep).toHaveLength(1);
    expect(codeFor(deep[0]!, 'a/b')).toBe('from c import run as project_run\n\ndef run(data):\n    return project_run()\n');
  });
  it('adds packages without asking for one twice', () => {
    expect(joinPackages(['Beautiful_Soup4==4.1'], ['beautiful-soup4', 'requests>=2'])).toEqual(['Beautiful_Soup4==4.1', 'requests>=2']);
  });
  it('points at signs in every file of code', () => {
    const c: FlowCfg = { code: 'from a import f', internet: true, hosts: ['a.vn'] };
    expect(look(c, [file('a.py', 'x = 1\neval(x)\nget("https://evil.com")'), file('README.md', 'eval(x)')])).toEqual([{ sign: 'made', lines: [], places: ['a.py:2'] }, { sign: 'sites', lines: [], what: ['evil.com'] }]);
  });
  it('shows what changed', () => {
    const show = (a: string, b: string) => lineChanges(a, b).map((c) => c.kind + c.s).join('|');
    expect(show('1\n2\n3\n4\n5\n6', '1\n2\n3\nx\n5\n6')).toBe('…| 2| 3|-4|+x| 5| 6');
    expect(show('a', 'a')).toBe('');
    expect(show('a\nb', 'b\nc')).toBe('-a| b|+c');
    const l = fileChanges([file('a.py', '1'), file('b.md', 'x'), file('c.py', '1')], [file('a.py', '2'), file('b.md', 'x'), file('d.txt', 'n')]);
    expect(l.map((f) => `${f.how} ${f.path}`)).toEqual(['changed a.py', 'gone c.py', 'new d.txt']);
  });
});

describe('sharing a block with a project', () => {
  const text = (r: unknown) => JSON.stringify({ vnvr: 'scenario', version: 1, name: 'x', nodes: [{ id: 's', type: 'start', x: 0, y: 0, cfg: {} }, { id: 'p', type: 'python', x: 0, y: 0, cfg: { code: 'x', repo: r } }], edges: [] });
  it('keeps the commit and refuses what is not one', () => {
    const f = readShared(text(repo)) as Flow;
    expect(f.nodes[1]!.cfg.repo).toEqual(repo);
    expect(shareText(f)).toContain(repo.sum);
    expect(readShared(text({ ...repo, commit: 'main' }))).toBe('broken');
  });
});
