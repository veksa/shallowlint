// Writes one npm package per platform into dist/npm/<platform>-<arch>/ from the binaries scripts/build-binaries.sh
// built into dist/bin/: `node scripts/npm-packages.mjs [platform-arch ...]` (all of them by default). Each package
// holds one binary; the root package `shallowlint` lists them all as optional dependencies, and npm installs only
// the one whose `os` and `cpu` match.
//
// `node scripts/npm-packages.mjs kotlin` writes dist/npm/kotlin/, the package @veksa/shallowlint-kotlin, from the jar
// `./gradlew shadowJar` built in kotlin/build/libs/. It is not a dependency: a repository with Kotlin installs it.
//
// `node scripts/npm-packages.mjs swift` (on macOS) writes the Swift frontend's packages from the universal binary
// `swift build -c release --arch arm64 --arch x86_64` built in swift/: dist/npm/swift-darwin-<arch>/
// (@veksa/shallowlint-swift-darwin-<arch>, its slice for one architecture) and dist/npm/swift/
// (@veksa/shallowlint-swift, which lists them as optional dependencies). Like Kotlin's it is not a dependency of
// shallowlint: only a repository with Swift installs it and pays for its ~18 MB.
//
// `node scripts/npm-packages.mjs rust` writes the Rust frontend's packages from the binaries the release workflow's
// rust jobs built into dist/rust/<platform>-<arch>/: dist/npm/rust-<platform>-<arch>/
// (@veksa/shallowlint-rust-<platform>-<arch>) and dist/npm/rust/ (@veksa/shallowlint-rust, which lists them as
// optional dependencies). A platform without a built binary is left out, so CI can package the one it built. Like
// Swift's it is opt-in: only a repository with Rust installs it.
//
// `node scripts/npm-packages.mjs csharp` does the same for the C# frontend, a NativeAOT binary per platform built
// into dist/csharp/<platform>-<arch>/: @veksa/shallowlint-csharp-<platform>-<arch> and @veksa/shallowlint-csharp.

import {execFileSync} from 'node:child_process';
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

// The platforms the Rust and C# frontends are built for (npm platform-arch), the targets the release workflow builds.
export const rustPlatforms = ['darwin-arm64', 'darwin-x64', 'linux-arm64', 'linux-x64', 'win32-x64'];
export const csharpPlatforms = rustPlatforms;

const wanted = process.argv.slice(2);
if (wanted.length === 1 && wanted[0] === 'kotlin') {
  kotlin();
  process.exit(0);
}
if (wanted.length === 1 && wanted[0] === 'swift') {
  swift();
  process.exit(0);
}
if (wanted.length === 1 && wanted[0] === 'rust') {
  const cargo = fs.readFileSync(path.join(root, 'rust', 'Cargo.toml'), 'utf8');
  native('rust', 'Rust', rustPlatforms, /^version = "([^"]*)"/m.exec(cargo)?.[1], 'rust/Cargo.toml');
  process.exit(0);
}
if (wanted.length === 1 && wanted[0] === 'csharp') {
  const project = fs.readFileSync(path.join(root, 'csharp', 'shallowlint-csharp.csproj'), 'utf8');
  native('csharp', 'C#', csharpPlatforms, /<Version>([^<]*)<\/Version>/.exec(project)?.[1], 'csharp/shallowlint-csharp.csproj');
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

// The Swift frontend's packages: a binary per macOS architecture, and the package a repository installs.
function swift() {
  const common = {
    version: pkg.version,
    license: pkg.license,
    author: pkg.author,
    homepage: pkg.homepage,
    repository: pkg.repository,
    keywords: pkg.keywords,
  };
  const meta = '@veksa/shallowlint-swift';
  const optionalDependencies = {};
  // Both architectures build into one folder; the universal binary there is split into a slice per package.
  const build = ['build', '-c', 'release', '--arch', 'arm64', '--arch', 'x86_64'];
  const swiftDir = path.join(root, 'swift');
  const binPath = execFileSync('swift', [...build, '--show-bin-path'], {cwd: swiftDir, encoding: 'utf8'}).trim();
  const universal = path.join(binPath, 'shallowlint-swift');
  if (!fs.existsSync(universal)) throw new Error(`no ${universal}: run swift ${build.join(' ')} in swift/ first`);
  for (const [cpu, arch] of [['arm64', 'arm64'], ['x64', 'x86_64']]) {
    const name = `${meta}-darwin-${cpu}`;
    const dir = path.join(root, 'dist', 'npm', `swift-darwin-${cpu}`);
    fs.rmSync(dir, {recursive: true, force: true});
    fs.mkdirSync(path.join(dir, 'bin'), {recursive: true});
    const target = path.join(dir, 'bin', 'shallowlint-swift');
    execFileSync('lipo', [universal, '-thin', arch, '-output', target]);
    fs.chmodSync(target, 0o755);
    fs.copyFileSync(path.join(root, 'LICENSE'), path.join(dir, 'LICENSE'));
    const manifest = {
      name,
      ...common,
      description: `The darwin-${cpu} binary of the Swift frontend of ${about}.`,
      os: ['darwin'],
      cpu: [cpu],
      files: ['bin'],
      preferUnplugged: true,
    };
    fs.writeFileSync(path.join(dir, 'package.json'), `${JSON.stringify(manifest, null, 2)}\n`);
    fs.writeFileSync(
      path.join(dir, 'README.md'),
      `# ${name}\n\nThe darwin-${cpu} binary of the Swift frontend of [shallowlint](https://github.com/veksa/shallowlint). Install \`${meta}\` instead.\n`,
    );
    optionalDependencies[name] = pkg.version;
    console.log(`${name}@${pkg.version} → ${path.relative(root, dir)}`);
  }
  const dir = path.join(root, 'dist', 'npm', 'swift');
  fs.rmSync(dir, {recursive: true, force: true});
  fs.mkdirSync(dir, {recursive: true});
  fs.copyFileSync(path.join(root, 'LICENSE'), path.join(dir, 'LICENSE'));
  fs.copyFileSync(path.join(root, 'npm', 'swift', 'README.md'), path.join(dir, 'README.md'));
  const manifest = {
    name: meta,
    ...common,
    description: `The Swift frontend of ${about}: installs the macOS binary of this machine's architecture.`,
    files: [],
    optionalDependencies,
    peerDependencies: {shallowlint: pkg.version},
  };
  fs.writeFileSync(path.join(dir, 'package.json'), `${JSON.stringify(manifest, null, 2)}\n`);
  console.log(`${meta}@${pkg.version} → ${path.relative(root, dir)}`);
}


// A native frontend's packages (Rust's, C#'s): a binary per platform, and the package a repository installs. Its
// own version, read from its build file, must be package.json's.
function native(id, language, nativePlatforms, ownVersion, versionFile) {
  const common = {
    version: pkg.version,
    license: pkg.license,
    author: pkg.author,
    homepage: pkg.homepage,
    repository: pkg.repository,
    keywords: pkg.keywords,
  };
  if (ownVersion !== pkg.version) throw new Error(`${versionFile} is at ${ownVersion}, package.json at ${pkg.version}`);
  const meta = `@veksa/shallowlint-${id}`;
  const optionalDependencies = {};
  for (const platform of nativePlatforms) {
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
  for (const platform of nativePlatforms) optionalDependencies[`${meta}-${platform}`] = pkg.version;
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
