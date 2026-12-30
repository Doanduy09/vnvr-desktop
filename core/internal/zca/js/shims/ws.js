// VNVR only sends: it never listens, so an open Zalo Web is not disconnected.
export default class WebSocket { constructor() { throw new Error("listening is off in VNVR"); } }
