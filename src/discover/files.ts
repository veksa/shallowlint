/**
 * The files of a repository as git sees them: tracked plus untracked but not
 * ignored. Outside a git repository, a walk that skips `node_modules` and
 * dot folders stands in.
 */
import { execFileSync } from 'node:child_process';
import { readdirSync, realpathSync } from 'node:fs';
import path from 'node:path';

const SKIPPED_FOLDERS = new Set(['node_modules', 'dist', 'build', 'coverage', 'Pods']);

function git(root: string, args: readonly string[], input?: string): string | null {
  try {
    return execFileSync('git', ['-C', root, ...args], {
      encoding: 'utf8',
      maxBuffer: 1 << 28,
      stdio: ['pipe', 'pipe', 'ignore'],
      ...(input === undefined ? {} : { input }),
    });
  } catch {
    return null;
  }
}

function walk(root: string): string[] {
  const files: string[] = [];
  const pending = [''];
  while (pending.length > 0) {
    const folder = pending.pop() ?? '';
    let entries;
    try {
      entries = readdirSync(path.join(root, folder), { withFileTypes: true });
    } catch {
      continue;
    }
    for (const entry of entries) {
      if (entry.name.startsWith('.') && entry.name !== '.gitattributes') continue;
      const relative = folder ? `${folder}/${entry.name}` : entry.name;
      if (entry.isDirectory()) {
        if (!SKIPPED_FOLDERS.has(entry.name)) pending.push(relative);
      } else if (entry.isFile()) {
        files.push(relative);
      }
    }
  }
  return files.toSorted();
}

export interface RepositoryFiles {
  /** Absolute path of the folder the paths are relative to. */
  readonly root: string;
  /** Paths relative to `root`, with `/` separators, sorted. */
  readonly files: readonly string[];
  /** The repository is under git: `.gitattributes` can be asked. */
  readonly git: boolean;
}

export function listFiles(root: string): RepositoryFiles {
  const absolute = realpathSync(path.resolve(root));
  const output = git(absolute, ['ls-files', '--cached', '--others', '--exclude-standard', '-z', '--', '.']);
  if (output === null) return { root: absolute, files: walk(absolute), git: false };
  const files = [...new Set(output.split('\0').filter(Boolean))]
    .filter((file) => !file.split('/').includes('node_modules'))
    .toSorted();
  return { root: absolute, files, git: true };
}

/** Files `.gitattributes` marks `linguist-generated`. */
export function markedGenerated(repository: RepositoryFiles, files: readonly string[]): Set<string> {
  const marked = new Set<string>();
  if (!repository.git || files.length === 0) return marked;
  const output = git(repository.root, ['check-attr', '-z', '--stdin', 'linguist-generated'], `${files.join('\0')}\0`);
  if (output === null) return marked;
  const fields = output.split('\0');
  for (let index = 0; index + 2 < fields.length; index += 3) {
    const value = fields[index + 2];
    if (value === 'set' || value === 'true') marked.add(fields[index] ?? '');
  }
  return marked;
}
