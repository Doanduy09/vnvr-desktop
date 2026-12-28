// The app's own player for H.265 live tiles. The shell decodes on the GPU and
// draws under the page (src-tauri/src/native_player.rs); this side says where
// the tile is and clears the backgrounds in front of the picture, once there is
// one. When to use it: native-choice.ts.

import { invoke, isTauri } from '@tauri-apps/api/core';
import type { LiveTicket } from '../../core/types.ts';
import type { FailHandler, Player } from './player.ts';
import type { VideoStep } from './diag.ts';
import type { View } from '../zoom.svelte.ts';
import { withToken } from './mse.ts';
import { SvelteSet } from 'svelte/reactivity';
import { Machine, trouble } from './native-choice.ts';
import { hole, sheetPath } from './sheet.ts';

const KEY = 'vnvr.ownPlayer';
const SLOTS = 64;

interface Stats {
  frames: number;
  behind?: number;
  bytes: number;
  width: number;
  height: number;
  audio: boolean;
  ended: boolean;
  error: string;
}

class Native {
  /** This app has the player. */
  exists = $state(false);
  /** The person's choice. */
  on = $state(localStorage.getItem(KEY) !== 'off');
  private machine = new Machine();
  private broken = $state(false);
  private readonly taken = new Set<number>();
  /** Streams seen to be H.265 although the camera's record may say otherwise. */
  private readonly hevc = new Set<string>();
  /** Streams our player could not show and the webview could, in this run of the app. */
  private readonly avoided = new SvelteSet<string>();
  readonly ready: Promise<void>;

  constructor() {
    this.ready = isTauri()
      ? invoke<boolean>('native_start').then((yes) => void (this.exists = yes), () => undefined)
      : Promise.resolve();
    // The setting also reaches the second-screen window.
    window.addEventListener('storage', (e) => {
      if (e.key === KEY) this.on = e.newValue !== 'off';
    });
  }

  get available(): boolean {
    return this.exists && this.on && !this.broken;
  }

  set(on: boolean): void {
    this.on = on;
    localStorage.setItem(KEY, on ? 'on' : 'off');
    // Switched on again: everything gets another chance.
    this.avoided.clear();
    this.machine = new Machine();
    this.broken = false;
  }

  avoid(stream: string): void {
    this.avoided.add(stream);
  }

  /** Nothing else shows it either: ours may try again. */
  retry(stream: string): void {
    this.avoided.delete(stream);
  }

  avoids(stream: string): boolean {
    return this.avoided.has(stream);
  }

  sawHevc(stream: string): void {
    this.hevc.add(stream);
  }

  isHevc(stream: string): boolean {
    return this.hevc.has(stream);
  }

  /** Learns from a failure what holds for every tile. */
  note(why: string, at: number): void {
    if (this.machine.failed(why, at)) this.broken = true;
  }

  picture(): void {
    this.machine.picture();
  }

  take(): number {
    for (let i = 0; i < SLOTS; i++) {
      if (!this.taken.has(i)) {
        this.taken.add(i);
        return i;
      }
    }
    return -1;
  }

  free(slot: number): void {
    this.taken.delete(slot);
  }
}

export const native = new Native();

/** Elements whose background is cleared, and for how many tiles. */
const holes = new Map<Element, number>();

function openHole(from: Element): () => void {
  if (!holes.size) {
    tint(from);
    putSheet(from);
  }
  const path: Element[] = [];
  for (let el: Element | null = from.parentElement; el; el = el.parentElement) path.push(el);
  for (const el of path) {
    holes.set(el, (holes.get(el) ?? 0) + 1);
    el.classList.add('app-hole');
  }
  return () => {
    for (const el of path) {
      const n = (holes.get(el) ?? 1) - 1;
      if (n) holes.set(el, n);
      else {
        holes.delete(el);
        el.classList.remove('app-hole');
      }
    }
    if (!holes.size) {
      sheet?.remove();
      sheet = null;
    }
  };
}

/**
 * The page's own background while there are holes: one sheet behind everything,
 * cut out where the pictures are. The window is not relied on for it: on
 * Windows it does not repaint what lies behind the page, so the colour of the
 * theme before would stay.
 */
let sheet: HTMLElement | null = null;
const cuts = new Map<number, string>();

function cut(slot: number, shape: string): void {
  if ((cuts.get(slot) ?? '') === shape) return;
  if (shape) cuts.set(slot, shape);
  else cuts.delete(slot);
  if (sheet) sheet.style.clipPath = sheetPath(window.innerWidth, window.innerHeight, [...cuts.values()]);
}

