/**
 * The command line: `check` (the default) runs the rules and exits 1 on an
 * error the baseline does not cover; `model` prints what shallowlint sees in a
 * repository — projects, modules and how many items, references and imports
 * each holds.
 */
import { existsSync, realpathSync } from 'node:fs';
import path from 'node:path';
import { parseArgs } from 'node:util';

import { gateHash, startSession, stopSession, type HookInput } from '../agents/gate.js';
import { AGENTS_BLOCK, explain } from '../agents/guide.js';
import { initClaude } from '../agents/init.js';
import { ConfigError, globMatcher, loadConfig, type Config } from '../config/config.js';
import { discover, type DiscoverOptions, type Workspace } from '../discover/projects.js';
import { loadModel } from '../model/cache.js';
import type { Model } from '../model/types.js';
import { BASELINE_FILE, ratchet, RatchetError, type Ratchet } from '../ratchet/index.js';
import { formatGithub } from '../report/github.js';
import { formatSarif } from '../report/sarif.js';
import { formatComparison } from '../report/text.js';
import type { Finding } from '../rules/finding.js';
import { RULES, runRules } from '../rules/index.js';
import { stradaBackend } from '../semantic/strada/index.js';
import { version } from '../version.js';

const HELP = `shallowlint ${version}

Usage:
  shallowlint [check] [path] [options]     check the repository at path
  shallowlint model [path] [--json]        print the model of the repository at path
  shallowlint explain <rule>               print the docs of a rule
  shallowlint agents-md                    print the block for AGENTS.md or CLAUDE.md
  shallowlint init --claude [path]         add the gate's hooks to .claude/settings.json
  shallowlint hook session-start|stop      the gate itself, run by Claude Code hooks (JSON on stdin)

A check fails on an error that is not in the baseline (${BASELINE_FILE} at the repository root, used when it
exists) or is worse than recorded there.

Exit codes: 0 clean, warnings only or nothing new; 1 new or worse errors; 2 usage, config or git error.

Options:
  --format <f>        text (default), json, sarif or github (workflow annotations)
  --json              the same as --format json; with model, the whole model as JSON
  --all               text: list the findings the baseline covers too
  --baseline <file>   read and write the baseline here
  --update-baseline   record the current findings as the baseline and exit 0
  --shrink            drop stale keys and lower improved metrics in the baseline, never add any; then check
  --base <rev>        compare with the findings of a git revision instead of the baseline file
  --no-cache          build the model afresh and do not store it
  --claude            init: write Claude Code hooks
  -h, --help          show this help
  -v, --version       show the version
`;

export interface Io {
  readonly out: (text: string) => void;
  readonly err: (text: string) => void;
  /** Standard input, read once: what Claude Code passes to a hook. */
  readonly input?: () => string;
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
        format: { type: 'string' },
        all: { type: 'boolean' },
        baseline: { type: 'string' },
        'update-baseline': { type: 'boolean' },
        shrink: { type: 'boolean' },
        base: { type: 'string' },
        'no-cache': { type: 'boolean' },
        claude: { type: 'boolean' },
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
  if (values.help) {
    io.out(HELP);
    return 0;
  }
  const explicit = COMMANDS.has(positionals[0] ?? '');
  const command = explicit ? positionals[0] : 'check';
  if (command === 'agents-md') {
    io.out(AGENTS_BLOCK);
    return 0;
  }
  if (command === 'explain') {
    const docs = explain(positionals[1] ?? '');
    if (docs === null || positionals.length > 2) {
      io.err(`explain one rule: ${RULES.join(', ')}\n`);
      return 2;
    }
    io.out(docs);
    return 0;
  }
  if (command === 'hook') return hook(positionals[1], positionals[2], io);
  const [target, ...rest] = explicit ? positionals.slice(1) : positionals;
  if (rest.length > 0) {
    io.err(`unexpected arguments: ${rest.join(' ')}\n\n${HELP}`);
    return 2;
  }
  const started = performance.now();
  const root = path.resolve(target ?? '.');
  if (!existsSync(root)) {
    io.err(`no such folder or command: ${target}\n\n${HELP}`);
    return 2;
  }
  let config;
  try {
    config = loadConfig(root).config;
  } catch (error) {
    if (!(error instanceof ConfigError)) throw error;
    io.err(`config error: ${error.message}\n`);
    return 2;
  }
  if (command === 'init') {
    if (!values.claude) {
      io.err('init needs a target: --claude\n');
      return 2;
    }
    const added = initClaude(root);
    io.out(
      added.length > 0
        ? `shallowlint: added ${added.join(' and ')} hooks to .claude/settings.json\n`
        : 'shallowlint: the hooks are already in .claude/settings.json\n',
    );
    return 0;
  }
  if (command === 'model') {
    const workspace = discoverOrFail(root, config, io);
    if (!workspace) return 2;
    const { model, fromCache } = loadModel(workspace, stradaBackend, { cache: !values['no-cache'] });
    if (values.json) io.out(`${JSON.stringify(model, null, 2)}\n`);
    else io.out(describeModel(model, (performance.now() - started) / 1000, fromCache));
    return 0;
  }

