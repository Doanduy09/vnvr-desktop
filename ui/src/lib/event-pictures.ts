// Pictures of events, fetched once and kept as object URLs (newest 300).

import type { CoreClient } from '../core/client.ts';

const MAX = 300;
const cache = new Map<number, Promise<string | null>>();

function toUrl(mime: string, b64: string): string {
  const bin = atob(b64);
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return URL.createObjectURL(new Blob([bytes], { type: mime }));
}

type Fetch = (id: number) => Promise<{ mime: string; data: string }>;

function cached(c: Map<number, Promise<string | null>>, id: number, get: Fetch): Promise<string | null> {
  const hit = c.get(id);
  if (hit) {
    c.delete(id);
    c.set(id, hit);
    return hit;
  }
  const p = get(id)
    .then((s) => toUrl(s.mime, s.data))
    .catch(() => {
      c.delete(id);
      return null;
    });
  c.set(id, p);
  while (c.size > MAX) {
    const [old, op] = c.entries().next().value as [number, Promise<string | null>];
    c.delete(old);
    void op.then((u) => u && URL.revokeObjectURL(u));
  }
  return p;
}

/** The picture of event id as an object URL, or null when there is none. */
export function eventPicture(core: CoreClient, id: number): Promise<string | null> {
  return cached(cache, id, (i) => core.eventSnapshot(i));
}

const scanCache = new Map<number, Promise<string | null>>();

/** The picture of a recording search result (ai.appearance.picture). */
export function appearancePicture(core: CoreClient, id: number): Promise<string | null> {
  return cached(scanCache, id, (i) => core.appearancePicture(i));
}

const violationCache = new Map<number, Promise<string | null>>();

/** The frame of a violation (ai.violations.picture). */
export function violationPicture(core: CoreClient, id: number): Promise<string | null> {
  return cached(violationCache, id, (i) => core.violationPicture(i));
}

const sceneCache = new Map<number, Promise<string | null>>();
const sceneBox = new Map<number, number[]>();

/** The camera's whole view when an object was seen best (ai.seen.scene), and the object in it. */
export async function seenScene(core: CoreClient, id: number): Promise<{ url: string; box: number[] } | null> {
  const url = await cached(sceneCache, id, async (i) => {
    const s = await core.seenScene(i);
    sceneBox.set(i, s.box);
    return s;
  });
  const box = sceneBox.get(id);
  return url && box ? { url, box } : null;
}

/** Drops every picture kept here: some of them were deleted. */
export function forgetPictures(): void {
  for (const c of [cache, scanCache, violationCache, sceneCache]) {
    for (const p of c.values()) void p.then((u) => u && URL.revokeObjectURL(u));
    c.clear();
  }
  sceneBox.clear();
}
