// The model market and cloud AI services of the mock core. A key "bad" is
// refused; the market is offline while __vnvrMock.ai.extra.offline is true.

import { currentLanguage } from '../../lib/i18n.svelte.ts';
import { RpcError } from '../client.ts';
import { ErrorCode, type AICloud, type AICloudCheck, type AICloudCheckState, type AICloudService, type AICloudServiceParams, type AIDetector, type AIMarketModel } from '../types.ts';
import type { MockAIDeps } from './ai.ts';

/** Sample text of an AI, which answers in the language of the question. */
const say = (en: string, vi: string) => (currentLanguage() === 'vi' ? vi : en);

const bad = (msg: string, data?: Record<string, string>) => new RpcError(ErrorCode.Invalid, msg, data);

const MARKET: AIMarketModel[] = [
  { id: 'yolox-s-pets', name: 'Dogs and cats', version: '1.1.0', license: 'Apache-2.0', author: 'Megvii (YOLOX)', homepage: 'https://github.com/Megvii-BaseDetection/YOLOX', bytes: 35_858_002, classes: ['cat', 'dog'],
    description: { en: 'Finds dogs and cats, in a yard or indoors, by day and in infrared pictures with enough light.', vi: 'Tìm chó và mèo, ngoài sân hoặc trong nhà, ban ngày và hình hồng ngoại đủ sáng.' } },
  { id: 'yolox-s-phone', name: 'Phone', version: '1.0.0', license: 'Apache-2.0', author: 'Megvii (YOLOX)', homepage: 'https://github.com/Megvii-BaseDetection/YOLOX', bytes: 35_858_002, classes: ['phone'],
    description: { en: 'Finds phones in the picture, for example in a hand or on a desk. Works best on a zone close to the camera with the sharp picture on.', vi: 'Tìm điện thoại trong khung hình, ví dụ trên tay hoặc trên bàn. Hợp nhất với vùng gần camera và bật hình nét.' } },
  { id: 'yolox-tiny-traffic', name: 'People and vehicles, light', version: '1.0.0', license: 'Apache-2.0', author: 'Megvii (YOLOX)', homepage: 'https://github.com/Megvii-BaseDetection/YOLOX', bytes: 20_219_662, classes: ['bicycle', 'bus', 'car', 'motorcycle', 'person', 'truck'],
    description: { en: 'Finds people and vehicles with less work than YOLOX-s: for cameras that look at something close and well lit.', vi: 'Tìm người và xe, nhẹ hơn YOLOX-s: cho camera nhìn gần và đủ sáng.' } },
  { id: 'smoke-fire', name: 'Smoke and fire', version: '2.0.0', license: 'MIT', author: 'Demo author', homepage: 'https://example.org', bytes: 12_100_000, classes: ['fire', 'smoke'], tooNew: true,
    description: { en: 'Finds open flames and smoke. It does not replace a fire alarm.', vi: 'Tìm lửa và khói. Không thay cho thiết bị báo cháy.' } },
];

export class MockAIExtra {
  offline = false;
  private services: AICloudService[] = [];
  private checks: AICloudCheckState[] = [];
  private stop?: () => void;
  readonly handlers: Record<string, (p: any) => unknown>;

