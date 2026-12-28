import { describe, expect, it } from 'vitest';
import { refusedPort, scrub, videoReport } from './diag.ts';

describe('video report', () => {
  it('takes addresses out', () => {
    expect(scrub('dial rtsp://admin:pw@192.168.1.20:554/ch1: refused by 10.0.0.5:554')).toBe('dial <url> refused by <ip>');
    expect(scrub('Chrome/156.0.8078.159 at 12:30:05')).toBe('Chrome/156.0.8078.159 at 12:30:05');
    // Edge gives only the major version: it looks like an address.
    expect(scrub('Chrome/142.0.0.0 Edg/142.0.0.0')).toBe('Chrome/142.0.0.0 Edg/142.0.0.0');
  });

  it('names the step and the failures', () => {
    const text = videoReport({ version: '0.5.1', userAgent: 'UA', gpu: 'GPU', codecs: 'avc1', stream: 'sub', codec: 'h264', playback: false, step: 'gateway', status: 'reconnecting', attempts: 3, seconds: 20, player: '', video: 'none', history: ['10:00:00 gateway: websocket error'] });
    expect(text).toContain('Stuck at: gateway (reconnecting, try 3, 20 s without a picture)');
    expect(text).toContain('  10:00:00 gateway: websocket error');
  });
});

describe('a camera that turns video away', () => {
  it('names the port, on Windows and elsewhere', () => {
    expect(refusedPort('mse: streams: dial tcp 192.168.1.20:554: connectex: No connection could be made because the target machine actively refused it.')).toBe(554);
    expect(refusedPort('mse: streams: dial tcp 192.168.1.20:10554: connect: connection refused')).toBe(10554);
  });
  it('is not a tunnel on this computer, a timeout or a player error', () => {
    expect(refusedPort('mse: streams: dial tcp 127.0.0.1:51000: connect: connection refused')).toBe(0);
    expect(refusedPort('mse: streams: dial tcp 192.168.1.20:554: i/o timeout')).toBe(0);
    expect(refusedPort('native: no picture')).toBe(0);
  });
});
