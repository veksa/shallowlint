#!/usr/bin/env node
import { readFileSync } from 'node:fs';

import { main } from './cli/main.js';

process.exitCode = main(process.argv.slice(2), {
  out: (text) => process.stdout.write(text),
  err: (text) => process.stderr.write(text),
  input: () => (process.stdin.isTTY ? '' : readFileSync(0, 'utf8')),
});
