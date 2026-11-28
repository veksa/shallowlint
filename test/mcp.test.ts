import { PassThrough } from 'node:stream';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

import { handleMessage, serveMcp } from '../src/agents/mcp.js';

const fixtures = fileURLToPath(new URL('./fixtures/rules/field-leak', import.meta.url));

type Reply = { id: number; result?: Record<string, unknown>; error?: { code: number; message: string } };

const call = (id: number, method: string, params?: Record<string, unknown>): Reply =>
  handleMessage(fixtures, { jsonrpc: '2.0', id, method, ...(params ? { params } : {}) }) as Reply;

const tool = (name: string, args: Record<string, unknown>): { text: string; isError: boolean } => {
  const result = call(9, 'tools/call', { name, arguments: args }).result as { content: { text: string }[]; isError: boolean };
  return { text: result.content[0]?.text ?? '', isError: result.isError };
};

describe('the MCP server', () => {
  it('answers initialize, ping and tools/list, and ignores notifications', () => {
    expect(call(1, 'initialize', { protocolVersion: '2025-03-26' }).result).toMatchObject({
      protocolVersion: '2025-03-26',
      capabilities: { tools: {} },
      serverInfo: { name: 'shallowlint' },
    });
    expect(call(1, 'initialize', { protocolVersion: '1999-01-01' }).result?.['protocolVersion']).toBe('2025-06-18');
    expect(call(2, 'ping').result).toEqual({});
    const listed = call(3, 'tools/list').result ?? {};
    const tools = (listed['tools'] as { name: string }[]).map((entry) => entry.name);
    expect(tools).toEqual(['shallowlint_check', 'shallowlint_explain']);
    expect(handleMessage(fixtures, { jsonrpc: '2.0', method: 'notifications/initialized' })).toBeNull();
    expect(call(4, 'resources/list').error?.code).toBe(-32601);
    expect(call(5, 'tools/call', { name: 'nope' }).error?.code).toBe(-32602);
  });

  it('checks a folder and explains a rule', () => {
    const fires = tool('shallowlint_check', { path: 'fires' });
    expect(fires.isError).toBe(false);
    expect(fires.text).toContain('error[field-leak]: RunQueue.items');
    expect(fires.text).toContain('`shallowlint_explain`');
    expect(tool('shallowlint_check', { path: 'clean' }).text).toBe('shallowlint: clean\n');
    expect(tool('shallowlint_check', { path: 'no-such-folder' }).isError).toBe(true);
    expect(tool('shallowlint_explain', { rule: 'tangle' }).text).toMatch(/^# `tangle`/);
    expect(tool('shallowlint_explain', { rule: 'nope' }).isError).toBe(true);
  });

  it('serves line-delimited JSON-RPC until the input closes', async () => {
    const input = new PassThrough();
    const lines: string[] = [];
    const served = serveMcp(fixtures, input, (line) => lines.push(line));
    input.end('{"jsonrpc":"2.0","id":1,"method":"ping"}\n\nnot json\n{"jsonrpc":"2.0","method":"notifications/initialized"}\n');
    await served;
    expect(lines.map((line) => JSON.parse(line))).toEqual([
      { jsonrpc: '2.0', id: 1, result: {} },
      { jsonrpc: '2.0', id: null, error: { code: -32700, message: 'parse error' } },
    ]);
  });
});
