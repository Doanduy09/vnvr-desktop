// Turning on what a camera lacks for a scenario.
import type { CoreClient } from '../../core/client.ts';
import type { AIChannelConfig, AIModule, AISettingsPatch, FlowNeed } from '../../core/types.ts';
import { addThing, tidyKinds, withModels, type Chosen } from '../ai-detect.ts';
import { classesOf, usesOf, MAX_MODELS } from '../ai-models.ts';
import { AI_KINDS, sameClass } from '../zones.ts';
import { camKey, type FlowData } from './blocks.ts';

const covers = (classes: readonly string[], cls: string) => (cls === 'vehicle' ? classes.some((c) => c !== 'person' && AI_KINDS.some((k) => sameClass(k, c))) : classes.some((c) => sameClass(c, cls)));
/** A model on this computer that finds cls. */
export const modelFor = (d: FlowData, cls: string) =>
  [...d.detectors].sort((a, b) => Number(b.id === d.active) - Number(a.id === d.active)).find((m) => !m.error && covers(m.classes, cls));

/** The app can do it: the others need the user (draw a zone, add a model). */
export const fixable = (x: FlowNeed, d: FlowData) => (x.what === 'model' ? !!modelFor(d, x.class ?? '') : x.what !== 'rule' && x.what !== 'camera');

/** The change to one camera's settings; null when it would need more models than a camera may have. */
export function patchFor(cfg: AIChannelConfig, needs: readonly FlowNeed[], d: FlowData): Omit<AISettingsPatch, 'deviceId' | 'channel'> | null {
  let cur: Chosen = { models: cfg.models ?? [], kinds: cfg.kinds };
  const p: Omit<AISettingsPatch, 'deviceId' | 'channel'> = { enabled: true };
  let changed = false;
  for (const x of needs) {
    if (x.what === 'plates') p.plates = true;
    if (x.what === 'people') p.people = true;
    if (x.what !== 'model' && x.what !== 'kind') continue;
    const cls = x.class ?? '';
    const have = classesOf(cur.models, d.active, d.detectors);
    if (!covers(have, cls)) {
      const m = modelFor(d, cls);
      if (!m) continue;
      if (usesOf(cur.models, d.active, cfg.zones).length >= MAX_MODELS) return null;
      cur = cls === 'vehicle' ? withModels(cur, [...usesOf(cur.models, d.active, cfg.zones), { id: m.id, zones: [] }], d.active, d.detectors) : addThing(cur, cls, m.id, d.active, cfg.zones, d.detectors);
      changed = true;
    }
    if (cur.kinds.length && !covers(cur.kinds, cls)) {
      const add = cls === 'vehicle' ? AI_KINDS.filter((k) => k !== 'person') : [cls];
      cur = { ...cur, kinds: tidyKinds([...cur.kinds, ...add], classesOf(cur.models, d.active, d.detectors)) };
      changed = true;
    }
  }
  if (changed) Object.assign(p, { models: cur.models, kinds: cur.kinds });
  return p;
}

/** Applies everything that can be; false when a camera has no room for another model. */
export async function applyNeeds(core: CoreClient, needs: readonly FlowNeed[], d: FlowData): Promise<boolean> {
  const todo = needs.filter((x) => fixable(x, d));
  for (const m of new Set(todo.filter((x) => x.what === 'module').map((x) => x.class as AIModule))) await core.aiSetModule(m, true);
  const cams = new Map<string, FlowNeed[]>();
  for (const x of todo) if (x.what !== 'module') cams.set(camKey(x.cam), [...(cams.get(camKey(x.cam)) ?? []), x]);
  let room = true;
  for (const l of cams.values()) {
    const { device: deviceId, channel } = l[0]!.cam;
    const p = patchFor((await core.getAISettings(deviceId, channel)).config, l, d);
    if (p) await core.patchAISettings({ deviceId, channel, ...p });
    else room = false;
  }
  return room;
}
