import { render } from '../ui/screen';
import type { Item } from '../domain/item';

export function load(): Item[] {
  render();
  return [];
}
