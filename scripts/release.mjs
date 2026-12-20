// Cuts a release: `npm run release 0.2.0`. Sets the version in package.json (the binary embeds it, and so does the
// Kotlin frontend's jar, whose package @veksa/shallowlint-kotlin takes the same version), in the Swift frontend's
// swift/Sources/ShallowlintSwift/Version.swift (its packages take it too), in the Rust frontend's rust/Cargo.toml (and
// its Cargo.lock; its packages take it too), in the C# frontend's csharp/shallowlint-csharp.csproj (its packages take
// it too) and in the optional dependencies on the
// platform packages, commits it, tags it and pushes both; the tag's workflow stages the packages on npm (approved by
// hand) and creates the GitHub release with the binaries. Runs from a clean, up-to-date main after the checks pass.

import {execFileSync} from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const sh = (cmd, args, opts = {}) => execFileSync(cmd, args, {cwd: root, encoding: 'utf8', shell: process.platform === 'win32', ...opts});
const fail = msg => {
  console.error(`release: ${msg}`);
  process.exit(1);
};

const version = process.argv[2];
if (!version || !/^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/.test(version)) fail('usage: npm run release <major.minor.patch[-pre]>');

if (sh('git', ['branch', '--show-current']).trim() !== 'main') fail('not on main');
if (sh('git', ['status', '--porcelain']).trim()) fail('the working tree has changes');
sh('git', ['fetch', '--quiet', '--tags', 'origin']);
if (sh('git', ['rev-parse', 'HEAD']).trim() !== sh('git', ['rev-parse', 'origin/main']).trim()) fail('main differs from origin/main');
if (sh('git', ['tag', '--list', version]).trim()) fail(`tag ${version} exists`);

const file = path.join(root, 'package.json');
const pkg = JSON.parse(fs.readFileSync(file, 'utf8'));
if (pkg.version === version) fail(`package.json is already at ${version}`);

sh('go', ['vet', './...'], {stdio: 'inherit'});
sh('go', ['test', './...'], {stdio: 'inherit'});
sh(process.platform === 'win32' ? 'gradlew.bat' : './gradlew', ['--quiet', 'test'], {cwd: path.join(root, 'kotlin'), stdio: 'inherit'});
if (process.platform === 'darwin') sh('swift', ['test', '--quiet'], {cwd: path.join(root, 'swift'), stdio: 'inherit'});
sh('cargo', ['test', '--quiet', '--locked'], {cwd: path.join(root, 'rust'), stdio: 'inherit'});
sh('dotnet', ['run', '--project', 'tests', '-c', 'Release'], {cwd: path.join(root, 'csharp'), stdio: 'inherit'});

pkg.version = version;
for (const name of Object.keys(pkg.optionalDependencies)) pkg.optionalDependencies[name] = version;
fs.writeFileSync(file, `${JSON.stringify(pkg, null, 2)}\n`);
const swiftVersion = path.join(root, 'swift', 'Sources', 'ShallowlintSwift', 'Version.swift');
const swiftSource = fs.readFileSync(swiftVersion, 'utf8');
const swiftUpdated = swiftSource.replace(/frontendVersion = "[^"]*"/, `frontendVersion = "${version}"`);
if (swiftUpdated === swiftSource) fail(`no frontendVersion in ${path.relative(root, swiftVersion)}`);
fs.writeFileSync(swiftVersion, swiftUpdated);
const rustFiles = [];
for (const name of ['Cargo.toml', 'Cargo.lock']) {
  const rustFile = path.join(root, 'rust', name);
  const source = fs.readFileSync(rustFile, 'utf8');
  // The package's own version: the first `version` after `name = "shallowlint-rust"`.
  const updated = source.replace(/(name = "shallowlint-rust"\nversion = )"[^"]*"/, `$1"${version}"`);
  if (updated === source) fail(`no shallowlint-rust version in ${path.relative(root, rustFile)}`);
  fs.writeFileSync(rustFile, updated);
  rustFiles.push(path.relative(root, rustFile));
}
const csharpProject = path.join(root, 'csharp', 'shallowlint-csharp.csproj');
const csharpSource = fs.readFileSync(csharpProject, 'utf8');
const csharpUpdated = csharpSource.replace(/<Version>[^<]*<\/Version>/, `<Version>${version}</Version>`);
if (csharpUpdated === csharpSource) fail(`no Version in ${path.relative(root, csharpProject)}`);
fs.writeFileSync(csharpProject, csharpUpdated);
sh(
  'git',
  ['commit', '--quiet', '-S', '-m', `chore(release): ${version}`, 'package.json', path.relative(root, swiftVersion), ...rustFiles, path.relative(root, csharpProject)],
  {stdio: 'inherit'},
);
sh('git', ['tag', '-s', version, '-m', version], {stdio: 'inherit'});
sh('git', ['push', '--quiet', '--atomic', 'origin', 'main', version], {stdio: 'inherit'});
console.log(
  `release: ${version} tagged and pushed; once the workflow has staged it on npm: npm stage list shallowlint ` +
    '(and each @veksa/shallowlint-<platform>, @veksa/shallowlint-kotlin, @veksa/shallowlint-swift and its two ' +
    '@veksa/shallowlint-swift-darwin-<arch>, @veksa/shallowlint-rust and its five ' +
    '@veksa/shallowlint-rust-<platform>-<arch>, @veksa/shallowlint-csharp and its five ' +
    '@veksa/shallowlint-csharp-<platform>-<arch>), then npm stage approve <id> for every one',
);
