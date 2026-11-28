/**
 * Builds the {@link Model}: discovers the projects, reads every owned file's
 * facts, resolves references and imports once per platform, and merges the
 * passes so a reference seen on iOS and Android is one reference.
 */
import { readFileSync } from 'node:fs';
import path from 'node:path';

import { discover, platformSuffix, visibleOn, type Platform, type Project, type Workspace } from '../discover/projects.js';
import { declKey, type DeclKey, type SemanticBackend } from '../semantic/backend.js';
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

export interface BuildOptions {
  readonly backend?: SemanticBackend;
  /** Facts already read for a file, by path; misses are read from disk. */
  readonly facts?: (file: string, text: string) => FileFacts;
  readonly workspace?: Workspace;
}

interface FileEntry {
  readonly project: Project;
  readonly facts: FileFacts;
  readonly module: string;
}

export function buildModel(root: string, options: BuildOptions = {}): Model {
  const backend = options.backend ?? stradaBackend;
  const workspace = options.workspace ?? discover(root);
  const readFileFacts = options.facts ?? ((file: string, text: string) => readFacts(file, text));
  const generated: Record<string, string> = Object.fromEntries(workspace.generated);
  const diagnostics = [...workspace.diagnostics];

  const files = new Map<string, FileEntry>();
  const modules = new Map<string, { parent: string | null; files: string[]; project: string }>();
  const addModule = (id: string, project: Project): void => {
    let current: string | null = id;
    while (current !== null && !modules.has(current)) {
      const parent = parentOf(current, project.dir);
      modules.set(current, { parent, files: [], project: project.config });
      current = parent;
    }
  };

  for (const project of workspace.projects) {
    for (const diagnostic of project.diagnostics) diagnostics.push(`${project.config}: ${diagnostic}`);
    for (const file of project.files) {
      const facts = readFileFacts(file, readText(workspace.root, file));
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

  using session = backend.openWorkspace(workspace.root, workspace.packages);
  for (const project of workspace.projects) {
    const owned = project.files.filter((file) => files.has(file));
    if (owned.length === 0) continue;
    for (const platform of project.platforms) {
      const visible = owned.filter((file) => visibleOn(file, platform));
      if (visible.length === 0) continue;
      using semantic = session.openProject(project, platform, visible);
      for (const file of owned) {
        if (!visibleOn(file, platform)) continue;
        const entry = files.get(file);
        if (!entry) continue;
        const { facts, module } = entry;

        // Only a name some item has, or a name an import binds, can lead to an item: the rest are locals and globals.
        const bound = new Set(facts.imports.flatMap((fact) => fact.bindings));
        const candidates = facts.references.filter((reference) => itemNames.has(reference.name) || bound.has(reference.name));
        const targets = semantic.resolve(
          file,
          candidates.map((reference) => reference.position),
        );
        candidates.forEach((reference, index) => {
          const target = targets[index];
          if (!target || !items.has(target)) return;
          const at = declKey(file, reference.position);
          if (at === target) return;
          if (!resolvedAt.has(at)) resolvedAt.set(at, target);
          const id = `${at}>${target}`;
          const existing = references.get(id);
          if (existing) {
            if (!existing.platforms.includes(platform)) existing.platforms.push(platform);
            return;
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
        });

        // A value import whose names are only used as types is erased: a type edge. Decorator metadata
        // keeps constructor parameter types at runtime, so it erases nothing.
        const valueUses = new Set([
          ...facts.references.filter((reference) => reference.access !== 'type').map((reference) => reference.name),
          ...facts.localExports,
        ]);
        const typeOnly = (fact: (typeof facts.imports)[number]): boolean =>
          !project.options.emitDecoratorMetadata &&
          !fact.reexport &&
          fact.names.length > 0 &&
          fact.names.every((name) => !valueUses.has(name));
        const resolved = semantic.resolveImports(file, facts.imports);
        facts.imports.forEach((fact, index) => {
          const target = resolved[index];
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

  return {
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
}
