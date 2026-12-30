import { Buffer } from "buffer/";
export default class FormData {
  constructor() { this.b = "----VNVR" + globalThis.__host.uuid().replace(/-/g, ""); this.p = []; }
  append(name, data, o = {}) {
    const esc = (s) => String(s).replace(/["\r\n]/g, "_");
    this.p.push(Buffer.from(`--${this.b}\r\nContent-Disposition: form-data; name="${esc(name)}"; filename="${esc(o.filename)}"\r\nContent-Type: ${o.contentType}\r\n\r\n`), Buffer.from(data), Buffer.from("\r\n"));
  }
  getHeaders() { return { "content-type": `multipart/form-data; boundary=${this.b}` }; }
  getBuffer() { return Buffer.concat([...this.p, Buffer.from(`--${this.b}--\r\n`)]); }
}
