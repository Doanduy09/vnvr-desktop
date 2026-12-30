// The code of a Python block: colours, what the core takes, and what in it a
// person should look at before saying yes. The signs help reading; the sandbox
// of the core is what keeps the code away from everything.
import type { FlowCfg, PythonFile } from '../../core/types.ts';

export const MAX_CODE = 50000;
/** As in the core (pybox): a name with versions, no address or option. */
export const PACKAGE = /^[A-Za-z0-9]([A-Za-z0-9._-]{0,80}[A-Za-z0-9])?(\[[A-Za-z0-9,._-]{1,80}\])?((==|>=|<=|~=|!=|<|>)[A-Za-z0-9.*+!_-]{1,40}(,(==|>=|<=|~=|!=|<|>)[A-Za-z0-9.*+!_-]{1,40})*)?$/;
export const HOST = /^(\*|([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{0,61}[a-z0-9])$/;

/** Words of a list as typed; a comma inside versions stays: "a>=1,<2". */
export const readList = (s: string) => [...new Set(s.split(/[\s;]+|,(?![<>=~!])/).filter(Boolean))].slice(0, 30);
/** "https://Example.com/x" is example.com. */
export const readHosts = (s: string) => [...new Set(readList(s).map((x) => x.toLowerCase().replace(/^[a-z]+:\/\//, '').replace(/^\*\./, '').replace(/[/:?#].*$/, '')).filter((x) => x && x !== '*'))];

export interface PyBit {
  kind: '' | 'text' | 'note' | 'word' | 'num' | 'name';
  s: string;
}
const LEX = /(#[^\n]*)|([rbfuRBFU]{0,2}(?:"""[\s\S]*?(?:"""|$)|'{3}[\s\S]*?(?:'{3}|$)|"(?:\\.|[^"\\\n])*"?|'(?:\\.|[^'\\\n])*'?))|\b(def|class)(\s+)(\w+)|\b(False|None|True|and|as|assert|async|await|break|class|continue|def|del|elif|else|except|finally|for|from|global|if|import|in|is|lambda|nonlocal|not|or|pass|raise|return|try|while|with|yield)\b|\b(\d[\w.]*)\b/g;
export function pyBits(src: string): PyBit[] {
  const out: PyBit[] = [];
  let at = 0;
  for (const m of src.matchAll(LEX)) {
    if (m.index > at) out.push({ kind: '', s: src.slice(at, m.index) });
    at = m.index + m[0].length;
    if (m[1]) out.push({ kind: 'note', s: m[1] });
    else if (m[2]) out.push({ kind: 'text', s: m[2] });
    else if (m[3]) out.push({ kind: 'word', s: m[3] }, { kind: '', s: m[4]! }, { kind: 'name', s: m[5]! });
    else out.push({ kind: m[6] ? 'word' : 'num', s: m[0] });
  }
  if (at < src.length) out.push({ kind: '', s: src.slice(at) });
  return out;
}

export type PySign = 'hidden' | 'packed' | 'made' | 'programs' | 'private' | 'sites' | 'any_site' | 'picture';
export interface PyFound {
  sign: PySign;
  /** Lines from 1, the first few. */
  lines: number[];
  /** Places in the files of a project, the first few: "news/top.py:12". */
  places?: string[];
  what?: string[];
}
const SIGNS: [PySign, RegExp][] = [
  // Characters nobody sees, or that turn the reading direction.
  ['hidden', /[\u00ad\u200b-\u200f\u202a-\u202e\u2060-\u2069\ufeff]/],
  ['packed', /[A-Za-z0-9+/=]{160,}|(\\x[0-9a-fA-F]{2}){16,}|(\\u[0-9a-fA-F]{4}){16,}/],
  ['made', /\b(exec|eval|compile|__import__)\s*\(|\b(marshal|pickle|dill|importlib|runpy)\b|\bgetattr\s*\(\s*__builtins__/],
  ['programs', /\b(subprocess|ctypes|cffi|pty)\b|\bos\s*\.\s*(system|popen|exec\w*|spawn\w*|fork)\b/],
  ['private', /\.ssh\b|\.aws\b|keychain|Application Support|\/etc\/|core\.sock|\bcookies?\.sqlite|Login Data|wallet/i],
];
/** Sites named in the code. */
export const sitesIn = (code: string) => [...new Set([...code.matchAll(/https?:\/\/([a-z0-9.-]+\.[a-z]{2,})/gi)].map((m) => m[1]!.toLowerCase()))];
export const allows = (hosts: readonly string[], site: string) => hosts.some((h) => h === '*' || site === h || site.endsWith(`.${h}`));

/** What a person should look at, the gravest first. files: those of its project. */
export function look(c: FlowCfg, files: readonly PythonFile[] = []): PyFound[] {
  const code = c.code ?? '', lines = code.split('\n'), out: PyFound[] = [];
  for (const [sign, re] of SIGNS) {
    const l = lines.flatMap((s, i) => (re.test(s) ? [i + 1] : []));
    const places: string[] = [];
    for (const f of files) {
      if (!f.path.endsWith('.py') || !f.text || !re.test(f.text)) continue;
      f.text.split('\n').forEach((s, i) => places.length < 6 && re.test(s) && places.push(`${f.path}:${i + 1}`));
    }
    if (l.length || places.length) out.push({ sign, lines: l.slice(0, 5), ...(places.length ? { places } : {}) });
  }
  if (!c.internet) return out;
  if (c.hosts?.includes('*')) out.push({ sign: 'any_site', lines: [] });
  else {
    const other = [...new Set([code, ...files.filter((f) => f.path.endsWith('.py')).map((f) => f.text ?? '')].flatMap(sitesIn))].filter((x) => !allows(c.hosts ?? [], x));
    if (other.length) out.push({ sign: 'sites', lines: [], what: other.slice(0, 8) });
  }
  if (c.picture) out.push({ sign: 'picture', lines: [] });
  return out;
}
export const grave = (f: PyFound) => ['hidden', 'packed', 'made', 'private'].includes(f.sign);
