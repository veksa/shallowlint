/**
 * The semantic layer's boundary. A backend answers "what does this name
 * mean" for positions the syntax layer collected; no compiler object ever
 * crosses it, so a backend on another compiler (the TypeScript 7 API) can
 * replace the current one without touching the model or the rules.
 */
import type { Platform, Project } from '../discover/projects.js';

/** A declaration: the file relative to the repository root and the start of its name, `src/queue.ts:120`. */
export type DeclKey = `${string}:${number}`;

export function declKey(file: string, position: number): DeclKey {
  return `${file}:${position}`;
}

export function splitDeclKey(key: DeclKey): { file: string; position: number } {
  const colon = key.lastIndexOf(':');
  return { file: key.slice(0, colon), position: Number(key.slice(colon + 1)) };
}

/**
 * Where an import specifier leads: a source file in the repository, a
 * package outside it, a file that is not source (a declaration file such as
 * a committed generated client, or an asset: `.svg`, `.css`), or nowhere.
 */
export type ModuleTarget =
  | { readonly kind: 'file'; readonly file: string }
  | { readonly kind: 'package'; readonly name: string }
  | { readonly kind: 'declaration' | 'asset' }
  | { readonly kind: 'unresolved' };

export interface SemanticProject extends Disposable {
  /**
   * The declaration each position in `file` names, after following import
   * and export aliases to the original. `null` for names declared outside the
   * repository (packages, the standard library) or not resolved at all.
   */
  resolve(file: string, positions: readonly number[]): readonly (DeclKey | null)[];
  /**
   * Where each import specifier written in `file` leads on this project's
   * platform. `position` is the start of the specifier's string literal.
   */
  resolveImports(file: string, imports: readonly { specifier: string; position: number }[]): readonly ModuleTarget[];
  /**
   * The repository files whose text can change what `file` means on this platform: every module it names — imports,
   * `import('…')` types, requires, augmentations — and `/// <reference path>` files, sorted. What they in turn depend on
   * is theirs to tell.
   */
  dependencies(file: string): readonly string[];
}

/** A line that makes a file a module: an import or export statement, not `import(…)`. */
const MODULE_SYNTAX = /^[ \t]*(?:import[ \t]*[\w{*"']|export\b)/m;
const AUGMENTATION = /\bdeclare\s+(?:global|module)\b/;
const DECLARATION_FILE = /\.d\.[cm]?ts$|\.d\.[^/]+\.ts$/;

/**
 * Whether a file can declare names every program sees: a declaration file, a script (no import or export), a
 * `declare global` or `declare module` augmentation. Erring towards yes only costs speed.
 */
export function declaresGlobals(file: string, text: string | undefined): boolean {
  return DECLARATION_FILE.test(file) || text === undefined || !MODULE_SYNTAX.test(text) || AUGMENTATION.test(text);
}

/** One model build: what the programs of a repository can share — parsed declaration files, `lib.*.d.ts`. */
export interface SemanticWorkspace extends Disposable {
  /**
   * What the workspace learned that a later one over the same files can start from — module resolutions — as plain
   * data. Valid while the files, their configs and packages are the same.
   */
  memo(): unknown;
  /**
   * `files`: the files, relative to the root, that will be asked about. The program may leave out the rest of the
   * project — what they import is still read, and so is everything that declares global names.
   */
  openProject(project: Project, platform: Platform, files?: readonly string[]): SemanticProject;
}

export interface SemanticBackend {
  readonly name: string;
  /**
   * `packages`: the repository's own packages, name → folder relative to `root`. `globals`: the files, relative to
   * `root`, that may declare global names ({@link declaresGlobals}); without it the backend reads every program file to
   * find them. `memo`: an earlier workspace's {@link SemanticWorkspace.memo}. `texts`: file texts already read, by path
   * relative to `root`, so the compiler does not read them again; the backend takes each out of the map as it reads it.
   */
  openWorkspace(
    root: string,
    packages: ReadonlyMap<string, string>,
    options?: { readonly globals?: ReadonlySet<string>; readonly memo?: unknown; readonly texts?: Map<string, string> },
  ): SemanticWorkspace;
}
