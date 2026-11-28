/**
 * Finds the TypeScript projects in a repository: every `tsconfig.json` and
 * `jsconfig.json` git knows, the configs their `references` name, and the
 * package each one sits in. A source file belongs to exactly one project, the
 * nearest one whose program includes it, so a monorepo with a server, a web
 * app and a mobile app is read as separate projects.
 */
import { createHash } from 'node:crypto';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import path from 'node:path';

import ts from '@typescript/typescript6';

import { listFiles, markedGenerated, type RepositoryFiles } from './files.js';

export type Preset = 'nest' | 'react' | 'react-native' | 'expo';

/** A React Native platform, or `null` for code that is not platform-specific. */
export type Platform = 'ios' | 'android' | 'web' | null;

export interface PackageInfo {
  /** Folder of the `package.json`, relative to the repository root (`''` for the root). */
  readonly dir: string;
  readonly name: string | null;
  readonly dependencies: ReadonlySet<string>;
}

export interface Project {
  /** Path of the config, relative to the repository root. */
  readonly config: string;
  /** Absolute path of the config. */
  readonly configPath: string;
  /** Folder of the config, relative to the repository root. */
  readonly dir: string;
  readonly options: ts.CompilerOptions;
  readonly projectReferences: readonly ts.ProjectReference[];
  /** Every file of the program, absolute: what the checker loads. */
  readonly programFiles: readonly string[];
  /** Source files this project owns, relative to the repository root. */
  readonly files: readonly string[];
  readonly package: PackageInfo | null;
  readonly presets: ReadonlySet<Preset>;
  /** One checker pass per entry. */
  readonly platforms: readonly Platform[];
  readonly diagnostics: readonly string[];
}

export interface Workspace {
  readonly root: string;
  readonly projects: readonly Project[];
  /** Source files skipped as generated, with the reason. */
  readonly generated: ReadonlyMap<string, string>;
  /**
   * The repository's own packages: name → folder relative to the root. An import of one leads to its sources even
   * where `node_modules` does not link it (not installed, or a name two folders claim — then it is left out).
   */
  readonly packages: ReadonlyMap<string, string>;
  /** A hash of which files the repository has: equal while none is added, removed or renamed. */
  readonly listing: string;
  readonly diagnostics: readonly string[];
}

const CONFIG_NAMES = new Set(['tsconfig.json', 'jsconfig.json']);
/** `tsconfig.native.json`, `tsconfig.app.json`: a second program over the same folder. */
const OTHER_CONFIG = /^tsconfig\.[\w-]+\.json$/;

function isConfigName(name: string): boolean {
  return CONFIG_NAMES.has(name) || OTHER_CONFIG.test(name);
}
const SOURCE = /\.(?:[cm]?tsx?|[cm]?jsx?)$/;
const DECLARATION = /\.d\.[cm]?ts$|\.d\.[^/]+\.ts$/;
const GENERATED_PATH = /(?:^|\/)(?:__generated__|generated|\.generated)(?:\/|$)|\.(?:generated|gen)\.[cm]?[jt]sx?$/;

function toPosix(file: string): string {
  return path.sep === '/' ? file : file.split(path.sep).join('/');
}

/** A path relative to `root`, with forward slashes. */
export function relativeTo(root: string, file: string): string {
  // The compiler's file names are absolute and normalized: most are the root plus a tail, no need to walk segments.
  if (
    file.length > root.length + 1 &&
    file.startsWith(root) &&
    file[root.length] === path.sep &&
    !file.includes(`${path.sep}.`) &&
    !file.endsWith(path.sep) &&
    !file.includes(`${path.sep}${path.sep}`)
  ) {
    return toPosix(file.slice(root.length + 1));
  }
  return toPosix(path.relative(root, file));
}

function isInside(relative: string): boolean {
  return relative !== '' && !relative.startsWith('../') && relative !== '..' && !path.isAbsolute(relative);
}

function diagnosticText(diagnostic: ts.Diagnostic): string {
  return ts.flattenDiagnosticMessageText(diagnostic.messageText, '\n');
}

