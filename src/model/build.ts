/**
 * Builds the {@link Model}: discovers the projects, reads every owned file's
 * facts, resolves references and imports once per platform, and merges the
 * passes so a reference seen on iOS and Android is one reference.
 */
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { setFlagsFromString } from 'node:v8';
import { runInNewContext } from 'node:vm';

import { discover, platformSuffix, relativeTo, visibleOn, type Platform, type Project, type Workspace } from '../discover/projects.js';
import {
  declaresGlobals,
  declKey,
  type DeclKey,
  type ModuleTarget,
  type SemanticBackend,
  type SemanticWorkspace,
} from '../semantic/backend.js';
import { stradaBackend } from '../semantic/strada/index.js';
import { locate, type FileFacts } from '../syntax/facts.js';
import { readFacts } from '../syntax/walk.js';
import { version } from '../version.js';
import type { ImportEdge, Item, Model, Module, ProjectSummary, Reference } from './types.js';

const TEST_FILE =
  /(?:^|\/)(?:__tests__|__mocks__|__fixtures__|__e2e__|__testing__|__evals__|tests?|_?e2e)\/|\.(?:(?:\w+-)?test|(?:\w+-)?spec|e2e|eval|testing|stories)\.[cm]?[jt]sx?$/;

/** Tests, mocks and stories: they use a module's internals on purpose, so they are not callers for the rules. */
export function isTestFile(file: string): boolean {
  return TEST_FILE.test(file);
}

const EXTENSION = /\.(?:[cm]?tsx?|[cm]?jsx?)$/;

/** The module a file belongs to: its path without extension and platform suffix; an index file stands for its folder. */
export function moduleOf(file: string): string {
  const suffix = platformSuffix(file);
  let stem = file.replace(EXTENSION, '');
  if (suffix) stem = stem.slice(0, -(suffix.length + 1));
  if (path.posix.basename(stem) === 'index') {
    const dir = path.posix.dirname(stem);
    return dir === '.' ? '' : dir;
  }
  return stem;
}

function parentOf(id: string, floor: string): string | null {
  if (id === floor) return null;
  const dir = path.posix.dirname(id);
  const parent = dir === '.' ? '' : dir;
  if (floor !== '' && !`${parent}/`.startsWith(`${floor}/`)) return null;
  return parent;
}

export function readText(root: string, file: string): string {
  const text = readFileSync(path.join(root, file), 'utf8');
  // The compiler drops a byte order mark; positions must agree with it.
  return text.charCodeAt(0) === 0xfeff ? text.slice(1) : text;
}

/** What one semantic pass found in one file. */
export interface Pass {
  /** A reference, by its index in the file's facts, and the declaration it names: only those that name one. */
  readonly targets: readonly (readonly [number, DeclKey])[];
  /** Where each import of the file's facts leads. */
  readonly imports: readonly ModuleTarget[];
  /** The repository files whose text can change this pass. */
  readonly dependencies: readonly string[];
}

export interface FileRecord {
  readonly hash: string;
  readonly project: string;
  readonly facts: FileFacts;
  /** By platform: `ios`, `android`, `web`, or `-` for a project without platforms. */
  readonly passes: Readonly<Record<string, Pass>>;
}

/**
 * What a build hands the next one. A file's pass is reused while `key` — the inputs every file depends on — is the
 * same and neither the file nor anything it depends on, directly or not, changed.
 */
export interface BuildState {
  readonly version: string;
  readonly key: string;
  readonly files: Readonly<Record<string, FileRecord>>;
  /** Hashes of files outside the projects that a pass depends on: generated sources, declaration files. */
  readonly outside: Readonly<Record<string, string>>;
  /** The repository's file listing the semantic memo was made over. */
  readonly listing: string;
  /** The backend's memo ({@link SemanticWorkspace.memo}): reused while the key and the listing are the same. */
  readonly semantic: unknown;
}

export interface BuildOptions {
  readonly backend?: SemanticBackend;
  readonly workspace?: Workspace;
  /** An earlier build's state: its facts and passes are reused where nothing they depend on changed. */
  readonly previous?: BuildState | null;
}

export interface Build {
  readonly model: Model;
  readonly state: BuildState;
  /** The files the compiler was asked about, counted once per platform: 0 when every pass was reused. */
  readonly resolved: number;
}

