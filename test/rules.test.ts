import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { describe, expect, it } from 'vitest';

import { ConfigError, defaultConfig, globMatcher, loadConfig } from '../src/config/config.js';
import { stronglyConnected } from '../src/graph/scc.js';
import { buildModel } from '../src/model/build.js';
import { formatFindings } from '../src/report/text.js';
import type { RuleId } from '../src/rules/finding.js';
import { runRules } from '../src/rules/index.js';

const fixture = (rule: RuleId, kind: 'fires' | 'clean'): string =>
  fileURLToPath(new URL(`./fixtures/rules/${rule}/${kind}`, import.meta.url));

const check = (rule: RuleId, kind: 'fires' | 'clean') => runRules(buildModel(fixture(rule, kind)), defaultConfig);

describe.each(['module-cycle', 'tangle', 'field-leak', 'shallow-module'] as const)('%s', (rule) => {
  it('fires where it should, with a stable message', () => {
    const findings = check(rule, 'fires').filter((finding) => finding.rule === rule);
    expect(findings.length).toBeGreaterThan(0);
    expect(formatFindings(findings)).toMatchSnapshot();
  });

  it('stays quiet on code that is fine', () => {
    expect(check(rule, 'clean')).toEqual([]);
  });
});

describe('findings', () => {
  it('keys module cycles by their modules and marks a cycle closed by a lazy import as hidden', () => {
    const findings = check('module-cycle', 'fires');
    expect(findings.map((finding) => [finding.key, finding.severity, finding.metric])).toEqual([
      ['module-cycle:src/kinds+src/socket', 'error', 2],
      ['module-cycle:src/log+src/report', 'warning', 2],
      ['module-cycle:src/queue+src/queue/ring', 'error', 2],
    ]);
  });

  it('counts a forwarder as the item it forwards to', () => {
    const [finding] = check('shallow-module', 'fires');
    expect(finding?.key).toBe('shallow-module:src/store<-src/app');
    expect(finding?.message).toBe('src/app uses 9 exports of src/store, which hides 2');
  });
});

describe('platform variants', () => {
  it('counts a function declared for web and for native once', () => {
    const findings = runRules(
      buildModel(fileURLToPath(new URL('./fixtures/rules/shallow-module/platforms', import.meta.url))),
      defaultConfig,
    );
    expect(findings.map((finding) => finding.message)).toEqual(['src/screen uses 8 exports of src/files, which hides 0']);
    expect(findings[0]?.notes[0]?.text).toBe('uses: drop, keep, open, pick, read, save, share, write');
  });
});

describe('graph', () => {
  it('finds strongly connected components in a stable order', () => {
    const edges = new Map([
      ['a', new Set(['b'])],
      ['b', new Set(['c'])],
      ['c', new Set(['a', 'd'])],
      ['d', new Set<string>()],
    ]);
    expect(stronglyConnected(['d', 'c', 'b', 'a'], edges)).toEqual([['a', 'b', 'c'], ['d']]);
  });
});

describe('config', () => {
  it('matches globs at any depth, inside folders and with double stars', () => {
    const matches = globMatcher(['fixtures', 'src/**/*.gen.ts', 'dist/']);
    expect(matches('test/fixtures/basic/src/a.ts')).toBe(true);
    expect(matches('src/a/b/c.gen.ts')).toBe(true);
    expect(matches('src/c.gen.ts')).toBe(true);
    expect(matches('dist/index.js')).toBe(true);
    expect(matches('src/fixtures.ts')).toBe(false);
  });

  it('falls back to the defaults and rejects unknown keys', () => {
    expect(loadConfig(fixture('tangle', 'clean'))).toEqual({ config: defaultConfig, source: null });
    const root = mkdtempSync(path.join(tmpdir(), 'shallowlint-config-'));
    try {
      writeFileSync(path.join(root, 'package.json'), JSON.stringify({ shallowlint: { heldInMind: 5, rules: { tangle: { minItems: 3 } } } }));
      const loaded = loadConfig(root);
      expect(loaded.source).toBe('package.json');
      expect(loaded.config.heldInMind).toBe(5);
      expect(loaded.config.rules.tangle.minItems).toBe(3);
      expect(loaded.config.rules['field-leak']).toEqual(defaultConfig.rules['field-leak']);
      writeFileSync(path.join(root, 'shallowlint.config.json'), JSON.stringify({ rules: { 'module-cycle': {} } }));
      expect(() => loadConfig(root)).toThrow(ConfigError);
      writeFileSync(path.join(root, 'shallowlint.config.json'), JSON.stringify({ heldInMind: 0 }));
      expect(() => loadConfig(root)).toThrow('heldInMind must be a positive integer');
    } finally {
      rmSync(root, { recursive: true });
    }
  });
});