function readPackages(repository: RepositoryFiles): Map<string, PackageInfo> {
  const packages = new Map<string, PackageInfo>();
  for (const file of repository.files) {
    if (path.posix.basename(file) !== 'package.json') continue;
    try {
      const json = JSON.parse(readFileSync(path.join(repository.root, file), 'utf8')) as Record<string, unknown>;
      const dependencies = new Set<string>();
      for (const field of ['dependencies', 'devDependencies', 'peerDependencies']) {
        const value = json[field];
        if (value && typeof value === 'object') for (const name of Object.keys(value)) dependencies.add(name);
      }
      const dir = path.posix.dirname(file);
      packages.set(dir === '.' ? '' : dir, {
        dir: dir === '.' ? '' : dir,
        name: typeof json['name'] === 'string' ? json['name'] : null,
        dependencies,
      });
    } catch {
      // A broken package.json only loses preset detection for its folder.
    }
  }
  return packages;
}

function packageFolders(packages: ReadonlyMap<string, PackageInfo>): Map<string, string> {
  const folders = new Map<string, string>();
  const claimed = new Set<string>();
  for (const { dir, name } of packages.values()) {
    if (name === null || dir === '') continue;
    if (claimed.has(name)) folders.delete(name);
    else folders.set(name, dir);
    claimed.add(name);
  }
  return new Map([...folders].toSorted(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0)));
}

function nearestPackage(packages: ReadonlyMap<string, PackageInfo>, dir: string): PackageInfo | null {
  let current = dir;
  for (;;) {
    const found = packages.get(current);
    if (found) return found;
    if (current === '') return null;
    const parent = path.posix.dirname(current);
    current = parent === '.' ? '' : parent;
  }
}

export function presetsOf(info: PackageInfo | null): Set<Preset> {
  const presets = new Set<Preset>();
  if (!info) return presets;
  const has = (name: string): boolean => info.dependencies.has(name);
  if (has('@nestjs/core') || has('@nestjs/common')) presets.add('nest');
  if (has('react')) presets.add('react');
  if (has('react-native')) presets.add('react-native');
  if (has('expo')) presets.add('expo');
  return presets;
}

/** Why a source file counts as generated by its path alone, or `null`. */
export function generatedByPath(file: string): string | null {
  if (DECLARATION.test(file)) return 'declaration file';
  if (GENERATED_PATH.test(file)) return 'generated path';
  return null;
}

interface ParsedConfig {
  readonly configPath: string;
  readonly parsed: ts.ParsedCommandLine | null;
  readonly diagnostics: readonly string[];
}

type ReadDirectory = NonNullable<ts.System['readDirectory']>;

type MatchFiles = (
  path: string,
  extensions: readonly string[] | undefined,
  excludes: readonly string[] | undefined,
  includes: readonly string[] | undefined,
  useCaseSensitiveFileNames: boolean,
  currentDirectory: string,
  depth: number | undefined,
  getFileSystemEntries: (path: string) => { readonly files: readonly string[]; readonly directories: readonly string[] },
  realpath: (path: string) => string,
) => string[];

/**
 * `ts.sys.readDirectory` over one listing of each folder: configs that extend one base each walk the whole repository
 * with the same `include`, and on a big one the walks were most of discovery. The listing is the compiler's own —
 * symlinks followed, names sorted.
 */
function cachedReadDirectory(): ReadDirectory {
  const matchFiles = (ts as unknown as { matchFiles?: MatchFiles }).matchFiles;
  if (typeof matchFiles !== 'function' || !ts.sys.realpath) return ts.sys.readDirectory.bind(ts.sys);
  const realpath = ts.sys.realpath.bind(ts.sys);
  const entries = new Map<string, { files: string[]; directories: string[] }>();
  const realpaths = new Map<string, string>();
  const list = (dir: string): { files: string[]; directories: string[] } => {
    let listed = entries.get(dir);
    if (listed) return listed;
    listed = { files: [], directories: [] };
    try {
      for (const dirent of readdirSync(dir || '.', { withFileTypes: true })) {
        const stat = dirent.isSymbolicLink() ? statSync(path.join(dir, dirent.name), { throwIfNoEntry: false }) : dirent;
        if (stat?.isFile()) listed.files.push(dirent.name);
        else if (stat?.isDirectory()) listed.directories.push(dirent.name);
      }
      listed.files.sort();
      listed.directories.sort();
    } catch {
      // Unreadable: empty, as the compiler has it.
    }
    entries.set(dir, listed);
    return listed;
  };
  const real = (file: string): string => {
    let known = realpaths.get(file);
    if (known === undefined) realpaths.set(file, (known = realpath(file)));
    return known;
  };
  // Configs that extend one base pass its patterns rebased to their own folder: the same walk under another name.
  const walks = new Map<string, string[]>();
  const absolute = (dir: string, patterns: readonly string[] | undefined): string =>
    (patterns ?? []).map((pattern) => path.resolve(dir, pattern)).join('\0');
  return (dir, extensions, excludes, includes, depth) => {
    const key = [absolute(dir, includes), absolute(dir, excludes), (extensions ?? []).join(','), depth ?? ''].join('\n');
    let files = walks.get(key);
    if (files === undefined) {
      files = matchFiles(dir, extensions, excludes, includes, ts.sys.useCaseSensitiveFileNames, process.cwd(), depth, list, real);
      walks.set(key, files);
    }
    return [...files];
  };
}

