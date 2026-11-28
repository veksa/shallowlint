/**
 * `field-leak`: state that belongs to one module is changed — or, for
 * objects that guard invariants, read — from others. A write from outside is
 * always a leak — except filling in a data shape, interface or type held in
 * a local variable, which is building the value. A read is one when the owner is a class with behaviour and
 * the field is read in several places across several modules: the field has
 * become part of the interface without being designed as one.
 */
import type { Item, Reference } from '../model/types.js';
import { show, type Finding, type Note, type Rule } from './finding.js';

const MAX_PLACES = 8;
const ERROR_PARENT = /(?:Error|Exception)$/;

export const fieldLeak: Rule = ({ facts, config }) => {
  const settings = config.rules['field-leak'];
  const findings: Finding[] = [];

  for (const field of facts.items.values()) {
    if ((field.kind !== 'field' && field.kind !== 'property') || field.parent === null) continue;
    if (field.visibility === 'protected' || facts.isTest(field.file)) continue;
    const owner = facts.topOf(field.key);
    if (!owner) continue;
    const shape = facts.isDataShape(owner);
    // A data shape is shared by the files of its folder; an object's state by its own module.
    const scope = shape ? (facts.parents.get(field.module) ?? field.module) : field.module;
    const outside = (facts.into.get(field.key) ?? []).filter(
      (reference) => !reference.inDecorator && !facts.within(reference.module, scope),
    );
    if (outside.length === 0) continue;

    // Filling in a plain object the function itself holds is building it, not reaching into someone's state.
    const built = shape || owner.kind === 'interface' || owner.kind === 'type';
    const writes = outside.filter(
      (reference) => (reference.access === 'write' || reference.access === 'mutate') && !(built && reference.onLocal),
    );
    const readsCount =
      settings.reads &&
      owner.kind === 'class' &&
      !shape &&
      // An error's fields are what it is thrown to tell; a `$` field is a stream made to be subscribed to.
      !ERROR_PARENT.test(owner.extends ?? '') &&
      !field.name.endsWith('$') &&
      field.kind === 'field' &&
      !field.static &&
      field.visibility === 'public';
    const reads = readsCount
      ? outside.filter((reference) => reference.access === 'read' || reference.access === 'call')
      : [];
    const readModules = new Set(reads.map((reference) => reference.module));
    const readLeak = reads.length >= settings.minPlaces && readModules.size >= settings.minModules;
    if (writes.length === 0 && !readLeak) continue;

    const places = [...writes, ...(readLeak ? reads : [])].toSorted(
      (a, b) => a.file.localeCompare(b.file) || a.line - b.line || a.column - b.column,
    );
    const name = qualifiedName(field, facts.items);
    const describe = (reference: Reference): string => {
      const from = reference.from === null ? null : facts.items.get(reference.from);
      const verb = reference.access === 'write' ? 'writes' : reference.access === 'mutate' ? 'mutates' : 'reads';
      return `${from ? `${qualifiedName(from, facts.items)} ` : ''}${verb} it at ${reference.file}:${reference.line}:${reference.column}`;
    };
    const notes: Note[] = places.slice(0, MAX_PLACES).map((reference) => ({ kind: 'note', text: describe(reference) }));
    if (places.length > MAX_PLACES) notes.push({ kind: 'note', text: `… and ${places.length - MAX_PLACES} more` });

    if (owner.kind === 'class') {
      const kept = (facts.children.get(owner.key) ?? [])
        .filter((member) => member.kind === 'field' && member.key !== field.key)
        .filter((member) => !(facts.into.get(member.key) ?? []).some((reference) => !facts.within(reference.module, scope)))
        .map((member) => member.name);
      if (kept.length > 0) {
        const listed = kept.length > MAX_PLACES ? `${kept.slice(0, MAX_PLACES).join(', ')}, … ${kept.length - MAX_PLACES} more` : kept.join(', ');
        notes.push({ kind: 'note', text: `still kept inside: ${listed}` });
      }
    }
    notes.push({
      kind: 'help',
      text:
        writes.length > 0
          ? `give ${show(scope)} an operation that makes the change, and keep ${field.name} inside`
          : `ask ${owner.name} for what the callers need instead of handing out ${field.name}`,
    });

    const modules = new Set(places.map((reference) => reference.module));
    const what =
      writes.length > 0 && readLeak
        ? 'is changed and read'
        : writes.length > 0
          ? 'is changed'
          : 'is read';
    findings.push({
      rule: 'field-leak',
      key: `field-leak:${field.file}#${name}`,
      severity: 'error',
      message: `${name} ${what} outside ${show(scope)}: ${places.length} ${places.length === 1 ? 'place' : 'places'} in ${modules.size} ${modules.size === 1 ? 'module' : 'modules'}`,
      file: field.file,
      line: field.line,
      column: field.column,
      notes,
      metric: places.length,
    });
  }
  return findings.toSorted((a, b) => a.key.localeCompare(b.key));
};

export function qualifiedName(item: Item, items: ReadonlyMap<string, Item>): string {
  const names = [item.name];
  let current = item;
  for (let guard = 0; current.parent !== null && guard < 64; guard++) {
    const parent = items.get(current.parent);
    if (!parent) break;
    names.unshift(parent.name);
    current = parent;
  }
  return names.join('.');
}
