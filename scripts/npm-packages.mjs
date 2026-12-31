// Writes one npm package per platform into dist/npm/<platform>-<arch>/ from the binaries scripts/build-binaries.sh
// built into dist/bin/: `node scripts/npm-packages.mjs [platform-arch ...]` (all of them by default). Each package
// holds one binary; the root package `shallowlint` lists them all as optional dependencies, and npm installs only
// the one whose `os` and `cpu` match.
//
// `node scripts/npm-packages.mjs kotlin` writes dist/npm/kotlin/, the package @veksa/shallowlint-kotlin, from the jar
// `./gradlew shadowJar` built in kotlin/build/libs/. It is not a dependency: a repository with Kotlin installs it.
//
// `node scripts/npm-packages.mjs rust` writes the Rust frontend's packages from the binaries built into
// dist/rust/<platform>-<arch>/: dist/npm/rust-<platform>-<arch>/ (@veksa/shallowlint-rust-<platform>-<arch>) and
// dist/npm/rust/ (@veksa/shallowlint-rust, which lists them as optional dependencies). A platform without a built
// binary is left out, so CI can package the one it built. Like Kotlin's it is not a dependency of shallowlint: only a
// repository with Rust installs it and pays for its size. `swift` and `csharp` do the same for these languages.

import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const pkg = JSON.parse(fs.readFileSync(path.join(root, 'package.json'), 'utf8'));

// What shallowlint is, for the description of every package that ships a part of it.
const about = 'shallowlint, the architecture linter for TypeScript, Kotlin, Swift, Rust, C#, Go and Python';

// npm platform-arch → Go GOOS-GOARCH.
export const platforms = {
  'darwin-arm64': 'darwin-arm64',
  'darwin-x64': 'darwin-amd64',
  'linux-arm64': 'linux-arm64',
  'linux-x64': 'linux-amd64',
  'win32-arm64': 'windows-arm64',
  'win32-x64': 'windows-amd64',
};

// The frontends that are a binary per platform: the platforms they are built for (npm platform-arch), and where each
// has its own version, which must be package.json's.
const nativePlatforms = ['darwin-arm64', 'darwin-x64', 'linux-arm64', 'linux-x64', 'win32-x64'];
const natives = {
  swift: {
    language: 'Swift',
    platforms: ['darwin-arm64', 'darwin-x64'],
    versionFile: 'swift/Sources/ShallowlintSwift/Version.swift',
    version: /frontendVersion = "([^"]*)"/,
  },
  rust: {
    language: 'Rust',
    platforms: nativePlatforms,
    versionFile: 'rust/Cargo.toml',
    version: /^version = "([^"]*)"/m,
  },
  csharp: {
    language: 'C#',
    platforms: nativePlatforms,
    versionFile: 'csharp/shallowlint-csharp.csproj',
    version: /<Version>([^<]*)<\/Version>/,
  },
};

const wanted = process.argv.slice(2);
if (wanted.length === 1 && wanted[0] === 'kotlin') {
  kotlin();
  process.exit(0);
}
if (wanted.length === 1 && Object.hasOwn(natives, wanted[0])) {
  native(wanted[0], natives[wanted[0]]);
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
    description: `The ${platform} binary of ${about}.`,
    keywords: pkg.keywords,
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
    `# ${name}\n\nThe ${platform} binary of [shallowlint](https://github.com/veksa/shallowlint), the architecture linter for TypeScript, Kotlin, Swift, Rust, C#, Go and Python. Install \`shallowlint\` instead.\n`,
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
    description: `The Kotlin frontend of ${about}: a jar that needs Java 17+.`,
    keywords: pkg.keywords,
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

// A native frontend's packages: a binary per platform, and the package a repository installs.
function native(id, {language, platforms: builtFor, versionFile, version}) {
  const common = {
    version: pkg.version,
    license: pkg.license,
    author: pkg.author,
    homepage: pkg.homepage,
    repository: pkg.repository,
    keywords: pkg.keywords,
  };
  const own = version.exec(fs.readFileSync(path.join(root, versionFile), 'utf8'))?.[1];
  if (own !== pkg.version) throw new Error(`${versionFile} is at ${own}, package.json at ${pkg.version}`);
  const meta = `@veksa/shallowlint-${id}`;
  const optionalDependencies = {};
  for (const platform of builtFor) {
    const [os, cpu] = platform.split('-');
    const exe = os === 'win32' ? '.exe' : '';
    const built = path.join(root, 'dist', id, platform, `shallowlint-${id}${exe}`);
    if (!fs.existsSync(built)) {
      console.log(`${meta}-${platform}: no ${path.relative(root, built)}, left out`);
      continue;
    }
    const name = `${meta}-${platform}`;
    const dir = path.join(root, 'dist', 'npm', `${id}-${platform}`);
    fs.rmSync(dir, {recursive: true, force: true});
    fs.mkdirSync(path.join(dir, 'bin'), {recursive: true});
    const target = path.join(dir, 'bin', `shallowlint-${id}${exe}`);
    fs.copyFileSync(built, target);
    fs.chmodSync(target, 0o755);
    fs.copyFileSync(path.join(root, 'LICENSE'), path.join(dir, 'LICENSE'));
    const manifest = {
      name,
      ...common,
      description: `The ${platform} binary of the ${language} frontend of ${about}.`,
      os: [os],
      cpu: [cpu],
      files: ['bin'],
      preferUnplugged: true,
    };
    fs.writeFileSync(path.join(dir, 'package.json'), `${JSON.stringify(manifest, null, 2)}\n`);
    fs.writeFileSync(
      path.join(dir, 'README.md'),
      `# ${name}\n\nThe ${platform} binary of the ${language} frontend of [shallowlint](https://github.com/veksa/shallowlint). Install \`${meta}\` instead.\n`,
    );
    console.log(`${name}@${pkg.version} → ${path.relative(root, dir)}`);
  }
  // The meta package lists every platform, built here or not: the release builds them all.
  for (const platform of builtFor) optionalDependencies[`${meta}-${platform}`] = pkg.version;
  const dir = path.join(root, 'dist', 'npm', id);
  fs.rmSync(dir, {recursive: true, force: true});
  fs.mkdirSync(dir, {recursive: true});
  fs.copyFileSync(path.join(root, 'LICENSE'), path.join(dir, 'LICENSE'));
  fs.copyFileSync(path.join(root, 'npm', id, 'README.md'), path.join(dir, 'README.md'));
  const manifest = {
    name: meta,
    ...common,
    description: `The ${language} frontend of ${about}: installs the binary of this machine's platform.`,
    files: [],
    optionalDependencies,
    peerDependencies: {shallowlint: pkg.version},
  };
  fs.writeFileSync(path.join(dir, 'package.json'), `${JSON.stringify(manifest, null, 2)}\n`);
  console.log(`${meta}@${pkg.version} → ${path.relative(root, dir)}`);
}
