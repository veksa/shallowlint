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

  const chainSets = new Map<string, Set<string>>();

  /** subtree → caller module → used items, by name: same-named items of the subtree's files are one. */
  const used = new Map<string, Map<string, Map<string, Use>>>();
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
    let callerChain = chainSets.get(reference.module);
    if (!callerChain) chainSets.set(reference.module, (callerChain = new Set(chainOf(reference.module))));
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
      // Constants and plain data objects — limits, theme tokens, dictionaries — are one lookup table to the caller.
      const data = end.constant || isDataObject(end, facts.children.get(end.key) ?? []);
      // Same-named exports of several files in the subtree are one shape the caller learns once: platform variants
      // (`files.ts`, `files.native.ts`), a folder of documents or plugins that each export `doc` and `meta`.
      const id = data ? '#data' : end.name;
      const use = items.get(id);
      const direct = end.key === top.key && target.key === top.key;
      const jsx = reference.jsx && direct;
      const handedOver = reference.handedOver && direct;
      if (use) {
        use.jsx &&= jsx;
        use.handedOver &&= handedOver;
      } else {
        items.set(id, { item: end, jsx, handedOver });
      }
    }
  }

  // Items by module, in model order: a subtree's walk visits its modules, not every item of the repository.
  const itemsOf = new Map<string, Item[]>();
  for (const item of model.items) {
    let list = itemsOf.get(item.module);
    if (!list) itemsOf.set(item.module, (list = []));
    list.push(item);
  }
  const hiddenCache = new Map<string, Item[]>();
  const hiddenIn = (subtree: string): Item[] => {
    let hidden = hiddenCache.get(subtree);
    if (hidden) return hidden;
    const seen = reached.get(subtree) ?? new Set();
    const byName = new Map<string, Item>();
    for (const [module, items] of itemsOf) {
      if (!facts.within(module, subtree)) continue;
      for (const item of items) {
        if (seen.has(item.key) || facts.isTest(item.file)) continue;
        if (item.parent === null ? item.kind === 'default' : !isHiddenMember(item, facts.items)) continue;
        // Platform variants of one item (`files.ts`, `files.native.ts`) are one thing to hide.
        const owner = item.parent === null ? '' : `${facts.items.get(item.parent)?.name ?? ''}.`;
        const id = `${module}#${owner}${item.name}`;
        if (!byName.has(id)) byName.set(id, item);
      }
    }
    hidden = [...byName.values()];
    hiddenCache.set(subtree, hidden);
    return hidden;
  };

  const fired = new Map<string, Set<string>>();
  const findings: Finding[] = [];
  // Wider subtrees first, so a module inside one that already fired for the same caller is not repeated.
  const subtrees = [...used.keys()].toSorted((a, b) => chainOf(a).length - chainOf(b).length || a.localeCompare(b));
  for (const subtree of subtrees) {
    for (const [caller, uses] of [...(used.get(subtree) ?? [])].toSorted(([a], [b]) => a.localeCompare(b))) {
      const items = grouped(uses);
      if (items.size <= heldInMind) continue;
      const hidden = hiddenIn(subtree);
      if (hidden.length >= items.size) continue;
      const covered = fired.get(caller);
      if (covered && chainOf(subtree).some((outer) => covered.has(outer))) continue;
      if (!covered) fired.set(caller, new Set([subtree]));
      else covered.add(subtree);

      const names = [...items]
        .map(([key, item]) => (key === '#data' ? 'constants and data' : key === '#components' ? 'components' : key === '#handed' ? 'items passed on' : item.name))
        .toSorted();
      const counts = new Map<string, number>();
      for (const item of hidden) counts.set(item.name, (counts.get(item.name) ?? 0) + 1);
      const hiddenNames = [...counts]
        .map(([name, count]) => (count > 1 ? `${name} ×${count}` : name))
        .toSorted();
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

interface Use {
  readonly item: Item;
  /** Every use by this caller is a JSX element. */
  jsx: boolean;
  /** Every use by this caller only passes the item on: registering epics, routes, handlers. */
  handedOver: boolean;
}

/**
 * The entries a caller has to keep in mind. Components it only places in JSX are one kit to it — like the tags of a
 * markup language — so they count once. So do the items it only passes on, as a list of epics or routes is wired up
 * without knowing what each one does.
 */
function grouped(uses: ReadonlyMap<string, Use>): Map<string, Item> {
  const entries = new Map<string, Item>();
  for (const [id, use] of uses) {
    entries.set(use.jsx ? '#components' : use.handedOver && id !== '#data' ? '#handed' : id, use.item);
  }
  return entries;
}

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
