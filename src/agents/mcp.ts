/**
 * `shallowlint mcp`: a Model Context Protocol server over stdio — JSON-RPC 2.0, one message per line. Two tools:
 * `shallowlint_check` runs the check an agent would run with `npx shallowlint`, `shallowlint_explain` prints a
 * rule's page. No SDK: the server needs four methods.
 */
import path from 'node:path';
import { createInterface } from 'node:readline';

import { checkFolder } from '../cli/check.js';
import { ConfigError, loadConfig } from '../config/config.js';
import { failing } from '../ratchet/index.js';
import { formatComparison } from '../report/text.js';
import { RULES } from '../rules/index.js';
import { version } from '../version.js';
import { explain } from './guide.js';

const PROTOCOLS = ['2025-06-18', '2025-03-26', '2024-11-05'];

const TOOLS = [
  {
    name: 'shallowlint_check',
    description:
      'Check the structure of a TypeScript repository: module cycles, tangles, leaky fields, shallow modules. ' +
      'With a baseline only new and worse findings are listed; with `base`, findings new since that git revision.',
    inputSchema: {
      type: 'object',
      properties: {
        path: { type: 'string', description: 'Folder to check, relative to the server start folder (default ".")' },
        base: { type: 'string', description: 'Git revision to compare with instead of the baseline file' },
        all: { type: 'boolean', description: 'Also list the findings the baseline covers' },
      },
      additionalProperties: false,
    },
  },
  {
    name: 'shallowlint_explain',
    description: 'Explain a shallowlint rule: what it finds, why it matters and how to fix it at the root.',
    inputSchema: {
      type: 'object',
      properties: { rule: { type: 'string', enum: [...RULES] } },
      required: ['rule'],
      additionalProperties: false,
    },
  },
] as const;

interface Request {
  readonly jsonrpc?: string;
  readonly id?: string | number | null;
  readonly method?: string;
  readonly params?: Record<string, unknown>;
}

type ToolResult = { content: { type: 'text'; text: string }[]; isError: boolean };

const text = (body: string, isError = false): ToolResult => ({ content: [{ type: 'text', text: body }], isError });

function check(cwd: string, args: Record<string, unknown>): ToolResult {
  const root = path.resolve(cwd, typeof args['path'] === 'string' ? args['path'] : '.');
  let errors = '';
  try {
    const { config } = loadConfig(root);
    const base = typeof args['base'] === 'string' && args['base'] ? args['base'] : undefined;
    const result = checkFolder(root, config, { out: () => undefined, err: (line) => (errors += line) }, {
      cache: true,
      base,
      action: 'check',
    });
    if (typeof result === 'number') return text(errors || 'shallowlint: the check could not run', true);
    const report = formatComparison(result.comparison, result.baselined, args['all'] === true);
    const blocking = result.comparison.findings.filter(failing).length;
    return text(blocking > 0 ? `${report}\nFix these at the root; \`shallowlint_explain\` tells how.\n` : report);
  } catch (error) {
    if (error instanceof ConfigError) return text(`config error: ${error.message}`, true);
    return text(`shallowlint failed: ${(error as Error).message}`, true);
  }
}

function callTool(cwd: string, params: Record<string, unknown>): ToolResult {
  const args = (params['arguments'] ?? {}) as Record<string, unknown>;
  if (params['name'] === 'shallowlint_check') return check(cwd, args);
  if (params['name'] === 'shallowlint_explain') {
    const docs = explain(typeof args['rule'] === 'string' ? args['rule'] : '');
    return docs === null ? text(`unknown rule; one of: ${RULES.join(', ')}`, true) : text(docs);
  }
  throw new RangeError(`unknown tool: ${String(params['name'])}`);
}

/** The reply to one message, `null` for a notification. */
export function handleMessage(cwd: string, message: Request): object | null {
  const { id, method } = message;
  if (id === undefined || id === null) return null;
  const params = message.params ?? {};
  const reply = (result: object): object => ({ jsonrpc: '2.0', id, result });
  const fail = (code: number, error: string): object => ({ jsonrpc: '2.0', id, error: { code, message: error } });
  switch (method) {
    case 'initialize': {
      const asked = params['protocolVersion'];
      return reply({
        protocolVersion: typeof asked === 'string' && PROTOCOLS.includes(asked) ? asked : PROTOCOLS[0],
        capabilities: { tools: {} },
        serverInfo: { name: 'shallowlint', version },
      });
    }
    case 'ping':
      return reply({});
    case 'tools/list':
      return reply({ tools: TOOLS });
    case 'tools/call':
      try {
        return reply(callTool(cwd, params));
      } catch (error) {
        return fail(-32602, (error as Error).message);
      }
    default:
      return fail(-32601, `method not found: ${String(method)}`);
  }
}

/** Serves until stdin closes. */
export async function serveMcp(cwd: string, input: NodeJS.ReadableStream, write: (line: string) => void): Promise<void> {
  for await (const line of createInterface({ input, crlfDelay: Infinity })) {
    if (!line.trim()) continue;
    let message: Request;
    try {
      message = JSON.parse(line) as Request;
    } catch {
      write(`${JSON.stringify({ jsonrpc: '2.0', id: null, error: { code: -32700, message: 'parse error' } })}\n`);
      continue;
    }
    const reply = handleMessage(cwd, message);
    if (reply !== null) write(`${JSON.stringify(reply)}\n`);
  }
}
