// The model library and cloud AI services of the mock core. A key "bad" is
// refused; the library is offline while __vnvrMock.ai.extra.offline is true.

import { currentLanguage } from '../../lib/i18n.svelte.ts';
import { RpcError } from '../client.ts';
import { ErrorCode, type AICloud, type AICloudCheck, type AICloudCheckState, type AICloudService, type AICloudServiceParams, type AIDetector, type AIDraft, type AIDraftTryParams, type AIOwnModel, type AIMarketModel } from '../types.ts';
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

const slug = (s: string) => s.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/đ/g, 'd').replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 32);

/** A drawn worker with a helmet, as a JPEG (a 1×1 one where nothing can be drawn). */
function trialPicture(): string {
  const c = typeof document === 'undefined' ? null : document.createElement('canvas');
  const g = c?.getContext?.('2d');
  if (!c || !g) return '/9j/4AAQSkZJRgABAQEAYABgAAD/2wBDAAgGBgcGBQgHBwcJCQgKDBQNDAsLDBkSEw8UHRofHh0aHBwgJC4nICIsIxwcKDcpLDAxNDQ0Hyc5PTgyPC4zNDL/wAALCAABAAEBAREA/8QAFAABAAAAAAAAAAAAAAAAAAAACf/EABQQAQAAAAAAAAAAAAAAAAAAAAD/2gAIAQEAAD8AVN//2Q==';
  c.width = 960;
  c.height = 540;
  const box = (x: number, y: number, w: number, h: number, f: string, r = 0) => {
    g.fillStyle = f;
    g.beginPath();
    g.roundRect(x, y, w, h, r);
    g.fill();
  };
  box(0, 0, 960, 540, '#5b6b78');
  box(0, 330, 960, 210, '#8a8f8c');
  for (let i = 0; i < 6; i++) box(40 + i * 160, 60, 110, 210, i % 2 ? '#48555f' : '#4f5d68', 4);
  box(690, 180, 60, 250, '#6f5a3c', 6);
  box(384, 250, 88, 150, '#e07a2f', 18);
  box(392, 390, 32, 110, '#2b3a4a', 8);
  box(434, 390, 32, 110, '#2b3a4a', 8);
  box(402, 150, 52, 60, '#c99872', 24);
  box(384, 210, 88, 60, '#e07a2f', 22);
  box(392, 118, 72, 44, '#f4c430', 22);
  return c.toDataURL('image/jpeg', 0.85).split(',')[1]!;
}

export class MockAIExtra {
  offline = false;
  private services: AICloudService[] = [];
  private checks: AICloudCheckState[] = [];
  private stop?: () => void;
  private draft: AIDraft | null = null;
  readonly handlers: Record<string, (p: any) => unknown>;

  constructor(private readonly deps: MockAIDeps, private readonly ai: { detectors: AIDetector[] }) {
    this.handlers = {
      'ai.detectors.addCancel': () => {
        this.stop?.();
        return {};
      },
      // An .onnx file: "unknown" says nothing about itself, "seg" is of a kind VNVR does not run.
      'ai.detectors.draft': async (p: { path?: string; url?: string }) => {
        const file = (p.path ?? p.url ?? '').split(/[/\\]/).pop()!.replace(/[?#].*$/, '');
        if (!/\.onnx$/i.test(file)) throw bad('Choose an .onnx file.');
        if (p.url) await this.progress('', 12_200_000);
        else await this.deps.slow(500);
        if (file.includes('missing')) throw bad('This file does not exist.');
        if (file.includes('seg')) throw bad('This model is made for “{task}”. VNVR uses models that find objects (task “detect”).', { task: 'segment' });
        const name = file.replace(/\.onnx$/i, '').replace(/[_ ]+/g, ' ');
        const base = { id: `${Date.now()}`, file, bytes: 12_200_000, ...(name === 'best' ? {} : { name }) };
        this.draft = file.includes('unknown')
          ? { ...base, formats: ['yolox', 'yolov5'], counts: { yolox: 2, yolov5: 2 } }
          : { ...base, formats: ['yolov8'], counts: { yolov8: 3 }, width: 640, height: 640, fixed: true, labels: ['person', 'helmet', 'no-helmet'] };
        return structuredClone(this.draft);
      },
      'ai.detectors.draftDrop': (p: { id: string }) => {
        if (this.draft?.id === p.id) this.draft = null;
        return {};
      },
      'ai.detectors.draftTry': async (p: AIDraftTryParams) => {
        this.own(p.model);
        await this.deps.slow(900);
        const [a, b] = p.model.detect?.length ? p.model.detect : p.model.labels;
        const seen = p.model.format === 'yolov5' ? [] : [{ class: slug(a ?? 'a'), score: 0.91, box: [0.34, 0.2, 0.52, 0.94] }, { class: slug(b ?? a ?? 'a'), score: 0.78, box: [0.38, 0.2, 0.48, 0.34] }, { class: slug(a ?? 'a'), score: 0.22, box: [0.7, 0.3, 0.8, 0.8] }];
        return { picture: p.picture ?? trialPicture(), seen, ms: 38 };
      },
      'ai.detectors.draftAdd': async (p: { model: AIOwnModel; accept?: boolean }) => {
        if (!p.accept) throw bad('Accept responsibility for the model before adding it.');
        const m = this.own(p.model);
        if (!m.name.trim()) throw bad('Enter a name (up to 64 characters).');
        await this.deps.slow(900);
        let id = slug(m.name) || 'model';
        while (this.ai.detectors.some((d) => d.id === id)) id += '-2';
        const d: AIDetector = { id, kind: 'pack', name: m.name, version: '1.0.0', classes: [...new Set((m.detect?.length ? m.detect : m.labels).map(slug))], bytes: 12_200_000 };
        this.ai.detectors = [...this.ai.detectors, d];
        this.draft = null;
        return structuredClone(d);
      },
      'ai.detectors.export': async (p: { id: string; folder: string }) => {
        const d = this.ai.detectors.find((x) => x.id === p.id);
        if (d?.kind !== 'pack') throw bad('Only a model added to this computer can be saved as a pack.');
        await this.deps.slow(400);
        if (!p.folder.startsWith('/')) throw bad('This folder does not exist.');
        return { path: `${p.folder.replace(/\/$/, '')}/${d.id}-${d.version ?? '1.0.0'}.zip` };
      },
      'ai.market.list': async () => {
        await this.deps.slow(500);
        return { at: new Date().toISOString(), offline: this.offline || undefined, models: MARKET.map((m) => this.seen(m)) };
      },
      'ai.market.install': async (p: { id: string; version: string; accept?: boolean }) => {
        if (!p?.accept) throw bad('Accept responsibility for the model before adding it.');
        const m = MARKET.find((x) => x.id === p.id);
        if (!m) throw bad('This model is no longer in the library.');
        if (m.version !== p.version) throw bad('The library has another version now. Look at it again before installing.');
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

  private own(m: AIOwnModel): AIOwnModel {
    if (!this.draft || m.draft !== this.draft.id) throw bad('This file is no longer open here. Choose it again.');
    if (!m.labels.length) throw bad('Enter the class names, one per line, each up to 64 characters.');
    return m;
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
