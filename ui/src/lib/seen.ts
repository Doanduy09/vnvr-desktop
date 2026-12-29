// The column of detections beside the live pictures: people and vehicles that
// went past, violations, and what is in view right now, as one list.
import type { AIViolation, DeviceEvent, SeenObject, SeenRecentParams } from '../core/types.ts';

export interface Detection {
  key: string;
  deviceId: string;
  channel: number;
  kind: 'person' | 'vehicle' | 'other' | 'violation';
  /** The detector's class; '' when only the kind is known. */
  cls: string;
  /** When it came into view, or broke the rule. */
  first: number;
  last?: number;
  /** Still in the picture. */
  live: boolean;
  seen?: SeenObject;
  violation?: AIViolation;
  event?: DeviceEvent;
}

/** Something that stays (a parked car) leaves the top of the list after this. */
export const LIVE_MS = 120_000;
const MAX_LIVE = 4;

const byKind = (k: string): Detection['kind'] => (k === 'person' || k === 'vehicle' ? k : 'other');

/** Whether an event is something in view now, worth showing before it has left. */
export const inView = (e: DeviceEvent, now: number): boolean =>
  e.source === 'ai' && !e.end && e.kind !== 'violation' && now - Date.parse(e.start) < LIVE_MS;

/**
 * What is in view first, then the rest by when it left the picture, newest
 * first. more: seen goes on, so a violation older than its end waits for what
 * belongs before it.
 */
export function detections(seen: readonly SeenObject[], violations: readonly AIViolation[], events: readonly DeviceEvent[], now: number, more = false): Detection[] {
  const live = events
    .filter((e) => inView(e, now))
    .sort((a, b) => b.start.localeCompare(a.start))
    .slice(0, MAX_LIVE)
    .map((e): Detection => ({ key: `e${e.id}`, deviceId: e.deviceId, channel: e.channel, kind: byKind(e.kind), cls: '', first: Date.parse(e.start), live: true, event: e }));
  const shown = new Set(seen.map((s) => s.id));
  const end = more && seen.length ? Date.parse(seen[seen.length - 1].last) : -Infinity;
  const past = [
    ...seen.map((s): Detection => ({ key: `s${s.id}`, deviceId: s.deviceId, channel: s.channel, kind: byKind(s.kind), cls: s.class, first: Date.parse(s.first), last: Date.parse(s.last), live: false, seen: s })),
    // One already in the list as a person or vehicle carries its mark there.
    ...violations
      .filter((v) => (!v.objectId || !shown.has(v.objectId)) && Date.parse(v.at) >= end)
      .map((v): Detection => ({ key: `v${v.id}`, deviceId: v.deviceId, channel: v.channel, kind: 'violation', cls: v.class ?? '', first: Date.parse(v.at), live: false, violation: v })),
  ].sort((a, b) => (b.last ?? b.first) - (a.last ?? a.first));
  return [...live, ...past];
}

/** What the list is narrowed down to. */
export interface SeenFilter {
  /** Part of a plate, or a known vehicle's or person's name. */
  text: string;
  /** Classes shown; none: all. */
  classes: string[];
  /** Only what broke a rule. */
  violations: boolean;
  /** One day, "2026-12-29"; empty: any. */
  day: string;
}
export const noFilter = (): SeenFilter => ({ text: '', classes: [], violations: false, day: '' });
export const CLASSES = ['person', 'motorbike', 'car', 'truck', 'bus', 'bicycle'] as const;
/** How many filters are on, the text not counted. */
export const filtersOn = (f: SeenFilter): number => (f.classes.length ? 1 : 0) + (f.violations ? 1 : 0) + (f.day ? 1 : 0);

const sameClass = (c: string): string => (c === 'motorcycle' ? 'motorbike' : c);

/** The day's first and next midnight, on this computer's clock. */
export function dayRange(day: string): { from: string; to: string } | null {
  const [y, m, d] = day.split('-').map(Number);
  if (!y || !m || !d) return null;
  return { from: new Date(y, m - 1, d).toISOString(), to: new Date(y, m - 1, d + 1).toISOString() };
}

/** The filter as ai.seen.recent takes it. */
export function query(f: SeenFilter): Partial<SeenRecentParams> {
  return {
    ...(f.text.trim() ? { text: f.text.trim().slice(0, 40) } : {}),
    ...(f.classes.length ? { classes: f.classes.flatMap((c) => (c === 'motorbike' ? ['motorbike', 'motorcycle'] : [c])) } : {}),
    ...(f.violations ? { violations: true } : {}),
    ...(f.day ? dayRange(f.day) ?? {} : {}),
  };
}

/** Whether something the core did not look up (in view now, a violation by itself) belongs in the list. */
export function passes(d: Detection, f: SeenFilter): boolean {
  if (d.seen) return true;
  if (f.text.trim() || (d.live && (f.day || f.violations))) return false;
  const cls = sameClass(d.cls || d.event?.raw || (d.kind === 'person' ? 'person' : ''));
  return !f.classes.length || f.classes.includes(cls);
}

/** How many the list shows at most, kept on this computer. */
export const LIMITS = [50, 100, 200] as const;
const LIMIT = 'vnvr.seen.limit';
export function seenLimit(): number {
  const n = Number(globalThis.localStorage?.getItem(LIMIT));
  return (LIMITS as readonly number[]).includes(n) ? n : 100;
}
export function setSeenLimit(n: number): void {
  try {
    localStorage.setItem(LIMIT, String(n));
  } catch { /* until VNVR closes */ }
}

/** The recording around it, for the quick view. */
export function asEvent(d: Detection): DeviceEvent {
  if (d.event) return d.event;
  const kind = d.kind === 'person' || d.kind === 'vehicle' || d.kind === 'violation' ? d.kind : 'other';
  return { id: -1, deviceId: d.deviceId, channel: d.channel, kind, start: new Date(d.first).toISOString(), source: 'ai' };
}