function putSheet(from: Element): void {
  sheet = document.createElement('div');
  sheet.className = from.closest('.app-monitor') ? 'app-sheet app-sheet--black' : 'app-sheet';
  sheet.style.clipPath = sheetPath(window.innerWidth, window.innerHeight, [...cuts.values()]);
  document.body.append(sheet);
}
window.addEventListener('resize', () => {
  if (sheet) sheet.style.clipPath = sheetPath(window.innerWidth, window.innerHeight, [...cuts.values()]);
});

/** The window's colour behind the page, seen for a moment while it is resized. */
function tint(at: Element): void {
  const hex = (at.closest('.app-monitor') ? '#000000' : getComputedStyle(document.body).getPropertyValue('--bg-000').trim()).match(/^#(\w\w)(\w\w)(\w\w)$/);
  if (hex) void invoke('native_background', { r: parseInt(hex[1]!, 16), g: parseInt(hex[2]!, 16), b: parseInt(hex[3]!, 16) });
}
if (isTauri()) {
  new MutationObserver(() => holes.size && tint([...holes.keys()][0]!)).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'class', 'style'] });
}

export interface Frame {
  /** The element the picture shows through. */
  box: HTMLElement;
  /** Read on every frame. */
  view(): { zoom: View; aspect: number };
}

/** A picture stays until the next: on average it is this much older than when it was drawn. */
const STAYS_MS = 20;

export class NativePlayer implements Player {
  private readonly slot = native.take();
  private readonly url: string;
  private readonly frame: Frame;
  private readonly onfail: FailHandler;
  private stats: Stats | null = null;
  private seen = 0;
  private since = performance.now();
  private raf = 0;
  private poll: ReturnType<typeof setInterval> | undefined;
  private last = '';
  private clippers: Element[] = [];
  private showing = false;
  private closeHole: (() => void) | null = null;
  private stopped = false;
  private done = false;
  /** Milliseconds from a picture's arrival to the screen, evened out; -1: not known. */
  private behind = -1;
  private held = 0;
  private started: { resolve(): void; reject(e: Error): void } | null = null;

  constructor(ticket: LiveTicket, frame: Frame, onfail: FailHandler) {
    this.url = withToken(ticket.mseUrl.replace(/^ws:/, 'http:').replace('/mse/', '/mp4/'), ticket.token);
    this.frame = frame;
    this.onfail = onfail;
  }

  /** Resolves with the first picture ready to be shown; show() brings it on. */
  async start(): Promise<void> {
    if (this.slot < 0) throw new Error('native: no free slot');
    try {
      await invoke('native_open', { slot: this.slot, url: this.url });
    } catch (e) {
      throw new Error(`native: ${String(e)}`);
    }
    if (this.stopped) {
      void invoke('native_close', { slot: this.slot });
      return;
    }
    // Hidden, but already at its place and size: the first picture fits.
    this.findClippers();
    this.follow();
    this.since = performance.now();
    this.poll = setInterval(() => void this.check(), 250);
    await new Promise<void>((resolve, reject) => (this.started = { resolve, reject }));
  }

  /** Lets the picture through the page. Resolves when it is on screen. */
  async show(): Promise<void> {
    this.showing = true;
    this.layout();
    // The window under the page first, then the hole: never a gap between.
    await new Promise((r) => setTimeout(r, 80));
    if (this.stopped) return;
    this.closeHole ??= openHole(this.frame.box);
    this.layout();
  }

  stop(): void {
    if (this.stopped) return;
    this.stopped = true;
    cancelAnimationFrame(this.raf);
    clearInterval(this.poll);
    cut(this.slot, '');
    this.closeHole?.();
    this.closeHole = null;
    this.started?.reject(new Error('stopped'));
    if (this.slot < 0) return;
    void invoke('native_close', { slot: this.slot }).finally(() => native.free(this.slot));
  }

  private readonly follow = (): void => {
    if (this.stopped) return;
    this.raf = requestAnimationFrame(this.follow);
    this.layout();
  };

