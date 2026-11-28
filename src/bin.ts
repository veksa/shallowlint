#!/usr/bin/env node
import { readFileSync } from 'node:fs';

import { serveMcp } from './agents/mcp.js';
import { main } from './cli/main.js';

const argv = process.argv.slice(2);
if (argv.length === 1 && argv[0] === 'mcp') {
  await serveMcp(process.cwd(), process.stdin, (line) => process.stdout.write(line));
} else {
  process.exitCode = main(argv, {
    out: (text) => process.stdout.write(text),
    err: (text) => process.stderr.write(text),
    input: () => (process.stdin.isTTY ? '' : readFileSync(0, 'utf8')),
  });
}
