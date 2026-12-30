// Agents of the mock core (docs/reference/mcp.md): keys kept in memory.
import { RpcError } from '../client.ts';
import { ErrorCode, type McpKey, type McpState } from '../types.ts';

export function mcpHandlers(): Record<string, (p: any) => unknown> {
  let on = false, lan = false, port = 8486, seq = 1;
  let keys: McpKey[] = [{ id: 'k1', name: 'Home Assistant', cams: ['dwh01:1'], pictures: true, created: new Date(Date.now() - 864e5).toISOString() }];
  // 8080 plays a port another program has.
  const state = (): McpState => ({ on, lan, port, open: on && port !== 8080, ...(on && port === 8080 ? { error: 'busy' } : {}), addresses: ['192.168.1.20'],
    keys: keys.map((k) => ({ ...k, ...(on && k.id === 'k1' ? { usedAt: new Date(Date.now() - 180_000).toISOString(), usedBy: '192.168.1.35' } : {}) })) });
  const need = (ok: boolean | undefined, msg: string) => {
    if (!ok) throw new RpcError(ErrorCode.Invalid, msg);
  };
  return {
    'mcp.get': state,
    'mcp.set': (p: { on: boolean; lan: boolean; port: number; accept?: boolean }) => {
      if (p.on && (!on || (p.lan && !lan))) need(p.accept, 'Confirm that programs with a key may connect.');
      ({ on, lan, port } = p);
      return state();
    },
    'mcp.key.add': (p: Omit<McpKey, 'id' | 'created'> & { accept?: boolean }) => {
      need(p.accept, 'Confirm what this key allows.');
      const { accept: _, ...k } = p;
      keys = [...keys, { ...k, id: `k${++seq}`, created: new Date().toISOString() }];
      return { key: 'vnvr_q3J8xMockKeyOnlyForTheDemo0000000000000000', state: state() };
    },
    'mcp.key.remove': (p: { id: string }) => ((keys = keys.filter((k) => k.id !== p.id)), state()),
  };
}
