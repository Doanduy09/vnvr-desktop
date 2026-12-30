import { Buffer } from "buffer/";
const g = globalThis;
g.global = g;
g.Buffer = Buffer;

const enc = (s) => encodeURIComponent(s).replace(/[!'()~]/g, (c) => "%" + c.charCodeAt(0).toString(16).toUpperCase()).replace(/%20/g, "+");
const dec = (s) => decodeURIComponent(s.replace(/\+/g, " "));
class URLSearchParams {
  constructor(i) {
    this.l = [];
    if (typeof i === "string") for (const p of i.replace(/^\?/, "").split("&")) { if (p) { const n = p.indexOf("="); this.l.push(n < 0 ? [dec(p), ""] : [dec(p.slice(0, n)), dec(p.slice(n + 1))]); } }
    else if (i) for (const k of Object.keys(i)) this.append(k, i[k]);
  }
  append(k, v) { this.l.push([String(k), String(v)]); }
  has(k) { return this.l.some((e) => e[0] === k); }
  get(k) { const e = this.l.find((e) => e[0] === k); return e ? e[1] : null; }
  set(k, v) { const e = this.l.find((e) => e[0] === k); if (e) e[1] = String(v); else this.append(k, v); }
  toString() { return this.l.map((e) => enc(e[0]) + "=" + enc(e[1])).join("&"); }
}
class URL {
  constructor(u, base) {
    const p = g.__host.url(String(u), base ? String(base) : "");
    if (!p) throw new TypeError("Invalid URL");
    this.protocol = p.protocol; this.host = p.host; this.hostname = p.hostname; this.pathname = p.pathname;
    this.searchParams = new URLSearchParams(p.search);
  }
  get origin() { return this.protocol + "//" + this.host; }
  get search() { const s = this.searchParams.toString(); return s && "?" + s; }
  get href() { return this.origin + this.pathname + this.search; }
  toString() { return this.href; }
}
g.URL = URL;
g.URLSearchParams = URLSearchParams;
g.TextDecoder ??= class { decode(d) { return Buffer.from(d).toString("utf8"); } };
g.TextEncoder ??= class { encode(s) { return new Uint8Array(Buffer.from(s)); } };
class Headers {
  constructor(i) { this.m = new Map(); if (i instanceof Headers) i.m.forEach((v, k) => this.m.set(k, [...v])); else if (i) for (const k of Object.keys(i)) this.set(k, i[k]); }
  set(k, v) { this.m.set(k.toLowerCase(), [String(v)]); }
  append(k, v) { const l = k.toLowerCase(); this.m.set(l, [...(this.m.get(l) ?? []), String(v)]); }
  get(k) { const v = this.m.get(k.toLowerCase()); return v ? v.join(", ") : null; }
  getSetCookie() { return this.m.get("set-cookie") ?? []; }
}
g.Headers ??= Headers;
g.AbortController ??= class { constructor() { const s = { aborted: false, l: [] }; this.signal = s; } abort() { const s = this.signal; if (s.aborted) return; s.aborted = true; s.l.splice(0).forEach((f) => f()); } };
g.fetch = (url, o = {}) => new Promise((ok, no) => {
  const hs = o.headers instanceof Headers ? o.headers : new Headers(o.headers);
  const flat = {}; hs.m.forEach((v, k) => (flat[k] = v.join(", ")));
  let body = null;
  if (o.body != null) { const b = typeof o.body === "object" && !(o.body instanceof Uint8Array) ? Buffer.from(o.body.toString()) : Buffer.from(o.body); body = b.buffer.slice(b.byteOffset, b.byteOffset + b.length); }
  const stop = g.__host.fetch(String(url), o.method ?? "GET", flat, body, (err, st, pairs, ab, text) => {
    if (err) return no(Object.assign(new Error(err), { network: true }));
    const headers = new Headers(); for (const [k, v] of pairs) headers.append(k, v);
    ok({ status: st, ok: st >= 200 && st < 300, statusText: String(st), headers, text: async () => text(), json: async () => JSON.parse(text()), arrayBuffer: async () => ab() });
  });
  if (o.signal) o.signal.aborted ? stop() : o.signal.l.push(stop);
});