  private layout(): void {
    const { box } = this.frame;
    const r = box.getBoundingClientRect();
    const { zoom, aspect } = this.frame.view();
    // What the scrolled wall leaves in sight.
    let [left, top, right, bottom] = [r.left, r.top, r.right, r.bottom];
    for (const el of this.clippers) {
      const c = el.getBoundingClientRect();
      [left, top, right, bottom] = [Math.max(left, c.left), Math.max(top, c.top), Math.min(right, c.right), Math.min(bottom, c.bottom)];
    }
    const seen = right - left >= 1 && bottom - top >= 1;
    if (!seen) [left, top, right, bottom] = [r.left, r.top, r.right, r.bottom];
    const layout = {
      x: left,
      y: top,
      w: right - left,
      h: bottom - top,
      cx: left - r.left,
      cy: top - r.top,
      tw: r.width,
      th: r.height,
      page: window.innerHeight,
      radius: box.parentElement ? parseFloat(getComputedStyle(box.parentElement).borderTopLeftRadius) || 0 : 0,
      dpr: window.devicePixelRatio || 1,
      zs: zoom.s,
      zx: zoom.x,
      zy: zoom.y,
      aspect: aspect < 0 ? (this.stats?.height ? this.stats.width / this.stats.height : 0) : aspect,
      visible: this.showing && seen && r.width > 0 && box.checkVisibility({ visibilityProperty: true, opacityProperty: true }),
    };
    cut(this.slot, this.closeHole && layout.visible ? hole({ left, top, right, bottom }, r, layout.radius) : '');
    const next = JSON.stringify(layout);
    if (next === this.last) return;
    this.last = next;
    void invoke('native_layout', { slot: this.slot, layout });
  }

  /** The elements around the tile that cut off what does not fit in them. */
  private findClippers(): void {
    this.clippers = [];
    // An absolute tile (one camera over the grid) is not cut by the unpositioned
    // elements between it and what it is placed in.
    let floating = false;
    for (let el = this.frame.box.parentElement; el && el !== document.body; el = el.parentElement) {
      const { overflow, position } = getComputedStyle(el);
      if (floating && position === 'static') continue;
      if (overflow !== 'visible') this.clippers.push(el);
      floating = position === 'absolute';
    }
  }

  private async check(): Promise<void> {
    this.findClippers();
    const s = await invoke<Stats | null>('native_stats', { slot: this.slot }).catch(() => null);
    if (this.stopped || this.done) return;
    if (s) this.stats = s;
    if (s?.behind) this.behind = this.behind < 0 || Math.abs(s.behind - this.behind) > 200 ? s.behind : this.behind + (s.behind - this.behind) * 0.2;
    const now = performance.now();
    if (s && s.frames > this.seen) {
      this.seen = s.frames;
      native.picture();
      this.since = now;
      this.started?.resolve();
      this.started = null;
    } else if (document.hidden) this.since = now; // timers sleep in a hidden window
    const why = trouble(s ?? { frames: this.seen, ended: false, error: '' }, now - this.since);
    if (!why) return;
    this.done = true;
    clearInterval(this.poll);
    native.note(why, now);
    const waiting = this.started;
    this.started = null;
    if (waiting) waiting.reject(new Error(`native: ${why}`));
    else this.onfail(`native: ${why}`);
  }

  /** The picture on screen, at most `maxWidth` wide (0: full size). */
  async picture(maxWidth = 0): Promise<HTMLCanvasElement | null> {
    const raw = await invoke<ArrayBuffer>('native_grab', { slot: this.slot, maxWidth }).catch(() => null);
    if (!raw || raw.byteLength < 8) return null;
    const head = new DataView(raw);
    const w = head.getUint32(0, true);
    const h = head.getUint32(4, true);
    if (raw.byteLength !== 8 + w * h * 4) return null;
    const c = document.createElement('canvas');
    c.width = w;
    c.height = h;
    c.getContext('2d')!.putImageData(new ImageData(new Uint8ClampedArray(raw, 8), w, h), 0, 0);
    return c;
  }

  shownAt(): number | null {
    return this.behind < 0 ? null : Date.now() - this.behind - STAYS_MS;
  }

  hold(ms: number): void {
    if (this.stopped || this.slot < 0 || ms === this.held) return;
    this.held = ms;
    void invoke('native_hold', { slot: this.slot, ms }).catch(() => undefined);
  }

  bytesReceived(): number {
    return this.stats?.bytes ?? 0;
  }

  hasAudio(): boolean {
    return this.stats?.audio ?? false;
  }

  isHevc(): boolean {
    return true;
  }

  step(): VideoStep {
    if (this.seen) return 'screen';
    return this.stats?.bytes ? 'keyframe' : 'data';
  }

  detail(): string {
    const s = this.stats;
    return `own player, ${s ? `${s.width}x${s.height}, frames ${s.frames}, ${Math.round(s.bytes / 1024)} kB, ${s.error || 'no error'}` : 'no answer yet'}`;
  }
}
