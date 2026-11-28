/**
 * Configuration: `shallowlint.config.json` at the repository root, or a
 * `"shallowlint"` key in the root `package.json`. JSON only, every key
 * optional. Rules cannot be turned off, only tuned: a finding is fixed or
 * recorded in the baseline.
 */
import { readFileSync } from 'node:fs';
import path from 'node:path';

export interface Config {
  /** How many exports a caller can keep in mind before a module counts as shallow for it. */
  readonly heldInMind: number;
  /** Files and folders shallowlint does not read at all. */
  readonly exclude: readonly string[];
  /** Files read for resolution but left out of the model, like generated code. */
  readonly generated: readonly string[];
  readonly rules: {
    readonly 'field-leak': {
      /** Report reads of objects with invariants, not only writes. */
      readonly reads: boolean;
      readonly minPlaces: number;
      readonly minModules: number;
    };
    readonly tangle: {
      /** Items needed on each side of the parent–child boundary. */
      readonly minItems: number;
    };
    readonly 'shallow-module': {
      /** Count exports a caller uses only as types. */
      readonly types: boolean;
    };
  };
}

export const defaultConfig: Config = {
  heldInMind: 7,
  exclude: [],
  generated: [],
  rules: {
    'field-leak': { reads: true, minPlaces: 2, minModules: 2 },
    tangle: { minItems: 2 },
    'shallow-module': { types: false },
  },
};

export class ConfigError extends Error {}

type Json = Record<string, unknown>;

function isObject(value: unknown): value is Json {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function readSection<T extends object>(where: string, value: unknown, defaults: T): T {
  if (value === undefined) return defaults;
  if (!isObject(value)) throw new ConfigError(`${where} must be an object`);
  const result: Json = { ...(defaults as Json) };
  for (const [key, entry] of Object.entries(value)) {
    if (key === '$schema' && where === 'config') continue;
    if (!(key in defaults)) throw new ConfigError(`${where}: unknown key "${key}"`);
    const expected = (defaults as Json)[key];
    const label = `${where}.${key}`;
    if (typeof expected === 'number') {
      if (typeof entry !== 'number' || !Number.isInteger(entry) || entry < 1) {
        throw new ConfigError(`${label} must be a positive integer`);
      }
    } else if (typeof expected === 'boolean') {
      if (typeof entry !== 'boolean') throw new ConfigError(`${label} must be true or false`);
    } else if (Array.isArray(expected)) {
      if (!Array.isArray(entry) || entry.some((pattern) => typeof pattern !== 'string')) {
        throw new ConfigError(`${label} must be a list of globs`);
      }
    } else if (isObject(expected)) {
      result[key] = readSection(label, entry, expected);
      continue;
    }
    result[key] = entry;
  }
  return result as T;
}

function readJson(file: string): unknown {
  try {
    return JSON.parse(readFileSync(file, 'utf8'));
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return undefined;
    throw new ConfigError(`${path.basename(file)}: ${(error as Error).message}`);
  }
}

export interface LoadedConfig {
  readonly config: Config;
  /** The file it came from, relative to the root, or `null` for the defaults. */
  readonly source: string | null;
}

export function loadConfig(root: string): LoadedConfig {
  const own = readJson(path.join(root, 'shallowlint.config.json'));
  if (own !== undefined) return { config: readSection('config', own, defaultConfig), source: 'shallowlint.config.json' };
  const manifest = readJson(path.join(root, 'package.json'));
  if (isObject(manifest) && manifest['shallowlint'] !== undefined) {
    return { config: readSection('config', manifest['shallowlint'], defaultConfig), source: 'package.json' };
  }
  return { config: defaultConfig, source: null };
}

/**
 * A glob as a test on paths relative to the root: `**` crosses folders, `*` and `?` do not, a trailing `/`
 * means everything inside, and a pattern without `/` matches at any depth (`*.gen.ts`, `fixtures`).
 */
export function globMatcher(patterns: readonly string[]): (file: string) => boolean {
  if (patterns.length === 0) return () => false;
  const expressions = patterns.map((raw) => {
    let pattern = raw.startsWith('./') ? raw.slice(2) : raw;
    if (pattern.endsWith('/')) pattern += '**';
    const anywhere = !pattern.includes('/');
    let source = '';
    for (let index = 0; index < pattern.length; index++) {
      const char = pattern[index] ?? '';
      if (char === '*' && pattern[index + 1] === '*') {
        if (pattern[index + 2] === '/') {
          source += '(?:.*/)?';
          index += 2;
        } else {
          source += '.*';
          index += 1;
        }
      } else if (char === '*') {
        source += '[^/]*';
      } else if (char === '?') {
        source += '[^/]';
      } else {
        source += char.replace(/[.+^${}()|[\]\\]/g, '\\$&');
      }
    }
    // A match may also be a folder that holds the file.
    return new RegExp(`^${anywhere ? '(?:.*/)?' : ''}${source}(?:/.*)?$`);
  });
  return (file) => expressions.some((expression) => expression.test(file));
}
