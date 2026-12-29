import { describe, expect, it } from 'vitest';
import { formatPercent, formatMemory, meters, shortMemory, steps, usageTotal } from './usage.ts';

describe('usage', () => {
  it('adds the three parts', () => {
    const part = (cpu: number, memory: number) => ({ cpu, memory });
    expect(usageTotal({ app: part(1, 10), service: part(2, 20), helpers: part(3, 30) })).toEqual({ cpu: 6, memory: 60, gpu: null });
  });

  it('adds the GPU only where it is measured', () => {
    const part = (gpu: number | null) => ({ cpu: 0, memory: 0, gpu });
    expect(usageTotal({ app: part(5), service: part(0), helpers: part(12) }).gpu).toBe(17);
    expect(usageTotal({ app: part(null), service: part(null), helpers: part(null) }).gpu).toBeNull();
  });

  it('fills each meter against the whole computer', () => {
    const none = { cpu: 0, memory: 0 };
    const u = { app: { cpu: 72, memory: 2 * 1024 ** 3, gpu: 95 }, service: none, helpers: none, memoryTotal: 8 * 1024 ** 3 };
    expect(meters(u)).toEqual([
      { name: 'CPU', level: 72, text: '72%', short: '72', unit: '%', tone: 'warn' },
      { name: 'RAM', level: 25, text: '2.0 GB', short: '2.0', unit: 'GB', tone: '' },
      { name: 'GPU', level: 95, text: '95%', short: '95', unit: '%', tone: 'danger' },
    ]);
    expect(meters({ app: { cpu: 130, memory: 5 }, service: none, helpers: none }).map((m) => [m.name, m.level])).toEqual([['CPU', 100], ['RAM', 0]]);
  });

  it('lights whole steps', () => {
    expect([0, 5, 17, 20, 50, 94, 100].map(steps)).toEqual([1, 1, 1, 2, 4, 8, 8]);
  });

  it('writes short numbers', () => {
    expect(formatMemory(850 * 1024 * 1024)).toBe('850 MB');
    expect(formatMemory(1536 * 1024 * 1024)).toBe('1.5 GB');
    expect([0.3, 9.96, 12.4].map((gb) => shortMemory(gb * 1024 ** 3))).toEqual(['0.3', '10', '12']);
    expect(formatPercent(3.25)).toBe('3.3%');
    expect(formatPercent(42.6)).toBe('43%');
  });
});
