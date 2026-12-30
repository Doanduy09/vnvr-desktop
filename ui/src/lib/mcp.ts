// Words and examples for programs that connect to VNVR (Settings, MCP).
import type { McpKey } from '../core/types.ts';
import { t } from './i18n.svelte.ts';

export function keyAllows(k: Pick<McpKey, 'pictures' | 'plates' | 'control'>): string[] {
  return [t('Read'), ...(k.pictures ? [t('See pictures')] : []), ...(k.plates ? [t('Search number plates')] : []), ...(k.control ? [t('Control')] : [])];
}

/** How the usual programs are told where VNVR is. */
export function mcpExamples(host: string, port: number, key: string): { title: string; text: string }[] {
  const base = `http://${host}:${port}`;
  return [
    { title: 'Claude Code', text: `claude mcp add --transport http vnvr ${base}/mcp --header "Authorization: Bearer ${key}"` },
    { title: t('Other MCP programs (mcp.json)'), text: JSON.stringify({ mcpServers: { vnvr: { type: 'http', url: `${base}/mcp`, headers: { Authorization: `Bearer ${key}` } } } }, null, 2) },
    { title: t('Smart homes and scripts (HTTP)'), text: `curl -H "Authorization: Bearer ${key}" "${base}/api/v1/list_events?minutes=60"` },
  ];
}
