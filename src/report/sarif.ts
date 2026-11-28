/** Findings as SARIF 2.1.0, for code scanning: one result per finding, its key as the fingerprint. */
import type { Comparison, Status } from '../ratchet/baseline.js';
import type { RuleId } from '../rules/finding.js';
import { version } from '../version.js';

const RULES: Record<RuleId, string> = {
  'module-cycle': 'Modules import each other in a cycle.',
  tangle: 'A folder and a module inside it need each other.',
  'field-leak': 'State of one module is changed, or read, from others.',
  'shallow-module': 'A caller has to know more of a module than the module hides.',
};

const DOCS = 'https://github.com/veksa/shallowlint/blob/main/docs/rules';

const STATE: Record<Status, string> = { new: 'new', worse: 'updated', known: 'unchanged', better: 'unchanged' };

export function formatSarif(comparison: Comparison, baselined: boolean): string {
  const ids = Object.keys(RULES) as RuleId[];
  const sarif = {
    $schema: 'https://json.schemastore.org/sarif-2.1.0.json',
    version: '2.1.0',
    runs: [
      {
        tool: {
          driver: {
            name: 'shallowlint',
            version,
            informationUri: 'https://github.com/veksa/shallowlint',
            rules: ids.map((id) => ({
              id,
              shortDescription: { text: RULES[id] },
              helpUri: `${DOCS}/${id}.md`,
            })),
          },
        },
        results: comparison.findings.map((finding) => ({
          ruleId: finding.rule,
          ruleIndex: ids.indexOf(finding.rule),
          level: finding.severity,
          message: {
            text: [finding.message, ...finding.notes.map((note) => `${note.kind}: ${note.text}`)].join('\n'),
          },
          locations: [
            {
              physicalLocation: {
                artifactLocation: { uri: finding.file },
                region: { startLine: finding.line, startColumn: finding.column },
              },
            },
          ],
          partialFingerprints: { shallowlintKey: finding.key },
          properties: { metric: finding.metric },
          ...(baselined ? { baselineState: STATE[finding.status] } : {}),
        })),
      },
    ],
  };
  return `${JSON.stringify(sarif, null, 2)}\n`;
}
