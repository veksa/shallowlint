// Writes one npm package per platform into dist/npm/<platform>-<arch>/ from the binaries scripts/build-binaries.sh
// built into dist/bin/: `node scripts/npm-packages.mjs [platform-arch ...]` (all of them by default). Each package
// holds one binary; the root package `shallowlint` lists them all as optional dependencies, and npm installs only
// the one whose `os` and `cpu` match.
//
// `node scripts/npm-packages.mjs kotlin` writes dist/npm/kotlin/, the package @veksa/shallowlint-kotlin, from the jar
// `./gradlew shadowJar` built in kotlin/build/libs/. It is not a dependency: a repository with Kotlin installs it.

import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const pkg = JSON.parse(fs.readFileSync(path.join(root, 'package.json'), 'utf8'));

// npm platform-arch → Go GOOS-GOARCH.
export const platforms = {
  'darwin-arm64': 'darwin-arm64',
  'darwin-x64': 'darwin-amd64',
  'linux-arm64': 'linux-arm64',
  'linux-x64': 'linux-amd64',
  'win32-arm64': 'windows-arm64',
  'win32-x64': 'windows-amd64',
};

const wanted = process.argv.slice(2);
if (wanted.length === 1 && wanted[0] === 'kotlin') {
  kotlin();
  process.exit(0);
}
for (const name of wanted) {
  if (!platforms[name]) throw new Error(`unknown platform ${name}; known: ${Object.keys(platforms).join(', ')}`);
}

for (const [platform, goTarget] of Object.entries(platforms)) {
  if (wanted.length > 0 && !wanted.includes(platform)) continue;
  const [os, cpu] = platform.split('-');
  const exe = os === 'win32' ? '.exe' : '';
  const name = `@veksa/shallowlint-${platform}`;
  if (pkg.optionalDependencies?.[name] !== pkg.version) {
    throw new Error(`package.json must list ${name}@${pkg.version} in optionalDependencies`);
  }
  const dir = path.join(root, 'dist', 'npm', platform);
  fs.rmSync(dir, {recursive: true, force: true});
  fs.mkdirSync(path.join(dir, 'bin'), {recursive: true});
  const binary = path.join(dir, 'bin', `shallowlint${exe}`);
  fs.copyFileSync(path.join(root, 'dist', 'bin', `shallowlint-${goTarget}${exe}`), binary);
  fs.chmodSync(binary, 0o755);
  fs.copyFileSync(path.join(root, 'LICENSE'), path.join(dir, 'LICENSE'));
  const manifest = {
    name,
    version: pkg.version,
    description: `The ${platform} binary of shallowlint.`,
    license: pkg.license,
    author: pkg.author,
    homepage: pkg.homepage,
    repository: pkg.repository,
    os: [os],
    cpu: [cpu],
    files: ['bin'],
    preferUnplugged: true,
  };
  fs.writeFileSync(path.join(dir, 'package.json'), `${JSON.stringify(manifest, null, 2)}\n`);
  fs.writeFileSync(
    path.join(dir, 'README.md'),
    `# ${name}\n\nThe ${platform} binary of [shallowlint](https://github.com/veksa/shallowlint). Install \`shallowlint\` instead.\n`,
  );
  console.log(`${name}@${pkg.version} → ${path.relative(root, dir)}`);
}

// The Kotlin frontend's package: the jar, in the version of shallowlint it speaks to.
function kotlin() {
  const jar = path.join(root, 'kotlin', 'build', 'libs', 'shallowlint-kotlin.jar');
  if (!fs.existsSync(jar)) throw new Error(`no ${path.relative(root, jar)}: run ./gradlew shadowJar in kotlin/ first`);
  const name = '@veksa/shallowlint-kotlin';
  const dir = path.join(root, 'dist', 'npm', 'kotlin');
  fs.rmSync(dir, {recursive: true, force: true});
  fs.mkdirSync(dir, {recursive: true});
  fs.copyFileSync(jar, path.join(dir, 'shallowlint-kotlin.jar'));
  fs.copyFileSync(path.join(root, 'LICENSE'), path.join(dir, 'LICENSE'));
  fs.copyFileSync(path.join(root, 'npm', 'kotlin', 'README.md'), path.join(dir, 'README.md'));
  const manifest = {
    name,
    version: pkg.version,
    description: 'The Kotlin frontend of shallowlint: a jar that needs Java 17+.',
    license: pkg.license,
    author: pkg.author,
    homepage: pkg.homepage,
    repository: pkg.repository,
    files: ['shallowlint-kotlin.jar'],
    peerDependencies: {shallowlint: pkg.version},
  };
  fs.writeFileSync(path.join(dir, 'package.json'), `${JSON.stringify(manifest, null, 2)}\n`);
  console.log(`${name}@${pkg.version} → ${path.relative(root, dir)}`);
}
