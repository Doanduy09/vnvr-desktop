// Compatibility mode: the core sends JPEG pictures instead of video. They are
// drawn into a canvas whose stream is the <video>'s source, so zoom, snapshots
// and the last picture work as with any video, and no video decoder of the
// webview or its graphics hardware is involved. No sound.

import type { FailHandler, Player } from './player.ts';
import type { VideoStep } from './diag.ts';
import { CLOSED, openSocket, withToken, type MseSocket } from './mse.ts';

export const COMPAT_MIME = 'image/jpeg';
/** No picture for this long: the stream is opened again. */
const STILL_MS = 10_000;

export class JpegPlayer implements Player {
  private ws: MseSocket | null = null;
  private canvas: HTMLCanvasElement | null = null;
  private stopped = false;
  private linked = false;
  private mime = '';
  private ended = '';
  private bytes = 0;
  private pictures = 0;
  /** The newest picture not yet drawn; older ones are skipped. */
  private next: ArrayBuffer | null = null;
  private drawing = false;
  private drawnAt = 0;
  private watch: ReturnType<typeof setInterval> | undefined;
  private first: { resolve: () => void; reject: (e: Error) => void } | null = null;
  private readonly url: string;
  private readonly token: string;
  private readonly video: HTMLVideoElement;
  private readonly onfail: FailHandler;

  constructor(url: string, token: string, video: HTMLVideoElement, onfail: FailHandler) {
    this.url = url;
    this.token = token;
    this.video = video;
    this.onfail = onfail;
  }

  /** Resolves once the first picture is on the video. */
  start(): Promise<void> {
    this.video.removeAttribute('src');
    const ws = openSocket(withToken(this.url, this.token));
    ws.binaryType = 'arraybuffer';
    this.ws = ws;
    return new Promise<void>((resolve, reject) => {
      this.first = { resolve, reject };
      const fail = (why: string) => {
        reject(new Error(why));
        if (!this.stopped) this.onfail(why);
      };
      ws.onopen = () => {
        this.linked = true;
        ws.send(JSON.stringify({ type: 'mse', value: COMPAT_MIME }));
      };
      ws.onmessage = (ev) => {
        if (typeof ev.data === 'string') {
          const msg = JSON.parse(ev.data) as { type: string; value: string };
          if (msg.type === 'mse') {
            if (msg.value === COMPAT_MIME) this.mime = msg.value;
            else fail('The service sent video where pictures were asked for.');
          } else if (msg.type === 'ended') this.ended = msg.value;
          else if (msg.type === 'error') fail(msg.value);
          return;
        }
        this.bytes += (ev.data as ArrayBuffer).byteLength;
        this.next = ev.data as ArrayBuffer;
        void this.draw();
      };
      ws.onerror = () => reject(new Error('websocket error'));
      ws.onclose = () => fail(CLOSED);
    });
  }

  private async draw(): Promise<void> {
    if (this.drawing) return;
    this.drawing = true;
    while (this.next && !this.stopped) {
      const data = this.next;
      this.next = null;
      const picture = await createImageBitmap(new Blob([data], { type: COMPAT_MIME })).catch(() => null);
      if (picture && !this.stopped) this.show(picture);
      picture?.close();
    }
    this.drawing = false;
  }

  private show(picture: ImageBitmap): void {
    const fresh = !this.canvas;
    const canvas = (this.canvas ??= document.createElement('canvas'));
    if (canvas.width !== picture.width || canvas.height !== picture.height) {
      canvas.width = picture.width;
      canvas.height = picture.height;
    }
    const ctx = canvas.getContext('2d', { alpha: false });
    if (!ctx) return;
    // Taken before drawing: the stream carries what is drawn from here on.
    if (fresh) {
      this.video.srcObject = canvas.captureStream();
      void this.video.play().catch(() => undefined);
    }
    ctx.drawImage(picture, 0, 0);
    this.pictures++;
    this.drawnAt = performance.now();
    if (fresh) {
      this.watch = setInterval(() => this.check(), 1000);
      this.first?.resolve();
    }
  }

  private check(): void {
    // A hidden window draws late: standing still there is not a fault.
    if (document.hidden) this.drawnAt = performance.now();
    else if (performance.now() - this.drawnAt > STILL_MS) {
      clearInterval(this.watch);
      this.onfail('The picture stopped.');
    }
  }

  stop(): void {
    if (this.stopped) return;
    this.stopped = true;
    clearInterval(this.watch);
    this.ws?.close();
    const source = this.video.srcObject;
    if (source && 'getTracks' in source) source.getTracks().forEach((t) => t.stop());
    this.video.srcObject = null;
  }

  bytesReceived(): number {
    return this.bytes;
  }

  step(): VideoStep {
    if (!this.linked) return 'gateway';
    if (!this.mime) return 'format';
    if (this.pictures) return 'screen';
    return this.bytes ? 'decode' : 'data';
  }

  detail(): string {
    const idle = this.drawnAt ? `, last ${((performance.now() - this.drawnAt) / 1000).toFixed(1)} s ago` : '';
    return `compatibility mode, pictures ${this.pictures}${idle}${this.ended ? `, core: ${this.ended}` : ''}`;
  }

  hasAudio(): boolean {
    return false;
  }
}
