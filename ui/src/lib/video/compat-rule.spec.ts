import { describe, expect, it } from 'vitest';
import { blindBreak, BlindStrikes, type Break } from './compat-rule.ts';

const base: Break = { converting: false, step: 'decode', closed: false, detail: '', steady: false };

describe('going to compatibility mode', () => {
  it('takes three failures to decode in a row', () => {
    const s = new BlindStrikes();
    expect(s.add('a', base)).toBe(false);
    expect(s.add('a', base)).toBe(false);
    expect(s.add('b', base)).toBe(false);
    expect(s.add('a', base)).toBe(true);
  });

  it('starts again after it played well', () => {
    const s = new BlindStrikes();
    s.add('a', base);
    s.add('a', base);
    expect(s.add('a', { ...base, steady: true })).toBe(false);
  });

  it('does not blame a camera or a network that is away', () => {
    for (const step of ['service', 'gateway', 'format', 'data', 'keyframe'] as const) expect(blindBreak({ ...base, step })).toBe(false);
    expect(blindBreak({ ...base, closed: true })).toBe(false);
    expect(blindBreak({ ...base, step: 'screen' })).toBe(false);
    expect(blindBreak({ ...base, converting: true, closed: true, detail: 'core: stream: the source of the converted video stopped: EOF' })).toBe(false);
  });

  it('counts a converted video that shows and then breaks off', () => {
    expect(blindBreak({ ...base, converting: true, step: 'screen' })).toBe(true);
    expect(blindBreak({ ...base, converting: true, closed: true, detail: 'core: stream: the converted video ended: EOF' })).toBe(true);
  });
});
