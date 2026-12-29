// The words on the copy of a clip (core/internal/clipboxes), as pictures: the
// core has no fonts and does not know the language.

import { flushSync, mount, unmount } from 'svelte';
import Bike from '@lucide/svelte/icons/bike';
import Bus from '@lucide/svelte/icons/bus';
import Car from '@lucide/svelte/icons/car';
import Motorbike from '@lucide/svelte/icons/motorbike';
import ScanSearch from '@lucide/svelte/icons/scan-search';
import Truck from '@lucide/svelte/icons/truck';
import logoUrl from '../../design/logo/vnvr-icon-small.svg?url';
import { classLabel } from './event-labels.ts';
import type { ClipBoxes } from '../core/index.ts';

const HEIGHT = 48;
const CHARS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-. ';
const USUAL = ['person', 'bicycle', 'car', 'motorcycle', 'motorbike', 'bus', 'truck'];

type Icon = typeof Car;
// As in components/ClassIcon.svelte.
const LOOK: Record<string, [Icon, string]> = {
  car: [Car, '#34d399'], motorcycle: [Motorbike, '#facc15'], motorbike: [Motorbike, '#facc15'],
  truck: [Truck, '#fb923c'], bus: [Bus, '#d8a4ff'], bicycle: [Bike, '#22d3ee'],
};

/** Strokes a 24 × 24 icon where g stands. */
function stroke(g: CanvasRenderingContext2D, icon: Icon): void {
  g.lineCap = 'round';
  g.lineJoin = 'round';
  const at = document.createElement('div');
  const drawn = mount(icon, { target: at });
  flushSync();
  for (const e of at.querySelector('svg')?.children ?? []) {
    const tag = e.tagName;
    const n = (k: string) => Number(e.getAttribute(k) ?? 0);
    const p = new Path2D(tag === 'path' ? e.getAttribute('d') ?? '' : undefined);
    if (tag === 'circle') p.arc(n('cx'), n('cy'), n('r'), 0, Math.PI * 2);
    else if (tag === 'rect') p.roundRect(n('x'), n('y'), n('width'), n('height'), n('rx'));
    else if (tag === 'line') {
      p.moveTo(n('x1'), n('y1'));
      p.lineTo(n('x2'), n('y2'));
    }
    g.stroke(p);
  }
  void unmount(drawn);
}

const SIDE = 72;
function disc(c: HTMLCanvasElement, icon: Icon, colour: string): string {
  c.width = c.height = SIDE;
  const g = c.getContext('2d')!;
  g.fillStyle = colour;
  g.beginPath();
  g.arc(SIDE / 2, SIDE / 2, SIDE / 2, 0, Math.PI * 2);
  g.fill();
  const k = (SIDE * 0.65) / 24;
  g.setTransform(k, 0, 0, k, SIDE * 0.175, SIDE * 0.175);
  g.strokeStyle = '#0b1220';
  g.lineWidth = 2.25;
  stroke(g, icon);
  return c.toDataURL('image/png').split(',')[1] ?? '';
}

/** The lit AI sign of a camera tile (.app-tile__ai), with its glow. */
function badge(c: HTMLCanvasElement, family: string): string {
  const NEON = '#2ff3e6';
  c.width = 200;
  c.height = 120;
  const g = c.getContext('2d')!;
  const chip = () => {
    g.beginPath();
    g.roundRect(24, 24, 152, 72, 16);
  };
  g.shadowColor = NEON;
  g.shadowBlur = 22;
  g.strokeStyle = NEON;
  g.lineWidth = 5;
  chip();
  g.stroke();
  g.shadowBlur = 0;
  // Only the glow around it: inside, the picture shows through.
  g.globalCompositeOperation = 'destination-out';
  chip();
  g.fill();
  g.globalCompositeOperation = 'source-over';
  g.fillStyle = 'rgb(0 118 132 / .78)';
  chip();
  g.fill();
  g.strokeStyle = '#a6fff8';
  chip();
  g.stroke();
  g.shadowColor = NEON;
  g.shadowBlur = 12;
  g.fillStyle = '#fff';
  g.font = `600 44px ${family}`;
  g.textBaseline = 'middle';
  g.fillText('AI', 102, 63);
  g.setTransform(2, 0, 0, 2, 42, 36);
  g.strokeStyle = '#e2fffd';
  g.lineWidth = 2.2;
  stroke(g, ScanSearch);
  return c.toDataURL('image/png').split(',')[1] ?? '';
}

/** VNVR's logo and address, so whoever is sent the clip knows what made it. */
async function brand(c: HTMLCanvasElement, family: string): Promise<string> {
  const logo = new Image(96, 96);
  logo.src = logoUrl;
  const ready = await logo.decode().then(() => true, () => false);
  const paint = (withLogo: boolean) => {
    const font = `600 48px ${family}`;
    const g = c.getContext('2d')!;
    g.font = font;
    const at = withLogo ? 104 : 32;
    c.width = Math.ceil(at + g.measureText('vnvr.app').width + 32);
    c.height = 120;
    g.fillStyle = 'rgb(0 0 0 / .5)';
    g.beginPath();
    g.roundRect(0, 16, c.width, 88, 20);
    g.fill();
    if (withLogo) g.drawImage(logo, 16, 26, 68, 68);
    g.font = font;
    g.fillStyle = '#fff';
    // The small letters level with the middle of the logo, not the whole line with its tails.
    g.fillText('vnvr.app', at, 60 + g.measureText('v').actualBoundingBoxAscent / 2);
    return c.toDataURL('image/png').split(',')[1] ?? '';
  };
  // A picture the page may not read back leaves the address alone.
  try {
    return paint(ready);
  } catch {
    return paint(false);
  }
}

/** The names of these and the usual kinds, and single characters for plates. */
export async function clipWords(kinds: string[]): Promise<Pick<ClipBoxes, 'labels' | 'glyphs' | 'icons' | 'badge' | 'brand'>> {
  const family = getComputedStyle(document.documentElement).getPropertyValue('--font-sans').trim() || 'sans-serif';
  const font = `600 34px ${family}`;
  const classes = [...new Set([...USUAL, ...kinds])].slice(0, 200);
  await document.fonts?.load(font, classes.map(classLabel).join('') + CHARS).catch(() => undefined);
  const c = document.createElement('canvas');
  const draw = (word: string): string => {
    const g = c.getContext('2d')!;
    g.font = font;
    c.width = Math.min(2048, Math.max(1, Math.ceil(g.measureText(word).width)));
    c.height = HEIGHT;
    // Sizing the canvas clears its state.
    g.font = font;
    g.textBaseline = 'middle';
    g.fillText(word, 0, HEIGHT / 2 + 1);
    return c.toDataURL('image/png').split(',')[1] ?? '';
  };
  return {
    labels: Object.fromEntries(classes.map((k) => [k, draw(classLabel(k))])),
    glyphs: Object.fromEntries([...CHARS].map((k) => [k, draw(k)])),
    icons: Object.fromEntries(Object.entries(LOOK).map(([k, [icon, colour]]) => [k, disc(c, icon, colour)])),
    badge: badge(c, family),
    brand: await brand(document.createElement('canvas'), family),
  };
}