  const format = values.format ?? (values.json ? 'json' : 'text');
  if (!FORMATS.has(format)) {
    io.err(`unknown format: ${format} (text, json, sarif or github)\n`);
    return 2;
  }
  if (values['update-baseline'] && values.shrink) {
    io.err('--update-baseline and --shrink do not go together: the first records everything, the second only removes\n');
    return 2;
  }

  const result = checkFolder(root, config, io, {
    cache: !values['no-cache'],
    file: values.baseline,
    base: values.base,
    action: values['update-baseline'] ? 'update' : values.shrink ? 'shrink' : 'check',
  });
  if (typeof result === 'number') return result;
  const { comparison, baselined } = result;
  if (result.notice) io.err(`shallowlint: ${result.notice}\n`);
  if (format === 'json') {
    io.out(`${JSON.stringify({ version, baseline: result.against, findings: comparison.findings, stale: comparison.stale }, null, 2)}\n`);
  } else if (format === 'sarif') {
    io.out(formatSarif(comparison, baselined));
  } else if (format === 'github') {
    io.out(formatGithub(comparison, baselined));
  } else {
    io.out(formatComparison(comparison, baselined, values.all === true));
  }
  return result.failed ? 1 : 0;
}

const FORMATS = new Set(['text', 'json', 'sarif', 'github']);
const COMMANDS = new Set(['check', 'model', 'explain', 'agents-md', 'init', 'hook']);

/**
 * `hook session-start|stop [path]`: the agent gate. A hook never fails the session: problems go to stderr and the
 * exit code is 0; a block is Claude Code's JSON on stdout.
 */
function hook(event: string | undefined, target: string | undefined, io: Io): number {
  if (event !== 'session-start' && event !== 'stop') {
    io.err('hook needs an event: session-start or stop\n');
    return 2;
  }
  let input: HookInput = {};
  try {
    const text = io.input?.() ?? '';
    if (text.trim()) input = JSON.parse(text) as HookInput;
  } catch {
    // Not JSON: run with the defaults.
  }
  const root = path.resolve(target ?? input.cwd ?? '.');
  if (!existsSync(root)) return 0;
  let config: Config;
  try {
    config = loadConfig(root).config;
  } catch (error) {
    if (!(error instanceof ConfigError)) throw error;
    io.err(`shallowlint: config error: ${error.message}\n`);
    return 0;
  }
  const gate = gateHash(config, path.join(realpathSync(root), BASELINE_FILE));
  if (event === 'session-start') {
    startSession(root, input, gate);
    return 0;
  }
  const quiet: Io = { out: () => undefined, err: (text) => io.err(text) };
  const output = stopSession(root, input, gate, (start) =>
    checkFolder(root, config, quiet, { cache: true, base: start, action: 'check' }),
  );
  if (output !== null) io.out(`${JSON.stringify(output)}\n`);
  return 0;
}

export interface CheckOptions {
  readonly cache: boolean;
  readonly file?: string | undefined;
  readonly base?: string | undefined;
  readonly action: 'check' | 'update' | 'shrink';
}

/** Runs the rules on `root` and compares them with the baseline or a revision; an exit code when it cannot. */
export function checkFolder(root: string, config: Config, io: Io, options: CheckOptions): Ratchet | number {
  const workspace = discoverOrFail(root, config, io);
  if (!workspace) return 2;
  const analyse = (cache: boolean, folder: string): Finding[] => {
    const found = folder === root ? workspace : discover(folder, discoverOptions(config));
    if (found.projects.length === 0) return [];
    return runRules(loadModel(found, stradaBackend, { cache }).model, config);
  };
  const findings = analyse(options.cache, root);
  try {
    return ratchet(findings, {
      root,
      workspaceRoot: workspace.root,
      file: options.file,
      base: options.base,
      action: options.action,
      settings: config,
      analyseAt: (folder) => analyse(false, folder),
    });
  } catch (error) {
    if (!(error instanceof RatchetError)) throw error;
    io.err(`${error.message}\n`);
    return 2;
  }
}

function discoverOptions(config: Config): DiscoverOptions {
  return { exclude: globMatcher(config.exclude), generated: globMatcher(config.generated) };
}

function discoverOrFail(root: string, config: Config, io: Io): Workspace | null {
  const workspace = discover(root, discoverOptions(config));
  if (workspace.projects.length > 0) return workspace;
  io.err(`no TypeScript projects found under ${workspace.root}\n`);
  for (const diagnostic of workspace.diagnostics) io.err(`warning: ${diagnostic}\n`);
  return null;
}