function parseConfig(configPath: string, readDirectory: ReadDirectory): ParsedConfig {
  const diagnostics: string[] = [];
  const host: ts.ParseConfigFileHost = {
    ...ts.sys,
    readDirectory,
    onUnRecoverableConfigFileDiagnostic: (diagnostic) => diagnostics.push(diagnosticText(diagnostic)),
  };
  const parsed = ts.getParsedCommandLineOfConfigFile(configPath, {}, host) ?? null;
  for (const diagnostic of parsed?.errors ?? []) {
    // A config that matches no files is a solution config, not a problem.
    if (diagnostic.code !== 18003) diagnostics.push(diagnosticText(diagnostic));
  }
  return { configPath, parsed, diagnostics };
}

function referencedConfig(reference: ts.ProjectReference): string {
  return ts.resolveProjectReferencePath(reference);
}

/**
 * Ownership order for a file: a config whose folder contains it beats one that reaches out to it, then the deepest
 * config folder, then `tsconfig.json` over other names, then the path.
 */
function rank(file: string, project: { dir: string; config: string }): readonly [number, number, number, string] {
  const contains = isUnder(file, project.dir) ? 0 : 1;
  const depth = project.dir === '' ? 0 : project.dir.split('/').length;
  const named = CONFIG_NAMES.has(path.posix.basename(project.config)) ? 0 : 1;
  return [contains, -depth, named, project.config];
}

function better(file: string, a: { dir: string; config: string }, b: { dir: string; config: string }): boolean {
  const [x, y] = [rank(file, a), rank(file, b)];
  return (x[0] - y[0] || x[1] - y[1] || x[2] - y[2] || x[3].localeCompare(y[3])) < 0;
}

function platformsOf(presets: ReadonlySet<Preset>, info: PackageInfo | null): Platform[] {
  if (!presets.has('react-native') && !presets.has('expo')) return [null];
  return info?.dependencies.has('react-native-web') ? ['ios', 'android', 'web'] : ['ios', 'android'];
}

const PLATFORM_SUFFIX = /\.(ios|android|native|web)(?=\.[cm]?[jt]sx?$)/;

/** The platform suffix of a file name (`ring.ios.ts` → `ios`), or `null`. */
export function platformSuffix(file: string): 'ios' | 'android' | 'native' | 'web' | null {
  const match = PLATFORM_SUFFIX.exec(path.posix.basename(file));
  return (match?.[1] as 'ios' | 'android' | 'native' | 'web' | undefined) ?? null;
}

/** Whether a file takes part in a pass for `platform`. */
export function visibleOn(file: string, platform: Platform): boolean {
  const suffix = platformSuffix(file);
  if (suffix === null || platform === null) return true;
  if (suffix === 'native') return platform === 'ios' || platform === 'android';
  return suffix === platform;
}

export interface DiscoverOptions {
  /** Paths, relative to the root, that are not read at all: neither configs nor sources. */
  readonly exclude?: (file: string) => boolean;
  /** Paths treated as generated: read by the compiler, left out of the model. */
  readonly generated?: (file: string) => boolean;
}

