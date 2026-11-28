import type { Item } from './queue/item';
import { banner } from './proto/banner';
import { schema } from './schema';

export function describe(state: { items: readonly Item[] }): string {
  return `${banner}${schema}${state.items.length}`;
}
