import { describe, expect, it } from 'vitest';
import { keyAllows, mcpExamples } from './mcp.ts';

describe('programs that connect', () => {
  it('says what a key allows and gives a mcp.json that parses', () => {
    expect(keyAllows({ pictures: true })).toEqual(['Read', 'See pictures']);
    const l = mcpExamples('10.0.0.2', 8486, 'k');
    expect(JSON.parse(l[1]!.text).mcpServers.vnvr).toEqual({ type: 'http', url: 'http://10.0.0.2:8486/mcp', headers: { Authorization: 'Bearer k' } });
  });
});
