// Publishes a release from what its workflow has staged on npm: `npm run approve [version]`, by a maintainer logged in to
// npm (`npm login`), in a terminal. npm asks for the second factor in the browser; allow it there for the next minutes and
// it asks once for all the packages. Stopped half way, it goes on with the rest when run again.

import {spawnSync} from 'node:child_process';
import fs from 'node:fs';

const version = process.argv[2] ?? JSON.parse(fs.readFileSync(new URL('../package.json', import.meta.url), 'utf8')).version;

function stage(args, stdout) {
  const {status, stdout: text} = spawnSync('npm', ['stage', ...args], {
    encoding: 'utf8',
    stdio: ['inherit', stdout, 'inherit'],
    shell: process.platform === 'win32',
  });
  if (status !== 0) process.exit(status ?? 1);
  return text;
}

const staged = JSON.parse(stage(['list', '--json'], 'pipe'))
  .filter(item => item.version === version && /^(@veksa\/)?shallowlint(-|$)/.test(item.packageName))
  // A binary comes before the package that needs it, whose name is the beginning of its own.
  .sort((a, b) => b.packageName.length - a.packageName.length);
if (staged.length === 0) {
  console.error(`approve: npm has nothing of ${version} staged`);
  process.exit(1);
}
for (const [index, {id, packageName}] of staged.entries()) {
  console.log(`${index + 1} of ${staged.length}: ${packageName}@${version}`);
  stage(['approve', id], 'inherit');
}
