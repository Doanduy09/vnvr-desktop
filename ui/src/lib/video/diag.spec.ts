import { describe, expect, it } from 'vitest';
import { refusedPort, route, scrub, sentNothing, videoReport } from './diag.ts';

describe('video report', () => {
  it('takes addresses out', () => {
    expect(scrub('dial rtsp://admin:pw@192.168.1.20:554/ch1: refused by 10.0.0.5:554')).toBe('dial <url> refused by <ip>');
    expect(scrub('Chrome/156.0.8078.159 at 12:30:05')).toBe('Chrome/156.0.8078.159 at 12:30:05');
    expect(scrub('read tcp 127.0.0.1:50001->127.0.0.1:51000: i/o timeout')).toBe('read tcp <this computer>-><this computer>: i/o timeout');
    // Edge gives only the major version: it looks like an address.
    expect(scrub('Chrome/142.0.0.0 Edg/142.0.0.0')).toBe('Chrome/142.0.0.0 Edg/142.0.0.0');
  });

  it('names the step and the failures', () => {
    const text = videoReport({ version: '0.5.1', userAgent: 'UA', gpu: 'GPU', codecs: 'avc1', connection: 'direct, local network', stream: 'sub', codec: 'h264', playback: false, step: 'gateway', status: 'reconnecting', attempts: 3, seconds: 20, player: '', video: 'none', history: ['10:00:00 gateway: websocket error'] });
    expect(text).toContain('Connection: direct, local network');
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

describe('a device that sends nothing', () => {
  it('is told from a refusal and from a decoder', () => {
    for (const e of [
      'mse: streams: read tcp 192.168.1.9:50001->192.168.1.20:554: i/o timeout',
      'mse: streams: read tcp 192.168.1.9:50001->192.168.1.20:554: wsarecv: An existing connection was forcibly closed by the remote host.',
      'stream: media server: mse: streams: read tcp 127.0.0.1:50001->127.0.0.1:51000: read: connection reset by peer',
      'mse: streams: dial tcp 192.168.1.20:554: i/o timeout',
      'mse: streams: EOF',
    ]) expect(sentNothing(e), e).toBe(true);
    for (const e of [
      'mse: streams: dial tcp 192.168.1.20:554: connect: connection refused',
      'mse: streams: wrong user/pass',
      'The video stream could not be decoded.',
      'stream: convert: too many videos at once',
    ]) expect(sentNothing(e), e).toBe(false);
  });

  it('is reached some way, told without its address', () => {
    expect(route({ host: '192.168.1.20' })).toBe('direct, local network');
    expect(route({ host: '203.0.113.7' })).toBe('direct, internet address');
    expect(route({ host: '100.70.1.2' })).toBe('direct, VPN or carrier address');
    expect(route({ host: 'shop.example.net' })).toBe('direct, host name');
    expect(route({ host: 'fe80::1' })).toBe('direct, IPv6 address');
    expect(route({ host: '', link: 'dahua-p2p' })).toBe('vendor P2P (dahua-p2p)');
    expect(route({ host: '192.168.1.20', remote: {} })).toBe('through a Hub');
    expect(route(undefined)).toBe('not known');
  });
});
