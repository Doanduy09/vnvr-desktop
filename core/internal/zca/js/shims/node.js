// What zca-js needs of Node, given by the Go host (globalThis.__host).
import { Buffer } from "buffer/";
const h = globalThis.__host;
const hex = (ab) => Buffer.from(ab).toString("hex");
const u8 = (d) => { const b = typeof d === "string" ? Buffer.from(d) : Buffer.from(d); return b.buffer.slice(b.byteOffset, b.byteOffset + b.length); };
const none = () => { throw new Error("not available in VNVR"); };
export const randomBytes = (n) => Buffer.from(h.random(n));
export const randomUUID = () => h.uuid();
export const createHash = () => { const parts = []; const o = { update: (d) => (parts.push(Buffer.from(d)), o), digest: () => hex(h.md5(u8(Buffer.concat(parts)))) }; return o; };
export const subtle = {};
export const basename = (p) => p.split(/[\\/]/).pop();
export const extname = (p) => { const b = basename(p), i = b.lastIndexOf("."); return i > 0 ? b.slice(i) : ""; };
export const existsSync = () => false;
export const promises = { stat: none, readFile: none, writeFile: none };
export const readFile = none, writeFile = none, stat = none;
export default { zstdDecompressSync: none, zstdDecompress: none, inflateSync: none, randomBytes, randomUUID, createHash, subtle, basename, extname, existsSync, promises, readFile, writeFile, stat };
