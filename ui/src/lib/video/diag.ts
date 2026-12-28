// Where a video that does not show is held up, and the report a user can copy
// and send. The report is for the VNVR team: plain English, and it holds no
// address, name or password.

/** The steps of opening a video, in order. */
export type VideoStep =
  | 'service' // live.open: the VNVR service opens the stream
  | 'gateway' // the WebSocket to the video gateway on this computer
  | 'format' // the camera's format (the MSE mime type)
  | 'data' // video data
  | 'keyframe' // a picture that can be decoded on its own
  | 'decode' // the first decoded picture
  | 'screen'; // decoded, but not on screen

/** Waiting this long without a picture offers the report. */
export const STUCK_MS = 15_000;
/** Failures kept for the report. */
export const HISTORY = 8;

/** The graphics adapter: what decodes and draws the picture. */
export function graphics(): string {
  const gl = document.createElement('canvas').getContext('webgl');
  if (!gl) return 'no WebGL';
  const info = gl.getExtension('WEBGL_debug_renderer_info');
  const name = String(gl.getParameter(info ? info.UNMASKED_RENDERER_WEBGL : gl.RENDERER));
  gl.getExtension('WEBGL_lose_context')?.loseContext();
  return name;
}

/** Takes addresses out of an error from the player or the video engine. */
export function scrub(text: string): string {
  return text
    .replace(/\b[a-z][a-z0-9+.-]*:\/\/[^\s"']+/gi, '<url>')
    // Not the camera: a tunnel's end on this computer.
    .replace(/(?<![\w./])127(?:\.\d{1,3}){3}(?::\d+)?/g, '<this computer>')
    .replace(/(?<![\w./])(?:\d{1,3}\.){3}\d{1,3}(?::\d+)?/g, '<ip>');
}

/**
 * The port on which the camera turned the video connection away, else 0. The
 * device answers on the network, so waiting does not help: RTSP is off, or on
 * another port. Loopback is a tunnel's end, not the camera.
 */
export function refusedPort(error: string): number {
  const m = error.match(/streams: dial tcp (\S+):(\d+): .*refused/);
  return m && !/^(127\.|\[::1\])/.test(m[1]!) ? Number(m[2]) : 0;
}

/** This many failures in a row without an answer: the tile says so. */
export const SILENT_TRIES = 3;

/**
 * Whether the device took, or should have taken, the video connection and then
 * sent nothing or hung up. It is busy, out of connections or badly reached:
 * this computer's decoder has nothing to do with it.
 */
export function sentNothing(error: string): boolean {
  return /streams: (?:(?:read|write) tcp |dial tcp .*(?:timeout|timed out|did not properly respond|unreachable|no route)|(?:unexpected )?EOF)/.test(error);
}

/** How this computer reaches the device, without saying where it is. */
export function route(d: { host: string; link?: string; remote?: unknown } | undefined): string {
  if (!d) return 'not known';
  if (d.remote) return 'through a Hub';
  if (d.link) return `vendor P2P (${d.link})`;
  const ip = d.host.match(/^(\d{1,3})\.(\d{1,3})\.\d{1,3}\.\d{1,3}$/);
  if (!ip) return /^[\da-f:[\]]*:[\da-f:[\]]*$/i.test(d.host) ? 'direct, IPv6 address' : 'direct, host name';
  const [a, b] = [Number(ip[1]), Number(ip[2])];
  if (a === 127) return 'direct, this computer';
  if (a === 100 && b >= 64 && b < 128) return 'direct, VPN or carrier address';
  const local = a === 10 || (a === 172 && b >= 16 && b < 32) || (a === 192 && b === 168) || (a === 169 && b === 254);
  return local ? 'direct, local network' : 'direct, internet address';
}

export interface Facts {
  version: string;
  userAgent: string;
  gpu: string;
  codecs: string;
  /** route() */
  connection: string;
  stream: string;
  codec: string;
  /** The core converts the H.265 to H.264. */
  converted?: boolean;
  /** Shown as JPEG pictures (compatibility mode). */
  compat?: boolean;
  /** The user's choice of decoding; 'auto' without one. */
  chosen?: string;
  playback: boolean;
  step: VideoStep;
  status: string;
  attempts: number;
  seconds: number;
  player: string;
  video: string;
  history: string[];
}

export function videoReport(f: Facts): string {
  return scrub(
    [
      `VNVR ${f.version} video report`,
      `Webview: ${f.userAgent}`,
      `Graphics: ${f.gpu}`,
      `Playable: ${f.codecs || 'none'}`,
      `Stream: ${f.playback ? 'recording' : 'live'} ${f.stream} ${f.codec || 'codec not known'}${f.converted ? ', converted to H.264' : ''}${f.compat ? ', compatibility mode' : ''}${f.chosen && f.chosen !== 'auto' ? `, decoding chosen: ${f.chosen}` : ''}`,
      `Connection: ${f.connection}`,
      `Stuck at: ${f.step} (${f.status}, try ${f.attempts}, ${f.seconds} s without a picture)`,
      `Player: ${f.player || 'none'}`,
      `Video: ${f.video}`,
      'Failures:',
      ...(f.history.length ? f.history.map((h) => `  ${h}`) : ['  none yet']),
    ].join('\n'),
  );
}
