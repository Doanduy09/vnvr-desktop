import { describe, expect, it } from 'vitest';
import type { AIDetector, Zone } from '../core/types.ts';
import { addModel, camerasPerModel, classesOf, kindsAfter, pruneModels, usesOf } from './ai-models.ts';

const pts = [{ x: 0, y: 0 }, { x: 1, y: 0 }, { x: 1, y: 1 }];
const zones: Zone[] = [{ id: 'a', points: pts }, { id: 'b', points: pts }, { id: 'l', type: 'line', points: pts.slice(0, 2) }];
const det = (id: string, classes: string[]): AIDetector => ({ id, kind: 'pack', name: id, classes });

describe('models of a camera', () => {
  it('keeps the default model to the zones when another is added', () => {
    expect(addModel([], 'phone', 'builtin', zones)).toEqual([{ id: 'builtin', zones: ['a', 'b'] }, { id: 'phone', zones: ['a', 'b'] }]);
    expect(addModel([], 'phone', 'builtin', [])).toEqual([{ id: 'builtin', zones: [] }, { id: 'phone', zones: [] }]);
  });
  it('takes each model once, four at most', () => {
    expect(addModel([], 'builtin', 'builtin', [])).toHaveLength(1);
    const four = ['a', 'b', 'c', 'd'].map((id) => ({ id, zones: [] }));
    expect(addModel(four, 'e', 'builtin', [])).toEqual(four);
    expect(usesOf(four, 'builtin', zones)).toEqual(four);
  });
  it('never widens a model whose zones are gone', () => {
    const uses = [{ id: 'x', zones: [] }, { id: 'y', zones: ['a'] }, { id: 'z', zones: ['a', 'b'] }];
    expect(pruneModels(uses, zones.slice(1))).toEqual([{ id: 'x', zones: [] }, { id: 'z', zones: ['b'] }]);
  });
  it('offers what all of its models find', () => {
    const list = [det('builtin', ['person', 'car']), det('pets', ['cat', 'person'])];
    expect(classesOf([], 'builtin', list)).toEqual(['person', 'car']);
    expect(classesOf([{ id: 'builtin', zones: [] }, { id: 'pets', zones: [] }], 'builtin', list)).toEqual(['person', 'car', 'cat']);
  });
  it('turns on what a new model finds and forgets what nobody finds', () => {
    expect(kindsAfter(['person'], ['person', 'car'], ['person', 'car', 'cat'])).toEqual(['person', 'cat']);
    expect(kindsAfter(['person', 'cat'], ['person', 'car', 'cat'], ['person', 'car'])).toEqual(['person']);
    expect(kindsAfter([], ['person'], ['person', 'cat'])).toEqual([]);
  });
  it('counts the cameras of each model', () => {
    const ch = (enabled: boolean, ...ids: string[]) => ({ deviceId: 'd', channel: 1, enabled, running: false, models: ids.map((id) => ({ id, name: id })) });
    expect(camerasPerModel([ch(true, 'builtin', 'x'), ch(true, 'x'), ch(false, 'x')])).toEqual({ builtin: 1, x: 2 });
  });
});
