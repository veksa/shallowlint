/**
 * The semantic backend on the TypeScript 6 compiler API ("Strada"). One
 * program per project and platform; positions are looked up in a per-file
 * table of identifiers and string literals, then resolved by the checker.
 */
import { realpathSync } from 'node:fs';
import path from 'node:path';

import ts from '@typescript/typescript6';

import type { Platform, Project } from '../../discover/projects.js';
import { declKey, type DeclKey, type ModuleTarget, type SemanticBackend, type SemanticProject } from '../backend.js';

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
  private readonly program: ts.Program;
  private readonly checker: ts.TypeChecker;
  private readonly tables = new Map<string, Map<number, ts.Node>>();
  private readonly realpaths = new Map<string, string | null>();

  constructor(
    project: Project,
    private readonly root: string,
    platform: Platform,
  ) {
    const options = platformOptions(project.options, platform);
    const host = ts.createCompilerHost(options, true) as ts.CompilerHost & {
      useSourceOfProjectReferenceRedirect(): boolean;
    };
    // Referenced projects are read from their sources, not from build output that may not exist.
    host.useSourceOfProjectReferenceRedirect = () => true;
    this.program = ts.createProgram({
      rootNames: project.programFiles,
      options,
      host,
      projectReferences: project.projectReferences,
    });
    this.checker = this.program.getTypeChecker();
  }

  [Symbol.dispose](): void {
    this.tables.clear();
    this.realpaths.clear();
  }

  private sourceFile(file: string): ts.SourceFile | undefined {
    return this.program.getSourceFile(path.join(this.root, file));
  }

  private table(file: string): Map<number, ts.Node> | null {
    const cached = this.tables.get(file);
    if (cached) return cached;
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
    this.tables.set(file, table);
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
      const relative = path.relative(this.root, real).split(path.sep).join('/');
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
        const result = ts.resolveModuleName(
          specifier,
          sourceFile.fileName,
          this.program.getCompilerOptions(),
          ts.sys,
          undefined,
          undefined,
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

export const stradaBackend: SemanticBackend = {
  name: `typescript ${ts.version}`,
  openProject: (project, root, platform) => new StradaProject(project, root, platform),
};
