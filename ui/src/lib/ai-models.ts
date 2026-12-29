// Which models look at a camera, and where (AIChannelConfig.models). An empty
// list means the computer's default model, in all of the camera's zones.

import type { AIChannelState, AIDetector, AIModelUse, Zone } from '../core/types.ts';
import { areasOf, kindChoices } from './zones.ts';

export const MAX_MODELS = 4;

const areaIds = (zones: readonly Zone[]) => areasOf(zones).map((z) => z.id);

/** The models of a camera spelled out: the default one works in every zone. */
export function usesOf(models: readonly AIModelUse[], active: string, zones: readonly Zone[]): AIModelUse[] {
  return models.length ? models.map((m) => ({ id: m.id, zones: [...m.zones] })) : [{ id: active, zones: areaIds(zones) }];
}

/** Adds a model beside the ones in use; it starts in the zones there are. */
export function addModel(models: readonly AIModelUse[], id: string, active: string, zones: readonly Zone[]): AIModelUse[] {
  const cur = usesOf(models, active, zones);
  if (cur.length >= MAX_MODELS || cur.some((m) => m.id === id)) return cur;
  return [...cur, { id, zones: areaIds(zones) }];
}

/** Forgets zones that are gone. A model that worked only there goes too, as in the core. */
export function pruneModels(models: readonly AIModelUse[], zones: readonly Zone[]): AIModelUse[] {
  const ids = areaIds(zones);
  return models
    .map((m) => ({ id: m.id, zones: m.zones.filter((z) => ids.includes(z)), had: m.zones.length }))
    .filter((m) => !m.had || m.zones.length)
    .map(({ id, zones }) => ({ id, zones }));
}

/** Everything the camera's models can report. */
export function classesOf(models: readonly AIModelUse[], active: string, detectors: readonly AIDetector[]): string[] {
  const ids = models.length ? models.map((m) => m.id) : [active];
  return [...new Set(ids.flatMap((id) => detectors.find((d) => d.id === id)?.classes ?? []))];
}

/** The chosen kinds after the models changed: what a new model finds is on, what nobody finds is gone. Empty: everything. */
export function kindsAfter(kinds: readonly string[], before: readonly string[], after: readonly string[]): string[] {
  if (!kinds.length) return [];
  const was = kindChoices(before);
  const now = kindChoices(after);
  const next = now.filter((k) => kinds.includes(k) || !was.includes(k));
  return next.length === now.length ? [] : next;
}

/** How many cameras with AI on use each model. */
export function camerasPerModel(channels: readonly AIChannelState[]): Record<string, number> {
  const n: Record<string, number> = {};
  for (const c of channels) if (c.enabled) for (const m of c.models ?? []) n[m.id] = (n[m.id] ?? 0) + 1;
  return n;
}
