/** What shallowlint tells an agent: the `AGENTS.md` block and the rule docs, read from the package's `docs/`. */
import { existsSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

import { RULES } from '../rules/index.js';

/** The block for `AGENTS.md` or `CLAUDE.md`; the README shows the same text. */
export const AGENTS_BLOCK = `- Run \`npx shallowlint\` to check the code's structure.
- Fix what it flags at the root, not with mechanical moves that hide it.
  - \`module-cycle\`, \`tangle\`: which layer should each module sit on? Which module should know about which?
  - \`field-leak\`, \`shallow-module\`: why do these fields and functions exist, and how are they used? Can they go
    behind a narrow interface? Fix the leaks of one type together, not one at a time.
`;

const DOCS = new URL('../../docs/rules/', import.meta.url);

/** The docs page of a rule, or `null` for an unknown rule. */
export function explain(rule: string): string | null {
  if (!(RULES as readonly string[]).includes(rule)) return null;
  const file = fileURLToPath(new URL(`${rule}.md`, DOCS));
  return existsSync(file) ? readFileSync(file, 'utf8') : null;
}
