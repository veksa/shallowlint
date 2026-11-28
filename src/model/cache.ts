/**
 * The build cache: the last build's state in `node_modules/.cache/shallowlint`.
 * The next build reuses each file's facts while its text is the same, and its
 * semantic passes while neither it nor anything it depends on changed — so an
 * edit costs the compiler only the files it can reach, not the repository.
 */
import { existsSync, mkdirSync, readFileSync, renameSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { deserialize, serialize } from 'node:v8';

import type { Workspace } from '../discover/projects.js';
import type { SemanticBackend } from '../semantic/backend.js';
import { build, type BuildState } from './build.js';
import type { Model } from './types.js';

const STATE_FILE = 'state.bin';

/** The cache folder, or `null` when the repository has no `node_modules` to keep it in. */
export function cacheDir(root: string): string | null {
  const modules = path.join(root, 'node_modules');
  return existsSync(modules) ? path.join(modules, '.cache', 'shallowlint') : null;
}

export interface CachedModel {
  readonly model: Model;
  /** Nothing was asked of the compiler: every file's pass came from the cache. */
  readonly fromCache: boolean;
  /** The files the compiler was asked about, counted once per platform. */
  readonly resolved: number;
}

function readState(file: string): BuildState | null {
  try {
    const state = deserialize(readFileSync(file)) as Partial<BuildState> | null;
    return state && typeof state.key === 'string' && typeof state.files === 'object' ? (state as BuildState) : null;
  } catch {
    // No cache yet, or a broken one: build afresh.
    return null;
  }
}

export function loadModel(workspace: Workspace, backend: SemanticBackend, options: { readonly cache: boolean }): CachedModel {
  const dir = options.cache ? cacheDir(workspace.root) : null;
  const file = dir === null ? null : path.join(dir, STATE_FILE);
  const previous = file === null ? null : readState(file);
  const { model, state, resolved } = build(workspace.root, { backend, workspace, previous });
  if (dir !== null && file !== null && (resolved > 0 || !sameFiles(previous, state))) {
    try {
      mkdirSync(dir, { recursive: true });
      // Written aside, then moved: a run stopped halfway leaves the old state, not half of a new one.
      const partial = `${file}.${process.pid}`;
      writeFileSync(partial, serialize(state));
      renameSync(partial, file);
    } catch {
      // A read-only node_modules only costs the next run its speed.
    }
  }
  return { model, fromCache: resolved === 0, resolved };
}

/** The same key and the same files with the same text: nothing new to write, even for a file removed with no dependents. */
function sameFiles(previous: BuildState | null, state: BuildState): boolean {
  if (previous?.key !== state.key) return false;
  const before = Object.keys(previous.files);
  if (before.length !== Object.keys(state.files).length) return false;
  return before.every((file) => previous.files[file]?.hash === state.files[file]?.hash);
}
