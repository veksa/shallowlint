/**
 * The semantic backend on the TypeScript 6 compiler API ("Strada"). One
 * program per project and platform; positions are looked up in a per-file
 * table of identifiers and string literals, then resolved by the checker.
 */
import { realpathSync } from 'node:fs';
import path from 'node:path';

import ts from '@typescript/typescript6';

import { relativeTo, type Platform, type Project } from '../../discover/projects.js';
import {
  declaresGlobals,
  declKey,
  type DeclKey,
  type ModuleTarget,
  type SemanticBackend,
  type SemanticProject,
  type SemanticWorkspace,
} from '../backend.js';

/** Metro and the React Native TypeScript config resolve `.ios.ts`, then `.native.ts`, then `.ts`; the web build `.web.ts`, then `.ts`. */
function platformOptions(options: ts.CompilerOptions, platform: Platform): ts.CompilerOptions {
  const result: ts.CompilerOptions = { ...options, noEmit: true, skipLibCheck: true };
  delete result.incremental;
  delete result.tsBuildInfoFile;
  delete result.composite;
  if (platform) {
    result.moduleSuffixes = platform === 'web' ? ['.web', ''] : [`.${platform}`, '.native', ''];
    result.customConditions = [...new Set([...(options.customConditions ?? []), 'react-native'])];
  }
  return result;
}

const DECLARATION = /\.d\.[cm]?ts$|\.d\.[^/]+\.ts$/;
/** A specifier that ends in an extension the compiler does not load: `./logo.svg`, `./styles.css`. */
const ASSET = /\.(?!(?:[cm]?[jt]sx?|json)$)[a-z0-9]+$/i;

function packageName(specifier: string): string | null {
  if (specifier.startsWith('.') || specifier.startsWith('/') || specifier.startsWith('#')) return null;
  const [first, second] = specifier.split('/');
  if (!first) return null;
  return first.startsWith('@') && second ? `${first}/${second}` : first;
}

class StradaProject implements SemanticProject {
  private program: ts.Program;
  private checker: ts.TypeChecker;
  /**
   * The identifiers of the file asked about last, by position. Only one is kept: a build asks about a file's names and
   * its imports one after the other, and a table for every file of a large program costs hundreds of megabytes.
   */
  private lastTable: { readonly file: string; readonly table: Map<number, ts.Node> } | null = null;
  private readonly realpaths: Map<string, string | null>;
  /** The program wraps the host's `fileExists` to see referenced projects' outputs as their sources: resolve through it. */
  private host: ts.CompilerHost;

  constructor(
    project: Project,
    private readonly root: string,
    platform: Platform,
    sourceFiles: Map<string, ts.SourceFile>,
    files: FileCache,
    private readonly packages: ReadonlyMap<string, string>,
    rootNames: readonly string[],
    resolutions: Map<string, StoredResolution | null>,
  ) {
    const options = platformOptions(project.options, platform);
    const host = ts.createCompilerHost(options, true) as ts.CompilerHost & {
      useSourceOfProjectReferenceRedirect(): boolean;
    };
    // Doc comments are parsed only where they carry types (JavaScript files): the rest is never asked about.
    host.jsDocParsingMode = ts.JSDocParsingMode.ParseForTypeInfo;
    shareSourceFiles(host, options, sourceFiles);
    files.attach(host);
    this.realpaths = files.repositoryFiles;
    this.host = host;
    const cache = ts.createModuleResolutionCache(root, (fileName) => (host.useCaseSensitiveFileNames() ? fileName : fileName.toLowerCase()), options);
    host.resolveModuleNameLiterals = (literals, containingFile, redirectedReference, compilerOptions, containingSourceFile) =>
      literals.map((literal) => {
        const mode = ts.getModeForUsageLocation(containingSourceFile, literal, compilerOptions);
        const id = `${containingFile}\0${literal.text}\0${mode ?? ''}\0${redirectedReference?.sourceFile.fileName ?? ''}`;
        const known = resolutions.get(id);
        if (known !== undefined) return { resolvedModule: known ?? undefined } as ts.ResolvedModuleWithFailedLookupLocations;
        const result = forgetLookups(this.resolveModule(literal.text, containingFile, compilerOptions, mode, cache, redirectedReference));
        resolutions.set(id, result.resolvedModule ? storedResolution(result.resolvedModule) : null);
        return result;
      });
    // Referenced projects are read from their sources, not from build output that may not exist.
    host.useSourceOfProjectReferenceRedirect = () => true;
    this.program = ts.createProgram({
      rootNames,
      options,
      host,
      projectReferences: project.projectReferences,
    });
    this.checker = this.program.getTypeChecker();
  }