  constructor(private readonly deps: MockAIDeps, private readonly ai: { detectors: AIDetector[] }) {
    this.handlers = {
      'ai.detectors.addCancel': () => {
        this.stop?.();
        return {};
      },
      'ai.market.list': async () => {
        await this.deps.slow(500);
        return { at: new Date().toISOString(), offline: this.offline || undefined, models: MARKET.map((m) => this.seen(m)) };
      },
      'ai.market.install': async (p: { id: string; version: string; accept?: boolean }) => {
        if (!p?.accept) throw bad('Accept responsibility for the model before adding it.');
        const m = MARKET.find((x) => x.id === p.id);
        if (!m) throw bad('This model is no longer in the market.');
        if (m.version !== p.version) throw bad('The market has another version now. Look at it again before installing.');
        if (this.seen(m).state === 'other') throw bad('A model you added yourself has the same id. Remove it first.');
        await this.progress(m.id, m.bytes);
        const d: AIDetector = { id: m.id, kind: 'pack', name: m.name, version: m.version, license: m.license, source: m.homepage, classes: [...m.classes], bytes: m.bytes, market: true };
        this.ai.detectors = [...this.ai.detectors.filter((x) => x.id !== m.id), d];
        return structuredClone(d);
      },
      'ai.cloud.list': () => this.list(),
      'ai.cloud.service.set': async (p: AICloudServiceParams) => {
        if (!p?.accept) throw bad('Confirm that pictures may be sent to this AI provider.');
        const old = this.services.find((s) => s.id === p.id);
        if (!p.key && p.kind !== 'custom' && !(old?.kind === p.kind)) throw bad("Enter the provider's API key.");
        await this.deps.slow(900);
        if (p.key === 'bad') throw bad('The AI provider refused: {error}', { error: '401 Incorrect API key provided' });
        const s: AICloudService = { id: old?.id ?? `s${this.services.length + 1}`, kind: p.kind, name: p.name, url: p.url, model: p.model, dailyMax: p.dailyMax, hasKey: !!p.key || !!old?.hasKey, today: old?.today ?? 0 };
        this.services = old ? this.services.map((x) => (x.id === s.id ? s : x)) : [...this.services, s];
        return this.list();
      },
      'ai.cloud.service.remove': (p: { id: string }) => {
        if (this.checks.some((c) => c.service === p.id)) throw bad('A camera still uses this AI provider. Remove its questions first.');
        this.services = this.services.filter((s) => s.id !== p.id);
        return this.list();
      },
      'ai.cloud.checks.set': (p: { deviceId: string; channel: number; checks: AICloudCheck[]; accept?: boolean }) => {
        if (p.checks.length && !p.accept) throw bad('Confirm that pictures may be sent to this AI provider.');
        if (p.checks.some((c) => !this.services.some((s) => s.id === c.service))) throw bad('Choose an AI provider.');
        const old = this.checks;
        this.checks = [
          ...old.filter((c) => c.deviceId !== p.deviceId || c.channel !== p.channel),
          ...p.checks.map((c) => ({ ...structuredClone(c), deviceId: p.deviceId, channel: p.channel })),
        ];
        return this.list();
      },
      'ai.cloud.checks.test': async (p: { accept?: boolean }) => {
        if (!p.accept) throw bad('Confirm that pictures may be sent to this AI provider.');
        await this.deps.slow(1100);
        return { answer: 'no', reason: say('Nobody is holding a phone', 'Không thấy ai cầm điện thoại'), ms: 1240 };
      },
    };
  }

  get serviceList(): readonly AICloudService[] {
    return this.services;
  }

  private list(): AICloud {
    return structuredClone({ services: this.services, checks: this.checks });
  }

  private seen(m: AIMarketModel): AIMarketModel {
    const have = this.ai.detectors.find((d) => d.id === m.id);
    if (!have) return structuredClone(m);
    return { ...structuredClone(m), installed: have.version, state: !have.market ? 'other' : have.version === m.version ? 'installed' : 'update' };
  }

  /** A download that can be stopped. */
  async progress(id: string, total: number): Promise<void> {
    let stopped = false;
    this.stop = () => (stopped = true);
    for (let i = 1; i <= 10; i++) {
      await this.deps.slow(250);
      if (stopped) throw bad('Stopped. Nothing was added.');
      this.deps.emit({ method: 'ai.detectors.addProgress', params: { id: id || undefined, done: (total * i) / 10, total } });
    }
    await this.deps.slow(600);
    this.stop = undefined;
  }

  seedDemo(): void {
    this.ai.detectors.push({ id: 'yolox-s-pets', kind: 'pack', name: 'Dogs and cats', version: '1.0.0', license: 'Apache-2.0', source: 'https://github.com/Megvii-BaseDetection/YOLOX', classes: ['cat', 'dog'], bytes: 35_858_002, market: true });
    this.services.push({ id: 's1', kind: 'gemini', name: 'Google Gemini', model: 'gemini-flash-latest', dailyMax: 1000, hasKey: true, today: 214 });
    this.checks.push({ id: 'c1', service: 's1', name: say('Using a phone', 'Dùng điện thoại'), question: say('Is someone holding or looking at a phone?', 'Có ai đang cầm hoặc nhìn điện thoại không?'), every: 60, enabled: true, deviceId: 'dwh01', channel: 2, lastAt: new Date(Date.now() - 40_000).toISOString(), answer: 'no', reason: say('Two people are working at computers', 'Hai người đang làm việc trên máy tính') });
  }
}
