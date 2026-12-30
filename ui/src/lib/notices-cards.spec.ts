import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { CoreClient } from '../core/client.ts';
import type { NoticeItem } from '../core/types.ts';
import { app } from './app.svelte.ts';
import { flows } from './flows/flows.svelte.ts';

const sounds = vi.hoisted(() => ({ ding: vi.fn(), chime: vi.fn() }));
vi.mock('./chime.ts', () => sounds);
const { notices } = await import('./notices.svelte.ts');

let push: (n: NoticeItem) => void, changed: (unread: number) => void, id = 0, clock = Date.now();
const item = (p: Partial<NoticeItem> = {}): NoticeItem => ({ id: ++id, kind: 'scenario', level: 'info', params: { text: 'x' }, at: new Date().toISOString(), read: false, ...p });

beforeEach(() => {
  vi.useFakeTimers();
  vi.setSystemTime((clock += 1e6));
  sounds.ding.mockClear();
  sounds.chime.mockClear();
  notices.cards = [];
  notices.open = false;
  notices.sound = true;
  const core = {
    onNotice: (f: (x: { item: NoticeItem; unread: number }) => void) => (push = (n) => f({ item: n, unread: 1 })),
    onNoticesChanged: (f: (n: number) => void) => (changed = f),
    listNotices: async () => ({ items: [], unread: 0 }),
    markNoticesRead: async () => ({ unread: 0 }),
  };
  notices.init(core as unknown as CoreClient);
});
afterEach(() => vi.useRealTimers());

describe('cards of new notifications', () => {
  it('shows a card with a ding, and takes it away by itself', () => {
    push(item());
    expect(notices.cards).toHaveLength(1);
    expect(sounds.ding).toHaveBeenCalledOnce();
    vi.advanceTimersByTime(8100);
    expect(notices.cards).toHaveLength(0);
  });
  it('stays while the pointer is on it', () => {
    push(item());
    notices.hold(notices.cards[0]!);
    vi.advanceTimersByTime(60_000);
    expect(notices.cards).toHaveLength(1);
    notices.release(notices.cards[0]!);
    vi.advanceTimersByTime(8100);
    expect(notices.cards).toHaveLength(0);
  });
  it('keeps three cards and makes one sound of a burst', () => {
    for (let i = 0; i < 5; i++) push(item());
    expect(notices.cards.map((n) => n.id)).toEqual([id - 2, id - 1, id]);
    expect(sounds.ding).toHaveBeenCalledOnce();
  });
  it('is silent with the sound off, except for an urgent one', () => {
    notices.sound = false;
    push(item());
    expect(sounds.ding).not.toHaveBeenCalled();
    push(item({ params: { text: 'x', loud: '1' } }));
    expect(sounds.chime).toHaveBeenCalledOnce();
  });
  it('shows no card over the open list, and none left once all is read', () => {
    notices.open = true;
    push(item());
    expect(notices.cards).toHaveLength(0);
    notices.open = false;
    push(item());
    changed(0);
    expect(notices.cards).toHaveLength(0);
  });
  it('opens the run a scenario tells of, and the visits of a vehicle', () => {
    const open = vi.spyOn(flows, 'openRun').mockResolvedValue();
    const n = item({ link: 'scenarios', params: { text: 'x', flow: 'f1', run: '7' } });
    push(n);
    notices.follow(n);
    expect(app.page).toBe('scenarios');
    expect(open).toHaveBeenCalledWith('f1', 7);
    expect(notices.cards).toHaveLength(0);
    notices.follow(item({ kind: 'vehicle.pass', link: 'ai/vehicles' }));
    expect([app.page, app.aiTab, app.aiVehicleTab]).toEqual(['ai', 'vehicles', 'history']);
  });
});