  /**
   * Node's resolution, then the repository's own packages: an import of a workspace package that `node_modules` does
   * not link resolves as a path into the package's folder, by its `package.json`.
   */
  private resolveModule(
    specifier: string,
    containingFile: string,
    options: ts.CompilerOptions,
    mode: ts.ResolutionMode,
    cache?: ts.ModuleResolutionCache,
    redirectedReference?: ts.ResolvedProjectReference,
  ): ts.ResolvedModuleWithFailedLookupLocations {
    const found = ts.resolveModuleName(specifier, containingFile, options, this.host, cache, redirectedReference, mode);
    if (found.resolvedModule) return found;
    const name = packageName(specifier);
    const dir = name === null ? undefined : this.packages.get(name);
    if (name === null || dir === undefined) return found;
    const local = path.join(this.root, dir, specifier.slice(name.length));
    const viaFolder = ts.resolveModuleName(local, containingFile, options, this.host, undefined, redirectedReference, mode);
    return viaFolder.resolvedModule ? viaFolder : found;
  }

  [Symbol.dispose](): void {
    this.lastTable = null;
    // Let go of the compiler at once: the caller's frame can keep a disposed project reachable until it returns,
    // and with it every syntax tree and type of the program — gigabytes through the model and the rules.
    this.program = undefined as never;
    this.checker = undefined as never;
    this.host = undefined as never;
  }

  private sourceFile(file: string): ts.SourceFile | undefined {
    return this.program.getSourceFile(path.join(this.root, file));
  }

  private table(file: string): Map<number, ts.Node> | null {
    if (this.lastTable?.file === file) return this.lastTable.table;
    const sourceFile = this.sourceFile(file);
    if (!sourceFile) return null;
    const table = new Map<number, ts.Node>();
    const visit = (node: ts.Node): void => {
      if (ts.isIdentifier(node) || ts.isPrivateIdentifier(node) || ts.isStringLiteralLike(node)) {
        table.set(node.getStart(sourceFile), node);
      }
      ts.forEachChild(node, visit);
    };
    visit(sourceFile);
    this.lastTable = { file, table };
    return table;
  }

  /** The file relative to the repository root, or `null` outside it or in `node_modules`. */
  private repositoryFile(fileName: string): string | null {
    let known = this.realpaths.get(fileName);
    if (known === undefined) {
      let real: string;
      try {
        real = realpathSync(fileName);
      } catch {
        real = fileName;
      }
      const relative = relativeTo(this.root, real);
      known =
        relative === '' || relative.startsWith('../') || path.isAbsolute(relative) || relative.split('/').includes('node_modules')
          ? null
          : relative;
      this.realpaths.set(fileName, known);
    }
    return known;
  }

  private symbolAt(node: ts.Node): ts.Symbol | undefined {
    const parent = node.parent;
    if (ts.isShorthandPropertyAssignment(parent) && parent.name === node) {
      return this.checker.getShorthandAssignmentValueSymbol(parent);
    }
    if (ts.isBindingElement(parent) && ts.isObjectBindingPattern(parent.parent)) {
      const key = parent.propertyName ?? (parent.name === node ? parent.name : undefined);
      if (key === node && (ts.isIdentifier(node) || ts.isPrivateIdentifier(node))) {
        const type = this.checker.getTypeAtLocation(parent.parent);
        return this.checker.getPropertyOfType(type, node.text) ?? this.checker.getSymbolAtLocation(node);
      }
    }
    return this.checker.getSymbolAtLocation(node);
  }