export function discover(root: string, options: DiscoverOptions = {}): Workspace {
  const excluded = options.exclude ?? (() => false);
  const configGenerated = options.generated ?? (() => false);
  const repository = listFiles(root);
  const packages = readPackages(repository);
  const diagnostics: string[] = [];

  const queue = repository.files
    .filter((file) => isConfigName(path.posix.basename(file)) && !excluded(file))
    .map((file) => path.join(repository.root, file));
  const configs = new Map<string, ParsedConfig>();
  const readDirectory = cachedReadDirectory();
  while (queue.length > 0) {
    const configPath = path.resolve(queue.shift() ?? '');
    if (configs.has(configPath)) continue;
    const relative = relativeTo(repository.root, configPath);
    if (!isInside(relative) || excluded(relative)) continue;
    const config = parseConfig(configPath, readDirectory);
    configs.set(configPath, config);
    for (const reference of config.parsed?.projectReferences ?? []) queue.push(referencedConfig(reference));
  }
  // A config others extend is a base, not a program: `tsconfig.base.json` with no `include` would claim every file.
  const bases = new Set<string>();
  for (const config of configs.values()) {
    const raw: unknown = config.parsed?.raw;
    const extended = typeof raw === 'object' && raw !== null ? (raw as { extends?: unknown }).extends : undefined;
    for (const entry of Array.isArray(extended) ? extended : [extended]) {
      if (typeof entry !== 'string' || !entry.startsWith('.')) continue;
      const target = path.resolve(path.dirname(config.configPath), entry);
      bases.add(target.endsWith('.json') ? target : `${target}.json`);
    }
  }
  for (const base of bases) {
    if (!CONFIG_NAMES.has(path.basename(base))) configs.delete(base);
  }

  const generated = new Map<string, string>();
  const known = new Set(repository.files);
  interface Draft {
    readonly config: ParsedConfig;
    readonly relative: string;
    readonly dir: string;
    readonly sources: string[];
  }
  const drafts: Draft[] = [];
  for (const config of configs.values()) {
    const relative = relativeTo(repository.root, config.configPath);
    if (!config.parsed) {
      diagnostics.push(`${relative}: ${config.diagnostics.join('; ') || 'cannot be read'}`);
      continue;
    }
    const sources: string[] = [];
    for (const fileName of config.parsed.fileNames) {
      const file = relativeTo(repository.root, path.isAbsolute(fileName) ? fileName : path.resolve(fileName));
      if (!isInside(file) || !SOURCE.test(file) || file.split('/').includes('node_modules') || excluded(file)) continue;
      const reason = generatedByPath(file) ?? (configGenerated(file) ? 'config' : null);
      if (reason) {
        if (!DECLARATION.test(file)) generated.set(file, reason);
        continue;
      }
      if (!known.has(file) && repository.git) continue; // Ignored by git: build output, vendored code.
      sources.push(file);
    }
    const dir = path.posix.dirname(relative);
    drafts.push({ config, relative, dir: dir === '.' ? '' : dir, sources });
  }

  const owner = new Map<string, Draft>();
  for (const draft of drafts) {
    for (const file of draft.sources) {
      const current = owner.get(file);
      const candidate = { dir: draft.dir, config: draft.relative };
      if (!current || better(file, candidate, { dir: current.dir, config: current.relative })) owner.set(file, draft);
    }
  }

  const allSources = [...owner.keys()];
  for (const file of markedGenerated(repository, allSources)) {
    owner.delete(file);
    generated.set(file, 'linguist-generated');
  }

  const projects: Project[] = [];
  for (const draft of drafts.toSorted((a, b) => a.relative.localeCompare(b.relative))) {
    const files = draft.sources.filter((file) => owner.get(file) === draft).toSorted();
    if (files.length === 0) continue;
    const parsed = draft.config.parsed;
    if (!parsed) continue;
    const info = nearestPackage(packages, draft.dir);
    const presets = presetsOf(info);
    projects.push({
      config: draft.relative,
      configPath: draft.config.configPath,
      dir: draft.dir,
      options: parsed.options,
      projectReferences: parsed.projectReferences ?? [],
      programFiles: parsed.fileNames.map((fileName) => path.resolve(fileName)),
      files,
      package: info,
      presets,
      platforms: platformsOf(presets, info),
      diagnostics: draft.config.diagnostics,
    });
  }
  const listing = createHash('sha256').update(repository.files.join('\0')).digest('hex');
  return { root: repository.root, projects, generated, packages: packageFolders(packages), listing, diagnostics };
}

function isUnder(file: string, dir: string): boolean {
  return dir === '' || file.startsWith(`${dir}/`);
}
