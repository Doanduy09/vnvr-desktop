import { describe, expect, it } from 'vitest';
import { addThing, things, withModels, type Chosen } from './ai-detect.ts';
import type { AIDetector, AIMarketModel } from '../core/types.ts';

const det = (id: string, classes: string[], kind: AIDetector['kind'] = 'pack') => ({ id, kind, name: id, classes }) as AIDetector;
const std = ['person', 'bicycle', 'car', 'motorcycle', 'bus', 'truck'];
const D = [det('builtin', std, 'builtin'), det('nano', std, 'builtin'), det('mix', ['phone', 'laptop'])];
const M = [{ id: 'pets', classes: ['cat', 'dog'] }, { id: 'new', classes: ['fire'], tooNew: true }, { id: 'tiny', classes: std }] as unknown as AIMarketModel[];
const none: Chosen = { models: [], kinds: [] };

describe('what a camera detects', () => {
  it('starts with people and vehicles of the default model, all on', () => {
    const t = things(none, 'builtin', [], D, M);
    expect(t.filter((x) => x.on).map((x) => x.cls)).toEqual(expect.arrayContaining(['person', 'car']));
    expect(t.find((x) => x.cls === 'person')?.detector?.id).toBe('builtin');
    expect(t.find((x) => x.cls === 'phone')).toMatchObject({ on: false, detector: { id: 'mix' } });
    expect(t.find((x) => x.cls === 'cat')?.market?.id).toBe('pets');
    expect(t.some((x) => x.cls === 'fire')).toBe(false);
  });
  it('adds a thing with its model and keeps the rest', () => {
    const c = addThing(none, 'phone', 'mix', 'builtin', [], D);
    expect(c.models.map((m) => m.id)).toEqual(['builtin', 'mix']);
    expect(c.kinds).toContain('person');
    expect(c.kinds).toContain('phone');
    expect(c.kinds).not.toContain('laptop');
    // Everything again is written as "everything".
    expect(addThing(c, 'laptop', 'mix', 'builtin', [], D).kinds).toEqual([]);
  });
  it('turns back on what the camera has', () => {
    const c = addThing({ models: [], kinds: ['person'] }, 'car', 'builtin', 'builtin', [], D);
    expect(c.models).toEqual([]);
    expect(c.kinds).toEqual(['person', 'car']);
  });
  it('swaps a model and keeps what was chosen', () => {
    const c = withModels({ models: [], kinds: ['person'] }, [{ id: 'nano', zones: [] }], 'builtin', D);
    expect(c.kinds).toEqual(['person']);
  });
});