  private keyOf(symbol: ts.Symbol | undefined): DeclKey | null {
    if (!symbol) return null;
    let target = symbol;
    if (target.flags & ts.SymbolFlags.Alias) {
      try {
        target = this.checker.getAliasedSymbol(target);
      } catch {
        return null;
      }
    }
    const declaration = target.valueDeclaration ?? target.declarations?.[0];
    if (!declaration) return null;
    const sourceFile = declaration.getSourceFile();
    const file = this.repositoryFile(sourceFile.fileName);
    if (file === null) return null;
    if (ts.isSourceFile(declaration)) return null;
    const name = ts.getNameOfDeclaration(declaration);
    const anchor = name && !ts.isExportAssignment(declaration) ? name : declaration;
    return declKey(file, anchor.getStart(sourceFile));
  }

  resolve(file: string, positions: readonly number[]): readonly (DeclKey | null)[] {
    const table = this.table(file);
    return positions.map((position) => {
      const node = table?.get(position);
      if (!node || ts.isStringLiteralLike(node)) return null;
      try {
        return this.keyOf(this.symbolAt(node));
      } catch {
        return null;
      }
    });
  }

  dependencies(file: string): readonly string[] {
    const sourceFile = this.sourceFile(file) as
      | (ts.SourceFile & { imports?: readonly ts.StringLiteralLike[]; moduleAugmentations?: readonly ts.Node[] })
      | undefined;
    if (!sourceFile) return [];
    const program = this.program as ts.Program & {
      getResolvedModuleFromModuleSpecifier?(
        literal: ts.StringLiteralLike,
        sourceFile: ts.SourceFile,
      ): ts.ResolvedModuleWithFailedLookupLocations | undefined;
    };
    const found = new Set<string>();
    const add = (fileName: string | undefined): void => {
      const relative = fileName === undefined ? null : this.repositoryFile(fileName);
      if (relative !== null && relative !== file) found.add(relative);
    };
    const literals = [...(sourceFile.imports ?? []), ...(sourceFile.moduleAugmentations ?? []).filter(ts.isStringLiteralLike)];
    for (const literal of literals) {
      const resolved =
        program.getResolvedModuleFromModuleSpecifier?.(literal, sourceFile) ??
        this.resolveModule(
          literal.text,
          sourceFile.fileName,
          program.getCompilerOptions(),
          program.getModeForUsageLocation(sourceFile, literal),
        );
      add(resolved.resolvedModule?.resolvedFileName);
    }
    for (const reference of sourceFile.referencedFiles) {
      const referenced = path.resolve(path.dirname(sourceFile.fileName), reference.fileName);
      add(program.getSourceFile(referenced)?.fileName ?? referenced);
    }
    return [...found].toSorted();
  }

  resolveImports(file: string, imports: readonly { specifier: string; position: number }[]): readonly ModuleTarget[] {
    const table = this.table(file);
    const sourceFile = this.sourceFile(file);
    return imports.map(({ specifier, position }): ModuleTarget => {
      const node = table?.get(position);
      let resolved: string | undefined;
      if (node && ts.isStringLiteralLike(node)) {
        const declaration = this.checker.getSymbolAtLocation(node)?.valueDeclaration;
        if (declaration && ts.isSourceFile(declaration)) resolved = declaration.fileName;
      }
      if (!resolved && sourceFile) {
        const result = this.resolveModule(
          specifier,
          sourceFile.fileName,
          this.program.getCompilerOptions(),
          node && ts.isStringLiteralLike(node) ? this.program.getModeForUsageLocation(sourceFile, node) : undefined,
        );
        resolved = result.resolvedModule?.resolvedFileName;
      }
      if (resolved) {
        const inRepository = this.repositoryFile(resolved);
        if (inRepository !== null && !DECLARATION.test(inRepository)) return { kind: 'file', file: inRepository };
        const name = packageName(specifier);
        return name ? { kind: 'package', name } : { kind: 'declaration' };
      }
      if (ASSET.test(specifier)) return { kind: 'asset' };
      const name = packageName(specifier);
      if (name) return { kind: 'package', name };
      return { kind: 'unresolved' };
    });
  }
}

