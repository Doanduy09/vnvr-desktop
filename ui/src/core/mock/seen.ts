// Mock of ai.seen.recent: who and what went past the demo's cameras, one more
// every few seconds while the column is open. The pictures are drawn.
import { RpcError } from '../client.ts';
import { ErrorCode, type AIViolation, type ColorName, type FleetVehicle, type PlateHit, type SeenObject, type SeenScene, type SeenRecentParams } from '../types.ts';
import { drawFigure, drawScene } from './plates.ts';

export interface MockSeenDeps {
  /** The vehicles read at the gate, oldest first. */
  plates: () => PlateHit[];
  fleet: () => FleetVehicle[];
  person: () => { id: string; name: string } | undefined;
  channelOk: (deviceId: string, channel: number) => boolean;
  /** Something comes into view, and leaves. */
  start: (deviceId: string, channel: number, kind: 'person' | 'vehicle') => number;
  end: (eventId: number) => void;
  emit: (deviceId: string, channel: number) => void;
  later: (ms: number, fn: () => void) => void;
}

const TOPS: ColorName[] = ['red', 'white', 'blue', 'green', 'black', 'yellow'];
const BOTTOMS: ColorName[] = ['black', 'blue', 'grey'];

/** The first ones have no whole view any more. */
const KEPT = 6;

export class MockSeen {
  now = () => Date.now();
  private list: SeenObject[] = [];
  private n = 0;
  private busy = false;
  constructor(private o: MockSeenDeps) {}

  readonly handlers: Record<string, (p: any) => unknown> = {
    'ai.seen.recent': (p: SeenRecentParams) => this.recent(p),
    'ai.seen.scene': (p: { id: number }): SeenScene => {
      const s = this.list.find((x) => x.id === p?.id);
      const box: SeenScene['box'] = s?.kind === 'person' ? [0.44, 0.3, 0.54, 0.8] : [0.36, 0.35, 0.62, 0.78];
      const data = s && s.id > KEPT && drawScene(s.kind === 'person', box);
      if (!data) throw new RpcError(ErrorCode.NotFound, 'Picture not found');
      return { mime: 'image/jpeg', data, box };
    },
  };

  seedDemo(): void {
    for (let i = 140; i > 0; i--) this.add(this.now() - i * 41e3 + 20e3);
  }

  private fits(s: SeenObject, p: SeenRecentParams): boolean {
    const text = p.text?.trim().toLowerCase() ?? '';
    const plate = text.replace(/[^a-z0-9]/g, '').toUpperCase();
    return (!p.object || s.id === p.object) && (!p.from || s.first >= p.from) && (!p.to || s.first < p.to) && (!p.classes?.length || p.classes.includes(s.class)) && (!p.kinds?.length || p.kinds.includes(s.kind as 'person')) &&
      (!p.violations || !!s.violations?.length) &&
      (!text || (!!plate && !!s.plate?.plate.includes(plate)) || `${s.vehicle?.name ?? ''} ${s.vehicle?.group ?? ''}`.toLowerCase().includes(text) || !!s.person?.name.toLowerCase().includes(text));
  }

  private add(at: number): SeenObject {
    const i = this.n++;
    const gate = i % 3 !== 2;
    const deviceId = 'dwh01';
    const channel = gate ? 1 : 2;
    const base = { id: i + 1, deviceId, channel, first: new Date(at - 4000 - (i % 5) * 1500).toISOString(), last: new Date(at).toISOString(), score: 0.7 + (i % 4) * 0.07, confidence: 'high' as const };
    let s: SeenObject;
    const plates = this.o.plates();
    if (gate && i % 2 === 0 && plates.length) {
      const { plateJpeg, ...p } = plates[(i * 3) % plates.length];
      const known = p.plate ? this.o.fleet().find((v) => v.plate === p.plate) : undefined;
      s = {
        ...base, kind: 'vehicle', class: p.class === 'motorcycle' ? 'motorbike' : p.class, dir: i % 4 ? 'out' : 'in',
        plate: { ...p, ...(plateJpeg ? { plateJpeg } : {}), objectId: base.id, deviceId, channel, first: base.first, last: base.last },
        crossings: [{ line: 'l1', dir: i % 4 ? 'out' : 'in', at: new Date(at - 1500).toISOString() }],
        ...(known ? { vehicle: { id: known.id, name: known.name, group: known.group, note: known.note } } : {}),
      };
    } else {
      const color = TOPS[i % TOPS.length];
      const color2 = BOTTOMS[i % BOTTOMS.length];
      const who = i % 9 === 1 ? this.o.person() : undefined;
      const thumb = drawFigure(color, color2);
      s = { ...base, kind: 'person', class: 'person', dir: 'pass', color, color2, ...(thumb ? { thumb } : {}), ...(who ? { person: { ...who } } : {}) };
      if (i % 9 === 4) s.violations = [this.violation(s, at)];
    }
    this.list.push(s);
    if (this.list.length > 300) this.list.shift();
    return s;
  }

  private violation(s: SeenObject, at: number): AIViolation {
    return { id: 900 + s.id, deviceId: s.deviceId, channel: s.channel, objectId: s.id, ruleId: 'r1', ruleType: 'loiter', ruleName: 'Lảng vảng trước cổng', class: 'person', start: s.first, at: new Date(at - 1000).toISOString(), zone: 'z1', detail: { seconds: 60 }, pictures: 0, status: 'new' };
  }

  recent(p: SeenRecentParams): { seen: SeenObject[]; more?: boolean } {
    const limit = p?.limit || 50;
    if (!p?.channels?.length || p.channels.length > 64 || limit < 1 || limit > 50) throw new RpcError(ErrorCode.Invalid, 'Invalid parameters');
    for (const c of p.channels) if (!this.o.channelOk(c.deviceId, c.channel)) throw new RpcError(ErrorCode.NotFound, 'Camera not found');
    const all = this.list.filter((s) => p.channels.some((c) => c.deviceId === s.deviceId && c.channel === s.channel) && (!p.before || s.id < p.before) && this.fits(s, p)).reverse();
    if (this.list.length) this.passSoon();
    const seen = structuredClone(all.slice(0, limit));
    for (const s of seen) {
      const v = s.plate?.plate ? this.o.fleet().find((x) => x.plate === s.plate?.plate) : undefined;
      if (v) s.vehicle = { id: v.id, name: v.name, group: v.group, note: v.note };
    }
    return { seen, more: all.length > limit };
  }

  /** The next one comes into view and leaves; nothing goes on once nobody asks. */
  private passSoon(): void {
    if (this.busy) return;
    this.busy = true;
    this.o.later(4000, () => {
      const person = !(this.n % 3 !== 2 && this.n % 2 === 0);
      const channel = this.n % 3 !== 2 ? 1 : 2;
      const id = this.o.start('dwh01', channel, person ? 'person' : 'vehicle');
      this.o.later(4000, () => {
        this.busy = false;
        this.o.end(id);
        const s = this.add(this.now());
        this.o.emit(s.deviceId, s.channel);
      });
    });
  }
}
