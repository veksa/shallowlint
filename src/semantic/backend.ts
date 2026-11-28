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
}

/** One model build: what the programs of a repository can share — parsed declaration files, `lib.*.d.ts`. */
export interface SemanticWorkspace extends Disposable {
  /**
   * `files`: the files, relative to the root, that will be asked about. The program may leave out the rest of the
   * project — what they import is still read, and so is everything that declares global names.
   */
  openProject(project: Project, platform: Platform, files?: readonly string[]): SemanticProject;
}

export interface SemanticBackend {
  readonly name: string;
  /** `packages`: the repository's own packages, name → folder relative to `root`. */
  openWorkspace(root: string, packages: ReadonlyMap<string, string>): SemanticWorkspace;
}
