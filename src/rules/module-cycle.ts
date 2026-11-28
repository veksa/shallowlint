/**
 * `module-cycle`: modules that import each other at load time. Type imports
 * are erased and do not count; a cycle closed only by lazy imports — dynamic
 * `import()` or names used only inside functions — is a warning.
 */
import { addEdge, stronglyConnected } from '../graph/scc.js';
import type { ImportEdge, Reference } from '../model/types.js';
import { show, type Finding, type Note, type Rule } from './finding.js';

interface Link {
  readonly from: string;
  readonly to: string;
  eager: boolean;
  /** The first import that makes the link, for the location. */
  readonly edge: ImportEdge;
  readonly used: Set<string>;
  readonly references: Set<string>;
  /** Modules behind the target's re-exports that the used names live in. */
  readonly behind: Set<string>;
}

/** References a link carries; a link with none still costs one import to remove. */
function weight(link: Link): number {
  return Math.max(1, link.references.size);
}

export const moduleCycle: Rule = ({ model, facts }) => {
  const reexports = new Map<string, Set<string>>();
  for (const edge of model.imports) {
    if (edge.reexport && edge.kind !== 'type' && !edge.to.startsWith('package:')) addEdge(reexports, edge.from, edge.to);
  }
  const closures = new Map<string, Set<string>>();
  const closureOf = (module: string): Set<string> => {
    let closure = closures.get(module);
    if (closure) return closure;
    closure = new Set([module]);
    const queue = [module];
    while (queue.length > 0) {
      for (const next of reexports.get(queue.pop() ?? '') ?? []) {
        if (!closure.has(next)) {
          closure.add(next);
          queue.push(next);
        }
      }
    }
    closures.set(module, closure);
    return closure;
  };

  const valueReferences = new Map<string, Reference[]>();
  for (const reference of facts.references) {
    if (reference.access === 'type' || reference.inDecorator) continue;
    const list = valueReferences.get(reference.file) ?? [];
    list.push(reference);
    valueReferences.set(reference.file, list);
  }

  const links = new Map<string, Link>();
  for (const edge of model.imports) {
    if (edge.kind === 'type' || edge.to.startsWith('package:') || facts.isTest(edge.file)) continue;
    const closure = closureOf(edge.to);
    const uses = (valueReferences.get(edge.file) ?? []).filter((reference) => {
      const target = facts.items.get(reference.target);
      return target !== undefined && target.module !== edge.from && closure.has(target.module);
    });
    const lazy = edge.kind === 'dynamic' || (!edge.reexport && uses.length > 0 && uses.every((use) => use.inFunction));
    const id = `${edge.from}\u0000${edge.to}`;
    let link = links.get(id);
    if (!link) {
      link = { from: edge.from, to: edge.to, eager: false, edge, used: new Set(), references: new Set(), behind: new Set() };
      links.set(id, link);
    }
    if (!lazy) link.eager = true;
    for (const use of uses) {
      const top = facts.topOf(use.target);
      if (top) {
        link.used.add(top.name);
        link.behind.add(top.module);
      }
      link.references.add(`${use.file}:${use.line}:${use.column}`);
    }
  }

  const graph = (eagerOnly: boolean): Map<string, Set<string>> => {
    const edges = new Map<string, Set<string>>();
    for (const link of links.values()) if (link.eager || !eagerOnly) addEdge(edges, link.from, link.to);
    return edges;
  };
  const nodes = [...new Set([...links.values()].flatMap((link) => [link.from, link.to]))].toSorted();
  const eager = stronglyConnected(nodes, graph(true)).filter((component) => component.length > 1);
  const all = stronglyConnected(nodes, graph(false)).filter((component) => component.length > 1);

  /** A link from a module up to a folder that holds it. */
  const upward = (link: Link): boolean => link.from !== link.to && facts.within(link.from, link.to);
  const findings: Finding[] = [];
  const report = (component: readonly string[], hidden: boolean): void => {
    const members = new Set(component);
    const inside = [...links.values()]
      .filter((link) => members.has(link.from) && members.has(link.to))
      .toSorted((a, b) => a.from.localeCompare(b.from) || a.to.localeCompare(b.to));
    const candidates = hidden ? inside : inside.filter((link) => link.eager);
    // A barrel's re-export holds no references of its own; the imports through it are the ones to cut.
    const cut = candidates.toSorted(
      (a, b) =>
        Number(a.edge.reexport) - Number(b.edge.reexport) ||
        weight(a) - weight(b) ||
        Number(upward(b)) - Number(upward(a)),
    )[0];
    if (!cut) return;
    const notes: Note[] = inside.map((link) => {
      const used = [...link.used].toSorted();
      const how = link.eager ? '' : ' (lazy)';
      return {
        kind: 'note',
        text: `${show(link.from)} -> ${show(link.to)}${how} at ${link.edge.file}:${link.edge.line}${used.length ? ` uses ${used.join(', ')}` : ''}`,
      };
    });
    const count = weight(cut);
    notes.push({
      kind: 'help',
      text: `cut ${show(cut.from)} -> ${show(cut.to)}: ${count} ${count === 1 ? 'reference' : 'references'}`,
    });
    const barrel = inside.find(
      (link) => upward(link) && [...link.behind].some((module) => module !== link.to),
    );
    if (barrel) {
      const files = [...barrel.behind].filter((module) => module !== barrel.to && module !== barrel.from).toSorted().map(show);
      notes.push({
        kind: 'help',
        text: `${show(barrel.from)} imports its own folder's index; import the file directly: ${files.join(', ')}`,
      });
    }
    findings.push({
      rule: 'module-cycle',
      key: `module-cycle:${component.map(show).join('+')}`,
      severity: hidden ? 'warning' : 'error',
      message: hidden
        ? `a lazy import hides a cycle between ${component.length} modules: ${component.map(show).join(', ')}`
        : `${component.length} modules import each other: ${component.map(show).join(', ')}`,
      file: cut.edge.file,
      line: cut.edge.line,
      column: 1,
      notes,
      metric: component.length,
    });
  };

  for (const component of eager) report(component, false);
  const eagerSets = eager.map((component) => component.join('\u0000'));
  for (const component of all) {
    if (eagerSets.includes(component.join('\u0000'))) continue;
    report(component, true);
  }
  return findings;
};
