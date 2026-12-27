import { describe, expect, it } from 'vitest';
import { HevcFailures, plan } from './codec.ts';
import { hasVideoCodec } from './mse.ts';
import type { StreamKind } from '../../core/types.ts';

const h265 = (...which: StreamKind[]) => (s: StreamKind) => which.includes(s);

const yes = () => true;
const no = () => false;

describe('what to open', () => {
  it('opens what was asked for where it plays', () => {
    expect(plan('main', h265('main'), yes, () => false)).toEqual({ stream: 'main', transcode: false });
    expect(plan('main', h265(), no, () => false)).toEqual({ stream: 'main', transcode: false });
  });

  it('converts H.265 that cannot play, and takes SD when that fails', () => {
    expect(plan('main', h265('main'), no, () => false)).toEqual({ stream: 'main', transcode: true });
    expect(plan('main', h265('main'), no, (s) => s === 'main')).toEqual({ stream: 'sub', transcode: false });
    expect(plan('sub', h265('main', 'sub'), no, () => false)).toEqual({ stream: 'sub', transcode: true });
  });

  it('converts only the stream that did not decode', () => {
    const but = (bad: StreamKind) => (s: StreamKind) => s !== bad;
    expect(plan('main', h265('main', 'sub'), but('main'), no)).toEqual({ stream: 'main', transcode: true });
    expect(plan('main', h265('main', 'sub'), but('main'), yes)).toEqual({ stream: 'sub', transcode: false });
    expect(plan('sub', h265('main', 'sub'), but('main'), no)).toEqual({ stream: 'sub', transcode: false });
  });

  it('gives up when neither can be shown', () => {
    expect(plan('main', h265('main', 'sub'), no, () => true)).toBeNull();
    expect(plan('sub', h265('sub'), no, () => true)).toBeNull();
  });
});

describe('a stream with video', () => {
  it('is told apart from sound alone', () => {
    expect(hasVideoCodec('video/mp4; codecs="flac"')).toBe(false);
    expect(hasVideoCodec('video/mp4; codecs="mp4a.40.2"')).toBe(false);
    for (const c of ['avc1.640029,flac', 'hvc1.1.6.L153.B0', 'av01.0.08M.08']) {
      expect(hasVideoCodec(`video/mp4; codecs="${c}"`)).toBe(true);
    }
  });
});

describe('H.265 the webview says it plays but does not decode', () => {
  const none = { pictures: false, steady: false };

  it('is not tried again once no decoder took it', () => {
    const f = new HevcFailures();
    expect(f.has('a')).toBe(false);
    expect(f.add('a', { code: 4, ...none })).toBe(true);
    expect(f.has('a')).toBe(true);
    expect(f.has('b')).toBe(false);
  });

  it('gets a second try after any other failure', () => {
    const f = new HevcFailures();
    expect(f.add('a', { code: 3, ...none })).toBe(false);
    expect(f.add('a', { code: 3, pictures: true, steady: false })).toBe(true);
    expect(f.add('b', { code: 0, ...none })).toBe(false);
    expect(f.add('b', { code: 0, ...none })).toBe(true);
  });

  it('is kept when it fails now and then after playing well', () => {
    const f = new HevcFailures();
    for (let i = 0; i < 5; i++) expect(f.add('a', { code: 3, pictures: true, steady: true })).toBe(false);
  });

  it('can be forgotten', () => {
    const f = new HevcFailures();
    f.add('a', { code: 4, ...none });
    f.forget('a');
    expect(f.has('a')).toBe(false);
    expect(f.add('a', { code: 3, ...none })).toBe(false);
  });
});
