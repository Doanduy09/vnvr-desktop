// Class names of a model, from what people have: lines of text, or the
// data.yaml a training tool writes.

const unquote = (s: string): string => {
  const x = s.trim();
  const q = x[0];
  if ((q === "'" || q === '"') && x.endsWith(q) && x.length > 1) return x.slice(1, -1).trim();
  return x.replace(/\s+#.*$/, '').trim();
};

/** Splits at commas outside quotes. */
function items(s: string): string[] {
  const out: string[] = [];
  let cur = '';
  let q = '';
  for (const c of s) {
    if (q) q = c === q ? '' : q;
    else if ((c === "'" || c === '"') && !cur.replace(/^\s*\d+\s*:/, '').trim()) q = c;
    if (c === ',' && !q) {
      out.push(cur);
      cur = '';
    } else cur += c;
  }
  out.push(cur);
  return out.filter((x) => x.trim());
}

/** The names in order: of a YAML file's "names", else one a line. */
export function parseLabels(text: string): string[] {
  const src = text.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n');
  const at = src.match(/^names[ \t]*:[ \t]*(.*)$/m);
  if (!at) return src.split('\n').map((x) => x.trim()).filter(Boolean);
  const rest = src.slice(at.index! + at[0].length);
  const inline = at[1]!.trim();
  let rows: string[];
  if (inline.startsWith('[') || inline.startsWith('{')) {
    const close = inline[0] === '[' ? ']' : '}';
    const all = inline + rest;
    const end = all.indexOf(close);
    rows = items(all.slice(1, end < 0 ? undefined : end).replace(/\n/g, ' '));
  } else {
    rows = [];
    for (const l of rest.split('\n').slice(1)) {
      if (!l.trim() || /^\s*#/.test(l)) continue;
      if (!/^(\s+\S|-\s)/.test(l)) break; // the next key
      rows.push(l.trim().replace(/^-\s+/, ''));
    }
  }
  const keyed = rows.map((r) => r.trim().match(/^['"]?(\d+)['"]?\s*:\s*(.*)$/));
  if (rows.length && keyed.every(Boolean)) return keyed.map((m) => ({ n: Number(m![1]), v: unquote(m![2]!) })).sort((a, b) => a.n - b.n).map((x) => x.v).filter(Boolean);
  return rows.map(unquote).filter(Boolean);
}
