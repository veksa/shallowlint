/** One check of a folder: discovery, the model, the rules and the ratchet. The CLI, the hooks and MCP share it. */
import { globMatcher, type Config } from '../config/config.js';
import { discover, type DiscoverOptions, type Workspace } from '../discover/projects.js';
import { loadModel } from '../model/cache.js';
import { ratchet, RatchetError, type Ratchet } from '../ratchet/index.js';
import type { Finding } from '../rules/finding.js';
import { runRules } from '../rules/index.js';
import { stradaBackend } from '../semantic/strada/index.js';

export interface Io {
  readonly out: (text: string) => void;
  readonly err: (text: string) => void;
  /** Standard input, read once: what Claude Code passes to a hook. */
  readonly input?: () => string;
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

export function discoverOptions(config: Config): DiscoverOptions {
  return { exclude: globMatcher(config.exclude), generated: globMatcher(config.generated) };
}

export function discoverOrFail(root: string, config: Config, io: Io): Workspace | null {
  const workspace = discover(root, discoverOptions(config));
  if (workspace.projects.length > 0) return workspace;
  io.err(`no TypeScript projects found under ${workspace.root}\n`);
  for (const diagnostic of workspace.diagnostics) io.err(`warning: ${diagnostic}\n`);
  return null;
}
