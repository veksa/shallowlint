/**
 * `--base <rev>`: the findings of a git revision, to compare against without a
 * committed baseline — "did this change make it worse?". The revision is
 * checked out into a temporary worktree under `.git/shallowlint/`, with the
 * current checkout's `node_modules` linked in so packages resolve, and removed
 * after the run. Its findings are cached by commit, config and version.
 */
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, lstatSync, mkdirSync, readdirSync, readFileSync, realpathSync, rmSync, symlinkSync, unlinkSync, writeFileSync } from 'node:fs';
import path from 'node:path';

import type { Finding } from '../rules/finding.js';
import { RatchetError } from './baseline.js';
import { version } from '../version.js';

/** How deep to look for `node_modules` folders of workspace packages. */
const MAX_DEPTH = 4;

function git(cwd: string, ...args: string[]): string {
  try {
    return execFileSync('git', args, { cwd, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim();
  } catch (error) {
    const stderr = String((error as { stderr?: unknown }).stderr ?? '').trim();
    throw new RatchetError(`git ${args.join(' ')}: ${stderr || (error as Error).message}`);
  }
}

/**
 * Runs `analyse` on the same folder as `root` at revision `rev`. `settings` is everything else the findings depend
 * on (the config), for the cache key.
 */
export function findingsAt(
  root: string,
  rev: string,
  settings: unknown,
  analyse: (folder: string) => readonly Finding[],
): readonly Finding[] {
  const top = git(root, 'rev-parse', '--show-toplevel');
  // git prints real paths: `/tmp` is `/private/tmp` on macOS.
  const prefix = path.relative(top, realpathSync(root));
  let sha: string;
  try {
    sha = git(root, 'rev-parse', '--verify', '--quiet', `${rev}^{commit}`);
  } catch {
    throw new RatchetError(`no such revision: ${rev}`);
  }
  const store = path.join(path.resolve(root, git(root, 'rev-parse', '--git-common-dir')), 'shallowlint');
  mkdirSync(store, { recursive: true });

  const id = createHash('sha256').update(JSON.stringify([version, prefix, settings])).digest('hex').slice(0, 16);
  const cached = path.join(store, `${sha}-${id}.json`);
  if (existsSync(cached)) {
    try {
      return JSON.parse(readFileSync(cached, 'utf8')) as Finding[];
    } catch {
      // A torn write: run again.
    }
  }

  const tree = path.join(store, `tree-${sha.slice(0, 12)}-${process.pid}`);
  git(top, 'worktree', 'add', '--detach', '--quiet', tree, sha);
  const links: string[] = [];
  try {
    linkDependencies(top, tree, 0, links);
    const findings = analyse(path.join(tree, prefix));
    writeFileSync(cached, JSON.stringify(findings));
    return findings;
  } finally {
    for (const link of links) unlinkSync(link);
    try {
      git(top, 'worktree', 'remove', tree);
    } catch {
      // Build output of the run left untracked files: it is our own worktree.
      git(top, 'worktree', 'remove', '--force', tree);
    }
    if (existsSync(tree)) rmSync(tree, { recursive: true, force: true });
  }
}

/** Links every `node_modules` of the checkout into the same place in the worktree. */
function linkDependencies(from: string, to: string, depth: number, links: string[]): void {
  if (!existsSync(to)) return;
  let entries;
  try {
    entries = readdirSync(from, { withFileTypes: true });
  } catch {
    return;
  }
  for (const entry of entries) {
    if (!entry.isDirectory() || (entry.name.startsWith('.') && entry.name !== '.')) continue;
    const source = path.join(from, entry.name);
    const target = path.join(to, entry.name);
    if (entry.name === 'node_modules') {
      if (!existsSync(target) && !isLink(target)) {
        symlinkSync(source, target, 'dir');
        links.push(target);
      }
    } else if (depth < MAX_DEPTH) {
      linkDependencies(source, target, depth + 1, links);
    }
  }
}

function isLink(file: string): boolean {
  try {
    return lstatSync(file).isSymbolicLink();
  } catch {
    return false;
  }
}