interface FileEntry {
  readonly project: Project;
  readonly facts: FileFacts;
  readonly module: string;
}

const LOCK_FILES = ['yarn.lock', 'package-lock.json', 'pnpm-lock.yaml', 'bun.lock'];

function hashText(text: string): string {
  return createHash('sha1').update(text).digest('hex');
}

function readOptional(file: string): string {
  try {
    return readFileSync(file, 'utf8');
  } catch {
    return '';
  }
}

const platformKey = (platform: Platform): string => platform ?? '-';

/** The tail of a specifier, as an added file could answer it: `money` for `../core/money.js`. */
function specifierTail(specifier: string): string {
  const tail = specifier.split('/').at(-1) ?? '';
  return tail.replace(/\.(?:[cm]?[jt]sx?)$/, '');
}

/**
 * One full collection once the compiler's programs are closed. Their syntax trees are gigabytes on a large repository,
 * and V8 leaves them in place until its heap limit; the model and the rules would then be built on top of them.
 */
function collectGarbage(): void {
  try {
    setFlagsFromString('--expose-gc');
    (runInNewContext('gc') as () => void)();
  } catch {
    // Without it the run only peaks higher.
  }
}

export function buildModel(root: string, options: BuildOptions = {}): Model {
  return build(root, options).model;
}

