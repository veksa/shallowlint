/**
 * The command line. Phase one has one command, `model`, which prints what
 * shallowlint sees in a repository: projects, modules and how many items,
 * references and imports each holds.
 */
import path from 'node:path';
import { parseArgs } from 'node:util';

import { discover } from '../discover/projects.js';
import { loadModel } from '../model/cache.js';
import type { Model } from '../model/types.js';
import { stradaBackend } from '../semantic/strada/index.js';
import { version } from '../version.js';

const HELP = `shallowlint ${version}

Usage:
  shallowlint model [path] [--json] [--no-cache]   print the model of the repository at path

Options:
  --json        print the whole model as JSON
  --no-cache    build the model afresh and do not store it
  -h, --help    show this help
  -v, --version show the version
`;

export interface Io {
  readonly out: (text: string) => void;
  readonly err: (text: string) => void;
}

function describeModel(model: Model, seconds: number, fromCache: boolean): string {
  const lines: string[] = [];
  const source = fromCache ? 'from cache' : `${model.backend}`;
  lines.push(`shallowlint ${model.version} · ${source} · ${seconds.toFixed(2)}s`);
  const counts = new Map<string, { items: number; references: number; imports: number }>();
  for (const module of model.modules) counts.set(module.id, { items: 0, references: 0, imports: 0 });
  for (const item of model.items) {
    const count = counts.get(item.module);
    if (count) count.items++;
  }
  for (const reference of model.references) {
    const count = counts.get(reference.module);
    if (count) count.references++;
  }
  for (const edge of model.imports) {
    const count = counts.get(edge.from);
    if (count) count.imports++;
  }
  for (const project of model.projects) {
    const traits = [...project.presets, ...project.platforms.filter((platform) => platform !== null)];
    lines.push('');
    lines.push(`${project.config}${project.package ? `  ${project.package}` : ''}${traits.length ? `  (${traits.join(', ')})` : ''}`);
    const modules = model.modules.filter((module) => module.project === project.config);
    const roots = modules.filter((module) => module.parent === null);
    const byParent = new Map<string, typeof modules>();
    for (const module of modules) {
      if (module.parent === null) continue;
      const siblings = byParent.get(module.parent) ?? [];
      siblings.push(module);
      byParent.set(module.parent, siblings);
    }
    const print = (id: string, depth: number): void => {
      const count = counts.get(id);
      const name = depth === 0 ? id || '.' : path.posix.basename(id);
      const detail = count && (count.items || count.references || count.imports)
        ? `  ${count.items} items · ${count.references} refs · ${count.imports} imports`
        : '';
      lines.push(`${'  '.repeat(depth + 1)}${name}${detail}`);
      for (const childModule of byParent.get(id) ?? []) print(childModule.id, depth + 1);
    };
    for (const root of roots) print(root.id, 0);
  }
  lines.push('');
  lines.push(
    `${model.projects.length} projects · ${model.modules.length} modules · ${model.items.length} items · ` +
      `${model.references.length} references · ${model.imports.length} imports`,
  );
  const generated = Object.keys(model.generated).length;
  if (generated > 0) lines.push(`${generated} generated files skipped`);
  if (model.unresolvedImports.length > 0) {
    lines.push(`${model.unresolvedImports.length} imports not resolved:`);
    for (const where of model.unresolvedImports.slice(0, 10)) lines.push(`  ${where}`);
    if (model.unresolvedImports.length > 10) lines.push(`  … and ${model.unresolvedImports.length - 10} more (--json lists all)`);
  }
  for (const diagnostic of model.diagnostics) lines.push(`warning: ${diagnostic}`);
  return `${lines.join('\n')}\n`;
}

export function main(argv: readonly string[], io: Io): number {
  let parsed;
  try {
    parsed = parseArgs({
      args: [...argv],
      allowPositionals: true,
      options: {
        json: { type: 'boolean' },
        'no-cache': { type: 'boolean' },
        help: { type: 'boolean', short: 'h' },
        version: { type: 'boolean', short: 'v' },
      },
    });
  } catch (error) {
    io.err(`${(error as Error).message}\n\n${HELP}`);
    return 2;
  }
  const { values, positionals } = parsed;
  if (values.version) {
    io.out(`${version}\n`);
    return 0;
  }
  const [command, target, ...rest] = positionals;
  if (values.help || command === undefined) {
    io.out(HELP);
    return values.help ? 0 : 2;
  }
  if (command !== 'model' || rest.length > 0) {
    io.err(`unknown command: ${positionals.join(' ')}\n\n${HELP}`);
    return 2;
  }
  const started = performance.now();
  const workspace = discover(path.resolve(target ?? '.'));
  if (workspace.projects.length === 0) {
    io.err(`no TypeScript projects found under ${workspace.root}\n`);
    for (const diagnostic of workspace.diagnostics) io.err(`warning: ${diagnostic}\n`);
    return 2;
  }
  const { model, fromCache } = loadModel(workspace, stradaBackend, { cache: !values['no-cache'] });
  if (values.json) io.out(`${JSON.stringify(model, null, 2)}\n`);
  else io.out(describeModel(model, (performance.now() - started) / 1000, fromCache));
  return 0;
}
