/** Runs every rule over a model. Rules cannot be turned off, only tuned in the config. */
import type { Config } from '../config/config.js';
import type { Model } from '../model/types.js';
import { buildFacts } from './facts.js';
import { fieldLeak } from './field-leak.js';
import type { Finding, RuleId } from './finding.js';
import { moduleCycle } from './module-cycle.js';
import { shallowModule } from './shallow-module.js';
import { tangle } from './tangle.js';

export const RULES: readonly RuleId[] = ['module-cycle', 'tangle', 'field-leak', 'shallow-module'];

export function runRules(model: Model, config: Config): Finding[] {
  const facts = buildFacts(model);
  const cycles = moduleCycle({ model, facts, config, cyclic: () => false });
  const group = new Map<string, number>();
  cycles.forEach((finding, index) => {
    if (finding.severity !== 'error') return;
    for (const module of finding.key.slice('module-cycle:'.length).split('+')) group.set(module === '.' ? '' : module, index);
  });
  const cyclic = (a: string, b: string): boolean => group.has(a) && group.get(a) === group.get(b);
  const context = { model, facts, config, cyclic };
  const findings = [...cycles, ...tangle(context), ...fieldLeak(context), ...shallowModule(context)];
  return findings.toSorted(
    (a, b) => RULES.indexOf(a.rule) - RULES.indexOf(b.rule) || a.key.localeCompare(b.key),
  );
}