export function build(root: string, options: BuildOptions = {}): Build {
  const backend = options.backend ?? stradaBackend;
  const workspace = options.workspace ?? discover(root);
  const generated: Record<string, string> = Object.fromEntries(workspace.generated);
  const diagnostics = [...workspace.diagnostics];
  const previous = options.previous?.version === version ? options.previous : null;

  const files = new Map<string, FileEntry>();
  const hashes = new Map<string, string>();
  /** Each file's text while the compiler may need it: read once for the hash and the facts, then given to the programs. */
  const texts = new Map<string, string>();
  const modules = new Map<string, { parent: string | null; files: string[]; project: string }>();
  const addModule = (id: string, project: Project): void => {
    let current: string | null = id;
    while (current !== null && !modules.has(current)) {
      const parent = parentOf(current, project.dir);
      modules.set(current, { parent, files: [], project: project.config });
      current = parent;
    }
  };

  // The inputs every file depends on: a change to one invalidates every pass.
  const inputs = createHash('sha256');
  const addKey = (label: string, text: string): void => {
    inputs.update(label).update('\0').update(text).update('\0');
  };
  addKey('version', version);
  addKey('backend', backend.name);
  for (const lock of LOCK_FILES) addKey(lock, readOptional(path.join(workspace.root, lock)));
  addKey('generated', JSON.stringify([...workspace.generated].toSorted(([a], [b]) => a.localeCompare(b))));
  addKey('root', workspace.root);
  addKey('packages', JSON.stringify([...workspace.packages]));
  addKey('package.json', readOptional(path.join(workspace.root, 'package.json')));
  for (const dir of workspace.packages.values()) addKey(`package ${dir}`, readOptional(path.join(workspace.root, dir, 'package.json')));
  const ownedFiles = new Set<string>();
  /** Files that may declare global names: every program takes them in. */
  const globals = new Set<string>();
  for (const project of workspace.projects) {
    addKey('config', `${project.config}\n${readOptional(project.configPath)}`);
    addKey('options', JSON.stringify(project.options));
    addKey('platforms', JSON.stringify(project.platforms));
    if (project.package) addKey('package', readOptional(path.join(workspace.root, project.package.dir, 'package.json')));
    for (const file of project.files) ownedFiles.add(file);
  }

  for (const project of workspace.projects) {
    for (const diagnostic of project.diagnostics) diagnostics.push(`${project.config}: ${diagnostic}`);
    for (const file of project.files) {
      const text = readText(workspace.root, file);
      const hash = hashText(text);
      hashes.set(file, hash);
      texts.set(file, text);
      // A file that declares global names can change what any file means.
      if (declaresGlobals(file, text)) {
        addKey(`global ${file}`, hash);
        globals.add(file);
      }
      const earlier = previous?.files[file];
      const facts = earlier?.hash === hash ? earlier.facts : readFacts(file, text);
      if (facts.generatedHeader) {
        generated[file] = 'generated header';
        continue;
      }
      for (const error of facts.parseErrors.slice(0, 1)) diagnostics.push(`${file}: ${error}`);
      const module = moduleOf(file);
      addModule(module, project);
      modules.get(module)?.files.push(file);
      files.set(file, { project, facts, module });
    }
  }
  // Program files no project owns — declaration files mostly — are seen by every program that lists them.
  const unowned = new Set<string>();
  for (const project of workspace.projects) {
    for (const fileName of project.programFiles) {
      const file = relativeTo(workspace.root, fileName);
      if (!ownedFiles.has(file)) unowned.add(file);
    }
  }
  for (const file of [...unowned].toSorted()) {
    addKey(`program ${file}`, hashText(readOptional(path.join(workspace.root, file))));
    globals.add(file);
  }
  const stateKey = inputs.digest('hex');

  const outsideHashes = new Map<string, string>();
  const hashOutside = (file: string): string => {
    let hash = outsideHashes.get(file);
    if (hash === undefined) outsideHashes.set(file, (hash = hashText(readOptional(path.join(workspace.root, file)))));
    return hash;
  };

  // The files whose passes cannot be reused: edited, added, moved between projects, or depending on such a file.
  const reusable = previous?.key === stateKey ? previous : null;
  const dirty = new Set<string>();
  if (reusable) {
    const changed: string[] = [];
    for (const [file, record] of Object.entries(reusable.files)) {
      const entry = files.get(file);
      if (!entry || hashes.get(file) !== record.hash) changed.push(file);
      else if (record.project !== entry.project.config) dirty.add(file);
    }
    for (const [file, hash] of Object.entries(reusable.outside)) if (hashOutside(file) !== hash) changed.push(file);
    const dependents = new Map<string, string[]>();
    for (const [file, record] of Object.entries(reusable.files)) {
      for (const pass of Object.values(record.passes)) {
        for (const dependency of pass.dependencies) {
          const list = dependents.get(dependency);
          if (list) list.push(file);
          else dependents.set(dependency, [file]);
        }
      }
    }
    const queue = [...changed];
    for (const file of changed) dirty.add(file);
    while (queue.length > 0) {
      for (const dependent of dependents.get(queue.pop() ?? '') ?? []) {
        if (dirty.has(dependent)) continue;
        dirty.add(dependent);
        queue.push(dependent);
      }
    }
    // An added file can take over a specifier that led elsewhere, or nowhere: `./money` from `money/index.ts`.
    const added = [...files.keys()].filter((file) => reusable.files[file] === undefined);
    if (added.length > 0) {
      const names = new Set<string>(['', '.', '..']);
      for (const file of added) {
        dirty.add(file);
        names.add(path.posix.basename(moduleOf(file)));
        names.add(path.posix.basename(file).replace(/\..*$/, ''));
      }
      for (const [file, record] of Object.entries(reusable.files)) {
        if (dirty.has(file)) continue;
        const unresolved = Object.values(record.passes).some((pass) => pass.imports.some((target) => target.kind === 'unresolved'));
        if (unresolved || record.facts.imports.some((fact) => names.has(specifierTail(fact.specifier)))) dirty.add(file);
      }
    }
  }

  const items = new Map<DeclKey, Item & { forwardsTo: DeclKey | null }>();
  const forwards = new Map<DeclKey, DeclKey>();
  /** What the reference at a position resolved to, on the first platform that resolved it. */
  const resolvedAt = new Map<DeclKey, DeclKey>();
  for (const [file, { facts, module }] of files) {
    for (const item of facts.items) {
      const key = declKey(file, item.position);
      const { line, column } = locate(facts.lineStarts, item.position);
      items.set(key, {
        key,
        name: item.name,
        kind: item.kind,
        module,
        file,
        line,
        column,
        parent: item.parent === null ? null : declKey(file, item.parent),
        exported: item.exported,
        visibility: item.visibility,
        static: item.static,
        readonly: item.readonly,
        decorators: item.decorators,
        forwardsTo: null,
        constructorLogic: item.constructorLogic,
        constant: item.constant,
        extends: item.extends,
      });
      if (item.forward !== null) forwards.set(key, declKey(file, item.forward));
    }
  }

  const itemNames = new Set([...items.values()].map((item) => item.name));
  const references = new Map<string, Reference & { platforms: Platform[]; access: Reference['access'] }>();
  const viaOf = new Map<Reference, DeclKey>();
  const imports = new Map<string, ImportEdge & { platforms: Platform[] }>();
  const unresolvedImports = new Set<string>();
  const resolvedSomewhere = new Set<string>();

  // The semantic passes: reused where nothing changed, the rest asked of the compiler.
  const passes = new Map<string, Record<string, Pass>>();
  let resolved = 0;
  // The memo holds module resolutions: a file added or removed can change them, an edit cannot.
  const memo = previous?.key === stateKey && previous.listing === workspace.listing ? previous.semantic : undefined;
  let semanticMemo: unknown = memo;
  {
    using session: SemanticWorkspace = backend.openWorkspace(workspace.root, workspace.packages, { globals, memo, texts });
    for (const project of workspace.projects) {
      const owned = project.files.filter((file) => files.has(file));
      for (const platform of project.platforms) {
        const visible = owned.filter((file) => visibleOn(file, platform));
        const platformId = platformKey(platform);
        const ask: string[] = [];
        for (const file of visible) {
          const earlier = reusable && !dirty.has(file) ? reusable.files[file]?.passes[platformId] : undefined;
          if (earlier) setPass(passes, file, platformId, earlier);
          else ask.push(file);
        }
        if (ask.length === 0) continue;
        resolved += ask.length;
        using semantic = session.openProject(project, platform, ask);
        for (const file of ask) {
          const facts = files.get(file)?.facts;
          if (!facts) continue;
          // Only a name some item has, or a name an import binds, can lead to an item: the rest are locals and globals.
          const bound = new Set(facts.imports.flatMap((fact) => fact.bindings));
          const candidates: number[] = [];
          facts.references.forEach((reference, index) => {
            if (itemNames.has(reference.name) || bound.has(reference.name)) candidates.push(index);
          });
          const found = semantic.resolve(
            file,
            candidates.map((index) => facts.references[index]?.position ?? -1),
          );
          // Only what names an item is kept: a local's declaration is half of all answers and never read. An item a later
          // build adds sits in a file this one depends on, or in this file, and either change asks again.
          const targets: (readonly [number, DeclKey])[] = [];
          candidates.forEach((index, at) => {
            const target = found[at];
            if (target && items.has(target)) targets.push([index, target]);
          });
          setPass(passes, file, platformId, {
            targets,
            imports: semantic.resolveImports(file, facts.imports),
            dependencies: semantic.dependencies(file),
          });
        }
      }
    }
    if (resolved > 0) semanticMemo = session.memo();
  }
  texts.clear();
  if (resolved > 0) collectGarbage();

  for (const project of workspace.projects) {
    const owned = project.files.filter((file) => files.has(file));
    for (const platform of project.platforms) {
      for (const file of owned) {
        if (!visibleOn(file, platform)) continue;
        const entry = files.get(file);
        const pass = passes.get(file)?.[platformKey(platform)];
        if (!entry || !pass) continue;
        const { facts, module } = entry;

        for (const [index, target] of pass.targets) {
          const reference = facts.references[index];
          if (!reference || !items.has(target)) continue;
          const at = declKey(file, reference.position);
          if (at === target) continue;
          if (!resolvedAt.has(at)) resolvedAt.set(at, target);
          const id = `${at}>${target}`;
          const existing = references.get(id);
          if (existing) {
            if (!existing.platforms.includes(platform)) existing.platforms.push(platform);
            continue;
          }
          const { line, column } = locate(facts.lineStarts, reference.position);
          references.set(id, {
            target,
            from: reference.from === null ? null : declKey(file, reference.from),
            module,
            file,
            line,
            column,
            access: reference.access,
            inFunction: reference.inFunction,
            inDecorator: reference.inDecorator,
            onLocal: reference.onLocal,
            jsx: reference.jsx,
            handedOver: reference.handedOver,
            platforms: [platform],
          });
          const created = references.get(id);
          if (created && reference.via !== null) viaOf.set(created, declKey(file, reference.via));
        }

        // A value import whose names are only used as types is erased: a type edge. Decorator metadata keeps the
        // types of a decorated class's members at runtime, so a file with decorators erases nothing.
        const keepsTypes =
          project.options.emitDecoratorMetadata === true && facts.references.some((reference) => reference.inDecorator);
        const valueUses = new Set([
          ...facts.references.filter((reference) => reference.access !== 'type').map((reference) => reference.name),
          ...facts.localExports,
        ]);
        const typeOnly = (fact: (typeof facts.imports)[number]): boolean =>
          !keepsTypes &&
          !fact.reexport &&
          fact.names.length > 0 &&
          fact.names.every((name) => !valueUses.has(name));
        facts.imports.forEach((fact, index) => {
          const target = pass.imports[index];
          if (!target) return;
          const where = `${file}: ${fact.specifier}`;
          if (target.kind !== 'unresolved') resolvedSomewhere.add(where);
          let to: string;
          if (target.kind === 'file') {
            const targetEntry = files.get(target.file);
            if (targetEntry) to = targetEntry.module;
            else if (generated[target.file] !== undefined) return;
            else to = moduleOf(target.file);
          } else if (target.kind === 'package') {
            to = `package:${target.name}`;
          } else if (target.kind === 'declaration' || target.kind === 'asset') {
            return;
          } else {
            unresolvedImports.add(where);
            return;
          }
          if (to === module) return;
          const kind = fact.kind === 'value' && typeOnly(fact) ? 'type' : fact.kind;
          const id = `${file}:${fact.position}>${to}`;
          const existing = imports.get(id);
          if (existing) {
            if (!existing.platforms.includes(platform)) existing.platforms.push(platform);
            return;
          }
          imports.set(id, {
            from: module,
            to,
            kind,
            reexport: fact.reexport,
            specifier: fact.specifier,
            file,
            line: locate(facts.lineStarts, fact.position).line,
            platforms: [platform],
          });
        });
      }
    }
  }

  // `store.delete(key)` on the repository's own class is a call to its interface, not a mutation of `store`.
  for (const reference of references.values()) {
    const via = viaOf.get(reference);
    if (via !== undefined && resolvedAt.has(via)) reference.access = 'read';
  }

  for (const [key, at] of forwards) {
    const item = items.get(key);
    const target = resolvedAt.get(at);
    if (item && target && target !== key) item.forwardsTo = target;
  }

  const projects: ProjectSummary[] = workspace.projects.map((project) => ({
    config: project.config,
    dir: project.dir,
    package: project.package?.name ?? null,
    presets: [...project.presets].toSorted(),
    platforms: project.platforms,
    files: project.files.filter((file) => files.has(file)).length,
  }));

  const moduleList: Module[] = [...modules]
    .map(([id, module]) => ({ id, parent: module.parent, files: module.files.toSorted(), project: module.project }))
    .toSorted((a, b) => a.id.localeCompare(b.id));

  const records: Record<string, FileRecord> = {};
  const outside: Record<string, string> = {};
  for (const [file, entry] of files) {
    const filePasses = passes.get(file) ?? {};
    records[file] = { hash: hashes.get(file) ?? '', project: entry.project.config, facts: entry.facts, passes: filePasses };
    for (const pass of Object.values(filePasses)) {
      for (const dependency of pass.dependencies) if (!files.has(dependency)) outside[dependency] = hashOutside(dependency);
    }
  }

  const model: Model = {
    version,
    backend: backend.name,
    root: workspace.root,
    projects,
    modules: moduleList,
    items: [...items.values()],
    references: [...references.values()],
    imports: [...imports.values()],
    generated: Object.fromEntries(Object.entries(generated).toSorted(([a], [b]) => a.localeCompare(b))),
    unresolvedImports: [...unresolvedImports].filter((where) => !resolvedSomewhere.has(where)).toSorted(),
    diagnostics,
  };
  return {
    model,
    state: { version, key: stateKey, files: records, outside, listing: workspace.listing, semantic: semanticMemo },
    resolved,
  };
}

function setPass(passes: Map<string, Record<string, Pass>>, file: string, platform: string, pass: Pass): void {
  const record = passes.get(file);
  if (record) record[platform] = pass;
  else passes.set(file, { [platform]: pass });
}
