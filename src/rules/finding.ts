import type { Config } from '../config/config.js';
import type { Model } from '../model/types.js';
import type { Facts } from './facts.js';

export type RuleId = 'module-cycle' | 'tangle' | 'field-leak' | 'shallow-module';

export interface Note {
  readonly kind: 'note' | 'help';
  readonly text: string;
}

export interface Finding {
  readonly rule: RuleId;
  /** Structural, survives edits: no line numbers. */
  readonly key: string;
  readonly severity: 'error' | 'warning';
  readonly message: string;
  readonly file: string;
  readonly line: number;
  readonly column: number;
  readonly notes: readonly Note[];
  /** How bad it is, for the ratchet: bigger is worse. */
  readonly metric: number;
}

export interface RuleContext {
  readonly model: Model;
  readonly facts: Facts;
  readonly config: Config;
  /** Two modules sit in one import cycle, so the cycle finding already covers them. */
  readonly cyclic: (a: string, b: string) => boolean;
}

export type Rule = (context: RuleContext) => Finding[];

/** A module id for people: the root module is `.`. */
export function show(module: string): string {
  return module === '' ? '.' : module;
}
