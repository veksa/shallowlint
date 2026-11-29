#!/usr/bin/env node
// Runs the shallowlint binary for this platform. npm installs it from one of the optional dependencies
// @veksa/shallowlint-<platform>-<arch>; SHALLOWLINT_BINARY points at another binary instead.
'use strict';

const {spawnSync} = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');

function binary() {
  if (process.env.SHALLOWLINT_BINARY) return process.env.SHALLOWLINT_BINARY;
  const pkg = `@veksa/shallowlint-${process.platform}-${process.arch}`;
  const file = process.platform === 'win32' ? 'shallowlint.exe' : 'shallowlint';
  let dir;
  try {
    dir = path.dirname(require.resolve(`${pkg}/package.json`));
  } catch {
    console.error(
      `shallowlint: no binary for ${process.platform}-${process.arch}: ${pkg} is not installed.\n` +
        'Reinstall without --no-optional / --omit=optional, or set SHALLOWLINT_BINARY to a shallowlint binary.',
    );
    process.exit(2);
  }
  const bin = path.join(dir, 'bin', file);
  if (process.platform !== 'win32') {
    try {
      fs.accessSync(bin, fs.constants.X_OK);
    } catch {
      // Some package managers drop the executable bit when they unpack.
      try {
        fs.chmodSync(bin, 0o755);
      } catch {}
    }
  }
  return bin;
}

const result = spawnSync(binary(), process.argv.slice(2), {stdio: 'inherit', windowsHide: true});
if (result.error) {
  console.error(`shallowlint: ${result.error.message}`);
  process.exit(2);
}
if (result.signal) process.kill(process.pid, result.signal);
process.exit(result.status ?? 1);
