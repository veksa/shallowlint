/**
 * `tangle`: items of a module and items of a module below it that reach
 * each other — the parent leans on its child and the child on its parent —
 * with no import cycle to show for it (type uses, lazy calls). The tree says
 * the child is a part of the parent; the references say they are one piece.
 */
import { addEdge, stronglyConnected } from '../graph/scc.js';
import type { Item } from '../model/types.js';
import { show, type Finding, type Note, type Rule } from './finding.js';

const MAX_NOTES = 8;

export const tangle: Rule = ({ facts, config, cyclic }) => {
  const minItems = config.rules.tangle.minItems;
  const edges = new Map<string, Set<string>>();
  const examples = new Map<string, string>();
  for (const reference of facts.references) {
    if (reference.from === null || reference.inDecorator) continue;
    const from = facts.topOf(reference.from);
    const to = facts.topOf(reference.target);
    if (!from || !to || from.key === to.key) continue;
    addEdge(edges, from.key, to.key);
    const id = `${from.key}>${to.key}`;
    if (!examples.has(id)) examples.set(id, `${reference.file}:${reference.line}`);
  }
  const components = stronglyConnected([...edges.keys()].toSorted(), edges).filter((component) => component.length > 1);

  const findings: Finding[] = [];
  for (const component of components) {
    const members = component.map((key) => facts.items.get(key)).filter((item): item is Item => item !== undefined);
    const modules = new Set(members.map((item) => item.module));
    if (modules.size < 2) continue;
    for (const parent of [...modules].toSorted()) {
      const inside = members.filter((item) => item.module === parent);
      const below = members.filter((item) => item.module !== parent && facts.within(item.module, parent));
      if (inside.length < minItems || below.length < minItems) continue;
      const belowModules = [...new Set(below.map((item) => item.module))].toSorted();
      if (belowModules.some((module) => cyclic(parent, module))) continue;
      const crossing = (a: readonly Item[], b: readonly Item[]): [Item, Item, string][] =>
        a.flatMap((from) =>
          b.flatMap((to): [Item, Item, string][] => {
            const where = examples.get(`${from.key}>${to.key}`);
            return where ? [[from, to, where]] : [];
          }),
        );
      const down = crossing(inside, below);
      const up = crossing(below, inside);
      if (down.length === 0 || up.length === 0) continue;
      const counts = new Map<string, number>();
      for (const item of below) counts.set(item.module, (counts.get(item.module) ?? 0) + 1);
      const child = belowModules.toSorted((a, b) => (counts.get(b) ?? 0) - (counts.get(a) ?? 0) || a.localeCompare(b))[0] ?? '';
      const notes: Note[] = [...down, ...up].slice(0, MAX_NOTES).map(([from, to, where]) => ({
        kind: 'note',
        text: `${from.name} (${show(from.module)}) uses ${to.name} (${show(to.module)}) at ${where}`,
      }));
      if (down.length + up.length > MAX_NOTES) {
        notes.push({ kind: 'note', text: `… and ${down.length + up.length - MAX_NOTES} more` });
      }
      notes.push({ kind: 'help', text: `lift what both sides need into one module, or let only one side call the other` });
      const anchor = up[0]?.[1] ?? inside[0];
      findings.push({
        rule: 'tangle',
        key: `tangle:${show(parent)}>${show(child)}`,
        severity: 'error',
        message:
          `${show(parent)} and ${belowModules.map(show).join(', ')} below it use each other: ` +
          `${inside.length} items above, ${below.length} below`,
        file: anchor?.file ?? '',
        line: anchor?.line ?? 1,
        column: anchor?.column ?? 1,
        notes,
        metric: inside.length + below.length,
      });
    }
  }
  return findings;
};
