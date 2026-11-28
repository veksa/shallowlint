/**
 * The model cache: one JSON file in `node_modules/.cache/shallowlint`,
 * valid while every input hashes the same — the shallowlint version, the
 * backend, each project's config and package files, the lock file and the
 * text of every source file the model reads.
 */
import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';

import type { Workspace } from '../discover/projects.js';
import type { SemanticBackend } from '../semantic/backend.js';
import { version } from '../version.js';
import { buildModel, readText } from './build.js';
import type { Model } from './types.js';

const LOCK_FILES = ['yarn.lock', 'package-lock.json', 'pnpm-lock.yaml', 'bun.lock'];

function readOptional(file: string): string {
  try {
    return readFileSync(file, 'utf8');
  } catch {
    return '';
  }
}

export function cacheKey(workspace: Workspace, backend: SemanticBackend): string {
  const hash = createHash('sha256');
  const add = (label: string, text: string): void => {
    hash.update(label).update('\0').update(text).update('\0');
  };
  add('version', version);
  add('backend', backend.name);
  for (const lock of LOCK_FILES) add(lock, readOptional(path.join(workspace.root, lock)));
  add('generated', JSON.stringify([...workspace.generated].toSorted(([a], [b]) => a.localeCompare(b))));
  add('packages', JSON.stringify([...workspace.packages]));
  for (const project of workspace.projects) {
    add('config', `${project.config}\n${readOptional(project.configPath)}`);
    add('options', JSON.stringify(project.options));
    if (project.package) add('package', readOptional(path.join(workspace.root, project.package.dir, 'package.json')));
    for (const file of project.files) {
      add(file, createHash('sha1').update(readText(workspace.root, file)).digest('hex'));
    }
  }
  return hash.digest('hex');
}

/** The cache folder, or `null` when the repository has no `node_modules` to keep it in. */
export function cacheDir(root: string): string | null {
  const modules = path.join(root, 'node_modules');
  return existsSync(modules) ? path.join(modules, '.cache', 'shallowlint') : null;
}

export interface CachedModel {
  readonly model: Model;
  readonly fromCache: boolean;
}

export function loadModel(
  workspace: Workspace,
  backend: SemanticBackend,
  options: { readonly cache: boolean },
): CachedModel {
  const dir = options.cache ? cacheDir(workspace.root) : null;
  if (!dir) return { model: buildModel(workspace.root, { backend, workspace }), fromCache: false };
  const key = cacheKey(workspace, backend);
  const file = path.join(dir, 'model.json');
  try {
    const cached = JSON.parse(readFileSync(file, 'utf8')) as { key?: string; model?: Model };
    if (cached.key === key && cached.model) return { model: cached.model, fromCache: true };
  } catch {
    // No cache yet, or a broken one: build afresh.
  }
  const model = buildModel(workspace.root, { backend, workspace });
  try {
    mkdirSync(dir, { recursive: true });
    writeFileSync(file, JSON.stringify({ key, model }));
  } catch {
    // A read-only node_modules only costs the next run its speed.
  }
  return { model, fromCache: false };
}
