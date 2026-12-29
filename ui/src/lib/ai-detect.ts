// What a camera detects, by thing instead of by model: the user picks "phone"
// and VNVR finds the model that knows it, on this computer or in the library.
import type { AIDetector, AIMarketModel, AIModelUse, Zone } from '../core/types.ts';
import { addModel, classesOf, kindsAfter, usesOf } from './ai-models.ts';
import { kindChoices } from './zones.ts';

export interface Thing {
  cls: string;
  /** The model that finds it: on this computer, or to install. */
  detector?: AIDetector;
  market?: AIMarketModel;
  /** The camera reports it now. */
  on: boolean;
}

export interface Chosen {
  models: AIModelUse[];
  kinds: string[];
}

/** kinds with "everything" written as [], as the core keeps it. */
export function tidyKinds(kinds: readonly string[], classes: readonly string[]): string[] {
  const all = kindChoices(classes);
  return all.every((c) => kinds.includes(c)) ? [] : all.filter((c) => kinds.includes(c));
}

/** The kinds a model reports, in the words of the settings. */
export const kindsOf = (d: AIDetector | undefined): string[] => (d ? kindChoices(d.classes) : []);

/**
 * Everything this computer or the market can find. Of several models, the
 * camera's own comes first, then the default one, then those here, then the market.
 */
export function things(cur: Chosen, active: string, zones: readonly Zone[], detectors: readonly AIDetector[], market: readonly AIMarketModel[]): Thing[] {
  const used = usesOf(cur.models, active, zones).map((u) => u.id);
  const rank = (d: AIDetector) => (used.includes(d.id) ? 0 : d.id === active ? 1 : d.kind === 'builtin' ? 2 : 3);
  const out = new Map<string, Thing>();
  for (const d of detectors.filter((x) => !x.error).sort((a, b) => rank(a) - rank(b)))
    for (const cls of kindsOf(d)) if (!out.has(cls)) out.set(cls, { cls, detector: d, on: used.includes(d.id) && (!cur.kinds.length || cur.kinds.includes(cls)) });
  for (const m of market)
    if (!m.tooNew && !m.state) for (const cls of kindChoices(m.classes)) if (!out.has(cls)) out.set(cls, { cls, market: m, on: false });
  return [...out.values()];
}

/** Turns on one thing: its model joins the camera, and reports only that of what it brings. */
export function addThing(cur: Chosen, cls: string, id: string, active: string, zones: readonly Zone[], detectors: readonly AIDetector[]): Chosen {
  const before = classesOf(cur.models, active, detectors);
  const had = cur.kinds.length ? cur.kinds : kindChoices(before);
  const models = usesOf(cur.models, active, zones).some((u) => u.id === id) ? cur.models.map((m) => ({ ...m })) : addModel(cur.models, id, active, zones);
  return { models, kinds: tidyKinds([...had, cls], classesOf(models, active, detectors)) };
}

/** Replaces the camera's models; what a new one finds is reported, what nobody finds is dropped. */
export function withModels(cur: Chosen, models: AIModelUse[], active: string, detectors: readonly AIDetector[]): Chosen {
  return { models, kinds: kindsAfter(cur.kinds, classesOf(cur.models, active, detectors), classesOf(models, active, detectors)) };
}
