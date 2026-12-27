import { describe, expect, it } from 'vitest';
import { formatCpu, formatMemory, usageTotal } from './usage.ts';

describe('usage', () => {
  it('adds the three parts', () => {
    const part = (cpu: number, memory: number) => ({ cpu, memory });
    expect(usageTotal({ app: part(1, 10), service: part(2, 20), helpers: part(3, 30) })).toEqual({ cpu: 6, memory: 60 });
  });

  it('writes short numbers', () => {
    expect(formatMemory(850 * 1024 * 1024)).toBe('850 MB');
    expect(formatMemory(1536 * 1024 * 1024)).toBe('1.5 GB');
    expect(formatCpu(3.25)).toBe('3.3%');
    expect(formatCpu(42.6)).toBe('43%');
  });
});
