import { describe, expect, it } from 'vitest';
import { FIRST_MS, Machine, NATIVE_STEADY_MS, NativeChoice, pictureLost, STILL_MS, trouble, type Situation } from './native-choice.ts';

const good: Situation = { available: true, under: true, playback: false, remote: false, sound: false, hevc: true, avoid: false };

describe('the own player', () => {
  it('takes H.265 live tiles and nothing else', () => {
    const c = new NativeChoice();
    expect(c.wants(good)).toBe(true);
    for (const no of [{ available: false }, { under: false }, { playback: true }, { remote: true }, { sound: true }, { hevc: false }, { avoid: true }]) {
      expect(c.wants({ ...good, ...no })).toBe(false);
    }
  });

  it('gives way to the webview when it shows nothing', () => {
    const c = new NativeChoice();
    expect(c.failed(0)).toBe(true);
    expect(c.wants(good)).toBe(false);
  });

  it('is not tried again on a stream only the webview played', () => {
    const c = new NativeChoice();
    expect(c.webviewPlays()).toBe(false);
    c.failed(0);
    expect(c.webviewPlays()).toBe(true);
    c.webviewFailed();
    expect(c.webviewPlays()).toBe(false);
    c.failed(5000); // it did play: the stream is fine
    expect(c.webviewPlays()).toBe(false);
  });

  it('is tried again when the webview had no picture either', () => {
    const c = new NativeChoice();
    c.failed(0);
    c.webviewFailed();
    expect(c.wants(good)).toBe(true);
  });

  it('stays after a long play and one break, and is given up when pictures keep breaking off', () => {
    const c = new NativeChoice();
    expect(c.failed(NATIVE_STEADY_MS)).toBe(false);
    expect(c.failed(3000)).toBe(false);
    expect(c.wants(good)).toBe(true);
    expect(c.failed(3000)).toBe(true);
    c.webviewFailed();
    expect(c.wants(good)).toBe(false);
  });

  it('waits for a camera that is away, lets the webview try, and gets the tile back', () => {
    const c = new NativeChoice();
    const why = 'native: open: Server returned 5XX Server Error reply';
    expect(c.failed(0, why)).toBe(false);
    expect(c.failed(0, why)).toBe(false);
    expect(c.failed(0, why)).toBe(true);
    expect(c.webviewPlays()).toBe(false); // not the player's fault: not remembered
    expect(c.takeBack()).toBe(true);
    expect(c.wants(good)).toBe(true);
    // Only the webview is ever served: it keeps the tile.
    for (let i = 0; i < 3; i++) c.failed(0, why);
    expect(c.wants(good)).toBe(false);
    expect(c.takeBack()).toBe(false);
  });
});

describe('trouble', () => {
  it('waits for a first picture, but not for ever', () => {
    expect(trouble({ frames: 0, ended: false, error: '' }, FIRST_MS - 1)).toBe('');
    expect(trouble({ frames: 0, ended: false, error: '' }, FIRST_MS + 1)).not.toBe('');
    expect(trouble({ frames: 0, ended: true, error: 'open: 5XX' }, 0)).toBe('open: 5XX');
  });

  it('sees a picture that stands still', () => {
    expect(trouble({ frames: 9, ended: false, error: '' }, STILL_MS - 1)).toBe('');
    expect(trouble({ frames: 9, ended: false, error: '' }, STILL_MS + 1)).toBe('the picture stopped');
  });
});

describe('what the failures say about the computer', () => {
  it('gives the player up without a decoder, but not for one odd stream', () => {
    expect(new Machine().failed('no hardware decoder for this video', 0)).toBe(true);
    const m = new Machine();
    m.picture();
    expect(m.failed('no hardware decoder for this video', 0)).toBe(false);
  });

  it('gives it up after three crashes, each ending many tiles', () => {
    const m = new Machine();
    for (const t of [0, 10, 20, 10_000, 10_010]) expect(m.failed('the player stopped draw 0x1', t)).toBe(false);
    expect(m.failed('the player stopped', 20_000)).toBe(true);
  });

  it('gives it up when its window is covered again', () => {
    const m = new Machine();
    expect(m.failed('the window is covered', 0)).toBe(false);
    expect(m.failed('the window is covered', 9000)).toBe(true);
  });

  it('opens the next session at once when one has run for hours', () => {
    const c = new NativeChoice();
    expect(c.failed(NATIVE_STEADY_MS, 'native: time for a new session')).toBe(false);
    expect(pictureLost('native: time for a new session')).toBe(false);
    expect(pictureLost('native: the player stopped draw 0x1')).toBe(true);
  });
});
