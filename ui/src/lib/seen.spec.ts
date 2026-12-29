import { describe, expect, it } from 'vitest';
import type { AIViolation, DeviceEvent, SeenObject } from '../core/types.ts';
import { asEvent, dayRange, detections, filtersOn, LIVE_MS, noFilter, passes, query, seenLimit, setSeenLimit } from './seen.ts';

const T = Date.parse('2026-12-29T08:00:00Z');
const iso = (s: number) => new Date(T + s * 1000).toISOString();
const seen = (id: number, last: number, more: Partial<SeenObject> = {}): SeenObject =>
  ({ id, deviceId: 'd', channel: 1, kind: 'vehicle', class: 'car', first: iso(last - 5), last: iso(last), dir: 'pass', score: 0.9, ...more });
const violation = (id: number, at: number, objectId?: number): AIViolation =>
  ({ id, deviceId: 'd', channel: 1, ruleId: 'r', ruleType: 'no_parking', start: iso(at), at: iso(at), detail: {}, pictures: 1, status: 'new', objectId });
const event = (id: number, start: number, more: Partial<DeviceEvent> = {}): DeviceEvent => ({ id, deviceId: 'd', channel: 1, kind: 'person', start: iso(start), source: 'ai', ...more });

describe('detections', () => {
  it('puts what is in view first, then the newest', () => {
    const l = detections([seen(1, 10), seen(2, 30)], [violation(5, 20)], [event(9, 5)], T + 40_000);
    expect(l.map((d) => d.key)).toEqual(['e9', 's2', 'v5', 's1']);
    expect(l[0].live).toBe(true);
  });
  it('leaves out what has left, what stays for long, and the devices’ own events', () => {
    const events = [event(1, 0, { end: iso(3) }), event(2, -LIVE_MS / 1000 - 1), event(3, 0, { source: undefined }), event(4, 0, { kind: 'violation' })];
    expect(detections([], [], events, T)).toEqual([]);
  });
  it('keeps an older violation back until the list reaches it', () => {
    const keys = (more: boolean) => detections([seen(1, 10)], [violation(5, 4), violation(6, 12)], [], T, more).map((d) => d.key);
    expect(keys(true)).toEqual(['v6', 's1']);
    expect(keys(false)).toEqual(['v6', 's1', 'v5']);
  });
  it('shows a violation once, on the vehicle that made it', () => {
    const v = violation(5, 8, 1);
    const l = detections([seen(1, 10, { violations: [v] })], [v], [], T);
    expect(l.map((d) => d.key)).toEqual(['s1']);
  });
  it('replays from when it came into view', () => {
    const [d] = detections([seen(1, 10)], [], [], T);
    expect(asEvent(d)).toMatchObject({ deviceId: 'd', channel: 1, kind: 'vehicle', start: iso(5) });
  });
});

describe('the filter', () => {
  it('asks the core for what is chosen, over a whole local day', () => {
    expect(query(noFilter())).toEqual({});
    const f = { text: ' 51F ', classes: ['motorbike'], violations: true, day: '2026-12-29' };
    expect(query(f)).toEqual({ text: '51F', classes: ['motorbike', 'motorcycle'], violations: true, from: new Date(2026, 11, 29).toISOString(), to: new Date(2026, 11, 30).toISOString() });
    expect(filtersOn(f)).toBe(3);
    expect(dayRange('')).toBeNull();
  });
  it('fits what the core does not look up', () => {
    const [live, bad] = detections([], [violation(5, 20)], [event(9, 5)], T + 10_000);
    expect(passes(live, noFilter())).toBe(true);
    expect(passes(live, { ...noFilter(), classes: ['person'] })).toBe(true);
    expect(passes(live, { ...noFilter(), classes: ['car'] })).toBe(false);
    expect(passes(live, { ...noFilter(), day: '2026-12-29' })).toBe(false);
    expect(passes(live, { ...noFilter(), violations: true })).toBe(false);
    expect(passes(bad, { ...noFilter(), violations: true })).toBe(true);
    expect(passes(bad, { ...noFilter(), text: '51F' })).toBe(false);
  });
  it('keeps how many to show', () => {
    expect(seenLimit()).toBe(100);
    setSeenLimit(50);
    expect(seenLimit()).toBe(50);
    setSeenLimit(7);
    expect(seenLimit()).toBe(100);
  });
});