/**
 * The programs of one build share their parsed and bound source files, as the language service's document registry
 * does: the same `@types`, `lib.*.d.ts` and sources are read by every project and platform. A file is shared only
 * between programs that parse it alike — the language version, the module format and the options that decide whether
 * it is a module.
 */
function shareSourceFiles(host: ts.CompilerHost, options: ts.CompilerOptions, sourceFiles: Map<string, ts.SourceFile>): void {
  const read = host.getSourceFile.bind(host);
  const parsing = `${options.jsx ?? ''}|${options.moduleDetection ?? ''}`;
  host.getSourceFile = (fileName, languageVersionOrOptions, onError, shouldCreateNewSourceFile) => {
    const settings =
      typeof languageVersionOrOptions === 'object' ? languageVersionOrOptions : { languageVersion: languageVersionOrOptions };
    const key = `${fileName}|${settings.languageVersion}|${settings.impliedNodeFormat ?? ''}|${settings.jsDocParsingMode ?? ''}|${parsing}`;
    const shared = shouldCreateNewSourceFile ? undefined : sourceFiles.get(key);
    if (shared) return shared;
    const sourceFile = read(fileName, languageVersionOrOptions, onError, shouldCreateNewSourceFile);
    if (sourceFile) sourceFiles.set(key, sourceFile);
    return sourceFile;
  };
}

/**
 * Drops the paths a resolution tried and the files it read on the way: a watcher needs them, a single build does not,
 * and over a large repository they come to hundreds of thousands of strings. The resolution cache holds the same
 * object, so it forgets them too.
 */
function forgetLookups(result: ts.ResolvedModuleWithFailedLookupLocations): ts.ResolvedModuleWithFailedLookupLocations {
  const trail = result as { failedLookupLocations?: unknown; affectingLocations?: unknown; alternateResult?: unknown };
  trail.failedLookupLocations = undefined;
  trail.affectingLocations = undefined;
  return result;
}

/** A module resolution as the program uses it, without the lookup trail: plain data, kept between runs. */
type StoredResolution = Pick<
  ts.ResolvedModuleFull,
  'resolvedFileName' | 'extension' | 'isExternalLibraryImport' | 'packageId' | 'resolvedUsingTsExtension'
> & {
  /** Internal to the compiler: the path before symlinks were followed. */
  originalPath?: string;
};

function storedResolution(resolved: ts.ResolvedModuleFull): StoredResolution {
  const stored: StoredResolution = { resolvedFileName: resolved.resolvedFileName, extension: resolved.extension };
  const originalPath = (resolved as { originalPath?: unknown }).originalPath;
  if (typeof originalPath === 'string') stored.originalPath = originalPath;
  if (resolved.isExternalLibraryImport !== undefined) stored.isExternalLibraryImport = resolved.isExternalLibraryImport;
  if (resolved.packageId !== undefined) stored.packageId = { ...resolved.packageId };
  if (resolved.resolvedUsingTsExtension !== undefined) stored.resolvedUsingTsExtension = resolved.resolvedUsingTsExtension;
  return stored;
}

/** Module resolutions by program (config and platform), then by containing file, specifier, mode and redirect. */
type Memo = Map<string, Map<string, StoredResolution | null>>;

function isMemo(value: unknown): value is Memo {
  return value instanceof Map && [...value.values()].every((entry) => entry instanceof Map);
}

/**
 * What the disk holds, asked once per run and shared by every program: module resolution asks the same `stat`s for each
 * project and platform, and the files the build has read need not be read again. Nothing writes during a run.
 */
class FileCache {
  private readonly exists = new Map<string, boolean>();
  private readonly dirs = new Map<string, boolean>();
  private readonly real = new Map<string, string>();
  /** `package.json` files, read by every program's module resolution: its package cache is per program. */
  private readonly manifests = new Map<string, string | undefined>();
  /** By file name: the file relative to the root after symlinks, or `null` outside the repository or in `node_modules`. */
  readonly repositoryFiles = new Map<string, string | null>();

  constructor(
    private readonly root: string,
    private readonly texts: Map<string, string> | undefined,
  ) {}

