import { afterEach, describe, expect, it, vi } from 'vitest';
import { CoreClient, RpcError } from '../client.ts';
import { ErrorCode, type HubStatus, type RemoteHub } from '../types.ts';
import { MockCore } from './index.ts';
import { hubDeviceErrorText, hubManageBlock, viewedHub } from '../../lib/hub.ts';

let mock: MockCore;
afterEach(() => {
  mock?.dispose();
  vi.useRealTimers();
});

/** A computer paired with the mock Hub through a link containing `word`. */
async function paired(word: string) {
  vi.useFakeTimers();
  mock = new MockCore({ videoUrl: '/test.mp4' });
  const c = new CoreClient(mock);
  const p = c.connectPair(`vnvr://pair?v=1&hub=abcdefghijklmnop&pk=x&t=${word}&n=Home`);
  await vi.advanceTimersByTimeAsync(4000);
  await p;
  return c;
}
const code = async (p: Promise<unknown>) => p.then(() => 0, (e) => (e as RpcError).code);
const remote = async (c: CoreClient) => (await c.listDevices()).filter((d) => d.remote);

describe('devices of the Hub', () => {
  it('are found, added, edited and removed by an owner, apart from this computer', async () => {
    const c = await paired('owner');
    expect(hubManageBlock(await c.hubStatus())).toBe('');
    const own = (await c.listDevices()).filter((d) => !d.remote);

    const scan = c.remoteScan(3000);
    await vi.advanceTimersByTimeAsync(1500);
    const [f] = await scan;
    const d = await c.remoteAddDevice({ host: f.host, username: 'admin', password: 'pw', name: 'Kho' });
    expect(d).toMatchObject({ name: 'Kho', host: '', remote: { hubName: 'Home' } });
    expect(d.id.startsWith('r-')).toBe(true);
    expect(await code(c.remoteAddDevice({ host: f.host, username: 'admin', password: 'pw' }))).toBe(ErrorCode.Invalid);

    expect((await c.updateDevice({ deviceId: d.id, name: 'Kho 2' })).name).toBe('Kho 2');
    expect(await code(c.updateDevice({ deviceId: d.id, host: '192.168.50.99' }))).toBe(ErrorCode.Invalid);
    await c.removeDevice(d.id);
    expect((await remote(c)).map((x) => x.id)).toEqual(['r-dhome1']);
    // This computer's own list never changed.
    expect((await c.listDevices()).filter((x) => !x.remote)).toEqual(own);
  });

  it('are refused with the reason to an operator, an owner of some cameras and with an older Hub', async () => {
    for (const [word, manage, want] of [
      ['plain', 'role', ErrorCode.Forbidden],
      ['owner-some', 'cameras', ErrorCode.Forbidden],
      ['owner-old', 'version', ErrorCode.Unsupported],
    ] as const) {
      const c = await paired(word);
      const s = await c.hubStatus();
      expect(s.remote?.manage).toBe(manage);
      expect(hubManageBlock(s)).not.toBe('');
      expect(await code(c.remoteAddDevice({ host: '192.168.50.21', username: 'admin', password: 'pw' }))).toBe(want);
      expect(await code(c.removeDevice('r-dhome1'))).toBe(want);
      expect((await remote(c)).length).toBe(1);
      mock.dispose();
    }
  });
});

describe('managing the Hub from here', () => {
  const status = (r: Partial<RemoteHub>, role: HubStatus['role'] = 'client') =>
    ({ role, remote: { hubId: 'h', name: 'Home', role: 'owner', state: 'online', ...r } }) as HubStatus;

  it('needs a connected Hub that says it is possible', () => {
    expect(hubManageBlock(status({ manage: 'ok' }))).toBe('');
    expect(hubManageBlock(status({ manage: 'ok', state: 'connecting' }))).toMatch(/not connected/);
    expect(hubManageBlock(status({ manage: 'role', role: 'viewer' }))).toMatch(/Viewer/);
    expect(hubManageBlock(status({ manage: 'cameras' }))).toMatch(/some cameras/);
    expect(hubManageBlock(status({ manage: 'version' }))).toMatch(/older VNVR/);
    // A core that does not say counts as unable, not as able.
    expect(hubManageBlock(status({}))).not.toBe('');
    expect(viewedHub(status({}, 'hub'))).toBeUndefined();
    expect(viewedHub(status({ state: 'revoked' }))).toBeUndefined();
    expect(viewedHub(null)).toBeUndefined();
  });

  it('speaks of the Hub in its errors, not of this computer', () => {
    const text = (c: number, m: string) => hubDeviceErrorText(new RpcError(c, m), false);
    expect(text(ErrorCode.Unreachable, 'Cannot connect to the device')).toMatch(/network of the Hub/);
    expect(text(ErrorCode.Unreachable, 'The Hub is not connected')).toBe('The Hub is not connected');
    expect(text(ErrorCode.Unreachable, 'Could not connect to the device through P2P. Try again, or from another network.')).toMatch(/P2P/);
    expect(text(ErrorCode.Unsupported, 'The Hub runs an older VNVR that cannot do this. Update VNVR on the Hub')).toMatch(/Update VNVR/);
    expect(text(ErrorCode.Invalid, 'Device already added')).toMatch(/on the Hub/);
    expect(text(ErrorCode.DeviceAuth, 'x')).toBe('Wrong user name or password.');
  });
});
