/**
 * `shallow-module`: a caller has to know more of a module than it can hold
 * in mind, and the module hides less than it hands that caller. A module
 * here is any node of the module tree — a file, or a folder with everything
 * below it — and the caller is a module outside it.
 */
import type { Item } from '../model/types.js';
import { show, type Finding, type Note, type Rule } from './finding.js';

const MAX_LISTED = 12;

export const shallowModule: Rule = ({ model, facts, config }) => {
  const heldInMind = config.heldInMind;
  const countTypes = config.rules['shallow-module'].types;

  /** A forwarder chain counts as the item at its end. */
  const ends = new Map<string, Item>();
  const endOf = (item: Item): Item => {
    const cached = ends.get(item.key);
    if (cached) return cached;
    let current = item;
    const seen = new Set<string>();
    while (current.forwardsTo !== null && !seen.has(current.key)) {
      seen.add(current.key);
      const next = facts.topOf(current.forwardsTo);
      if (!next || next.module !== item.module) break;
      current = next;
    }
    ends.set(item.key, current);
    return current;
  };

  // The ancestors of each module, itself included: every subtree a reference can enter.
  const ancestors = new Map<string, string[]>();
  const chainOf = (module: string): string[] => {
    let chain = ancestors.get(module);
    if (chain) return chain;
    chain = [];
    let current: string | null | undefined = module;
    for (let guard = 0; current !== null && current !== undefined && guard < 256; guard++) {
      chain.push(current);
      current = facts.parents.get(current);
    }
    ancestors.set(module, chain);
    return chain;
  };

  /** subtree → caller module → used items (by end key). */
  const used = new Map<string, Map<string, Map<string, Item>>>();
  /** Items reached from outside each subtree, by anyone. */
  const reached = new Map<string, Set<string>>();
  for (const reference of facts.references) {
    if (reference.inDecorator) continue;
    if (reference.access === 'type' && !countTypes) continue;
    const target = facts.items.get(reference.target);
    const top = facts.topOf(reference.target);
    if (!target || !top || facts.isTest(top.file)) continue;
    // Reading a field of an interface is knowing the data, not the module: only a type use, at most.
    if ((top.kind === 'interface' || top.kind === 'type') && !countTypes) continue;
    const callerChain = new Set(chainOf(reference.module));
    for (const subtree of chainOf(top.module)) {
      if (callerChain.has(subtree)) break; // The caller is inside this subtree and every one above it.
      let set = reached.get(subtree);
      if (!set) reached.set(subtree, (set = new Set()));
      set.add(target.key);
      set.add(top.key);
      let callers = used.get(subtree);
      if (!callers) used.set(subtree, (callers = new Map()));
      let items = callers.get(reference.module);
      if (!items) callers.set(reference.module, (items = new Map()));
      const end = endOf(top);
      // Plain data objects — theme tokens, dictionaries, style sheets — are one lookup table to the caller.
      items.set(isDataObject(end, facts.children.get(end.key) ?? []) ? `${end.module}#data` : end.key, end);
    }
  }

  const hiddenCache = new Map<string, Item[]>();
  const hiddenIn = (subtree: string): Item[] => {
    let hidden = hiddenCache.get(subtree);
    if (hidden) return hidden;
    const seen = reached.get(subtree) ?? new Set();
    hidden = model.items.filter(
      (item) =>
        !seen.has(item.key) &&
        facts.within(item.module, subtree) &&
        !facts.isTest(item.file) &&
        (item.parent === null ? item.kind !== 'default' : isHiddenMember(item, facts.items)),
    );
    hiddenCache.set(subtree, hidden);
    return hidden;
  };

  const fired = new Map<string, Set<string>>();
  const findings: Finding[] = [];
  // Wider subtrees first, so a module inside one that already fired for the same caller is not repeated.
  const subtrees = [...used.keys()].toSorted((a, b) => chainOf(a).length - chainOf(b).length || a.localeCompare(b));
  for (const subtree of subtrees) {
    for (const [caller, items] of [...(used.get(subtree) ?? [])].toSorted(([a], [b]) => a.localeCompare(b))) {
      if (items.size <= heldInMind) continue;
      const hidden = hiddenIn(subtree);
      if (hidden.length >= items.size) continue;
      const covered = fired.get(caller);
      if (covered && chainOf(subtree).some((outer) => covered.has(outer))) continue;
      if (!covered) fired.set(caller, new Set([subtree]));
      else covered.add(subtree);

      const names = [...items].map(([key, item]) => (key.endsWith('#data') ? 'data objects' : item.name)).toSorted();
      const hiddenNames = hidden.map((item) => item.name).toSorted();
      const list = (values: readonly string[]): string =>
        values.length > MAX_LISTED ? `${values.slice(0, MAX_LISTED).join(', ')}, … ${values.length - MAX_LISTED} more` : values.join(', ');
      const notes: Note[] = [
        { kind: 'note', text: `uses: ${list(names)}` },
        { kind: 'note', text: hiddenNames.length ? `hides: ${list(hiddenNames)}` : 'hides nothing' },
        {
          kind: 'help',
          text: `find the two or three operations ${show(caller)} really needs and let ${show(subtree)} do the rest`,
        },
      ];
      const first = [...items.values()].toSorted((a, b) => a.file.localeCompare(b.file) || a.line - b.line)[0];
      findings.push({
        rule: 'shallow-module',
        key: `shallow-module:${show(subtree)}<-${show(caller)}`,
        severity: 'error',
        message: `${show(caller)} uses ${items.size} exports of ${show(subtree)}, which hides ${hidden.length}`,
        file: first?.file ?? '',
        line: first?.line ?? 1,
        column: first?.column ?? 1,
        notes,
        metric: items.size - hidden.length,
      });
    }
  }
  return findings;
};

/** A top-level `const` holding an object literal of plain values. */
function isDataObject(item: Item, members: readonly Item[]): boolean {
  if (item.kind !== 'variable') return false;
  return members.length > 0 && members.every((member) => member.kind === 'property');
}

/** A class member nobody outside may touch: `private` or `#`. */
function isHiddenMember(item: Item, items: ReadonlyMap<string, Item>): boolean {
  const parent = item.parent === null ? undefined : items.get(item.parent);
  if (parent?.kind !== 'class') return false;
  return item.visibility === 'private' || item.visibility === '#private';
}