  attach(host: ts.CompilerHost): void {
    const fileExists = host.fileExists.bind(host);
    host.fileExists = (fileName) => {
      let known = this.exists.get(fileName);
      if (known === undefined) this.exists.set(fileName, (known = fileExists(fileName)));
      return known;
    };
    const directoryExists = host.directoryExists?.bind(host);
    if (directoryExists) {
      host.directoryExists = (dir) => {
        let known = this.dirs.get(dir);
        if (known === undefined) this.dirs.set(dir, (known = directoryExists(dir)));
        return known;
      };
    }
    const realpath = host.realpath?.bind(host);
    if (realpath) {
      host.realpath = (fileName) => {
        let known = this.real.get(fileName);
        if (known === undefined) this.real.set(fileName, (known = realpath(fileName)));
        return known;
      };
    }
    const readFile = host.readFile.bind(host);
    host.readFile = (fileName) => {
      if (this.texts) {
        const file = relativeTo(this.root, fileName);
        const text = this.texts.get(file);
        // Taken, not kept: from here the source file holds it, and a second read is rare enough to go to the disk.
        if (text !== undefined) {
          this.texts.delete(file);
          return text;
        }
      }
      if (!fileName.endsWith('/package.json')) return readFile(fileName);
      if (this.manifests.has(fileName)) return this.manifests.get(fileName);
      const text = readFile(fileName);
      this.manifests.set(fileName, text);
      return text;
    };
  }

  clear(): void {
    this.exists.clear();
    this.dirs.clear();
    this.real.clear();
    this.manifests.clear();
    this.repositoryFiles.clear();
  }
}

class StradaWorkspace implements SemanticWorkspace {
  private readonly sourceFiles = new Map<string, ts.SourceFile>();
  private readonly files: FileCache;
  /** By file name: whether a program file declares global names, so that every program must have it. */
  private readonly global = new Map<string, boolean>();
  private readonly resolutions: Memo;

  constructor(
    private readonly root: string,
    private readonly packages: ReadonlyMap<string, string>,
    private readonly globals: ReadonlySet<string> | undefined,
    memo: unknown,
    texts: Map<string, string> | undefined,
  ) {
    this.resolutions = isMemo(memo) ? memo : new Map();
    this.files = new FileCache(root, texts);
  }

  openProject(project: Project, platform: Platform, files?: readonly string[]): SemanticProject {
    const rootNames = files ? this.rootsFor(project, files) : project.programFiles;
    const id = `${project.config}|${platform ?? ''}`;
    let resolutions = this.resolutions.get(id);
    if (!resolutions) this.resolutions.set(id, (resolutions = new Map()));
    return new StradaProject(project, this.root, platform, this.sourceFiles, this.files, this.packages, rootNames, resolutions);
  }

  memo(): unknown {
    return this.resolutions;
  }

  /**
   * The asked files and every program file that declares global names: declaration files, scripts, `declare global`
   * and `declare module` augmentations. What the asked files import comes in through their imports, so a project whose
   * config takes in the whole repository builds a program of its own files' reach, not of the repository.
   */
  private rootsFor(project: Project, files: readonly string[]): string[] {
    const roots = new Set(files.map((file) => path.join(this.root, file)));
    for (const fileName of project.programFiles) {
      if (!roots.has(fileName) && this.declaresGlobals(fileName)) roots.add(fileName);
    }
    return [...roots];
  }

  private declaresGlobals(fileName: string): boolean {
    if (this.globals) return DECLARATION.test(fileName) || this.globals.has(relativeTo(this.root, fileName));
    let known = this.global.get(fileName);
    if (known === undefined) {
      // Unreadable is unknown: kept.
      known = DECLARATION.test(fileName) || declaresGlobals(fileName, ts.sys.readFile(fileName));
      this.global.set(fileName, known);
    }
    return known;
  }

  [Symbol.dispose](): void {
    this.sourceFiles.clear();
    this.global.clear();
    this.files.clear();
  }
}

export const stradaBackend: SemanticBackend = {
  name: `typescript ${ts.version}`,
  openWorkspace: (root, packages, options) => new StradaWorkspace(root, packages, options?.globals, options?.memo, options?.texts),
};
