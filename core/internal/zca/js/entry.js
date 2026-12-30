// The part of zca-js that VNVR uses, as functions the Go host calls. Each one
// returns a promise of plain JSON data.
import "./globals.js";
import { Buffer } from "buffer/";
import { LoginQRCallbackEventType as QR, ThreadType, Zalo } from "zca-js";

const options = { checkUpdate: false, logging: false, selfListen: false };
let api = null;

const session = () => {
  const c = api.getContext();
  // Without the times of use, so that a session nothing changed in stays the same text.
  const cookie = c.cookie.toJSON().cookies.map(({ creation, lastAccessed, ...rest }) => rest);
  return JSON.stringify({ cookie, imei: c.imei, userAgent: c.userAgent, language: c.language });
};
const me = () => ({ id: String(api.getOwnId()), session: session() });

globalThis.__zca = {
  // tell(kind, a, b): "qr" (PNG in base64), "scanned" (name, avatar), "expired", "declined".
  async signIn(tell) {
    let name = "", fail;
    const stop = new Promise((_, no) => (fail = no));
    const run = new Zalo(options).loginQR({ language: "vi" }, (e) => {
      if (e.type === QR.QRCodeGenerated) tell("qr", e.data.image, "");
      else if (e.type === QR.QRCodeScanned) tell("scanned", (name = e.data.display_name ?? ""), e.data.avatar ?? "");
      else if (e.type === QR.QRCodeExpired) fail(new Error("vnvr:expired"));
      else if (e.type === QR.QRCodeDeclined) fail(new Error("vnvr:declined"));
    });
    api = await Promise.race([run, stop]);
    return { ...me(), name };
  },
  async open(saved) {
    api = await new Zalo(options).login(JSON.parse(saved));
    return me();
  },
  async threads() {
    const out = [];
    const friends = (await api.getAllFriends()) ?? [];
    for (const f of friends) out.push({ id: String(f.userId), name: f.displayName || f.zaloName || String(f.userId), group: false });
    const ids = Object.keys((await api.getAllGroups())?.gridVerMap ?? {});
    for (let i = 0; i < ids.length; i += 50) {
      const got = (await api.getGroupInfo(ids.slice(i, i + 50)))?.gridInfoMap ?? {};
      for (const id of Object.keys(got)) out.push({ id, name: got[id].name || id, group: true });
    }
    return out;
  },
  async send(id, group, text, jpg, width, height) {
    const msg = { msg: text };
    if (jpg) {
      const data = Buffer.from(jpg);
      msg.attachments = [{ data, filename: "camera.jpg", metadata: { totalSize: data.length, width, height } }];
    }
    await api.sendMessage(msg, id, group ? ThreadType.Group : ThreadType.User);
    return { session: session() };
  },
  async signOut() {
    await api.logout();
    return {};
  },
};
