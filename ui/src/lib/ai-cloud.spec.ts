import { describe, expect, it } from 'vitest';
import { newCheckId, perDay, serviceHost, serviceUrlOk } from './ai-cloud.ts';
import { SCHEDULES } from './ai-rules.ts';

describe('cloud AI services', () => {
  it('counts the pictures of a day', () => {
    expect(perDay({ every: 60 })).toBe(1440);
    expect(perDay({ every: 60, schedule: SCHEDULES.night })).toBe(720);
    expect(perDay({ every: 3600, schedule: '-'.repeat(168) })).toBe(0);
  });
  it('accepts https anywhere and http only nearby', () => {
    for (const u of ['https://ai.example.com/v1', 'http://192.168.1.5:11434/v1', 'http://localhost:1234/v1', 'http://172.20.0.3/v1', 'http://[::1]:80/v1']) expect(serviceUrlOk(u), u).toBe(true);
    for (const u of ['http://example.com/v1', 'http://172.40.0.3/v1', 'ftp://x', '', 'https://u:p@x.com', 'https://x.com/?key=1']) expect(serviceUrlOk(u), u).toBe(false);
  });
  it('names where pictures go', () => {
    expect(serviceHost({ kind: 'openai' })).toBe('api.openai.com');
    expect(serviceHost({ kind: 'custom', url: 'http://10.0.0.2:11434/v1' })).toBe('10.0.0.2:11434');
  });
  it('gives a check a free id', () => {
    const c = { service: 's1', name: 'a', question: 'b', every: 60, enabled: true };
    expect(newCheckId([{ ...c, id: 'c1' }, { ...c, id: 'c3' }])).toBe('c2');
  });
});
