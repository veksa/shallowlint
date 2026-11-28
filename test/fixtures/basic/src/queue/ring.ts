import type { Item } from './item';

export class Queue {
  items: Item[] = [];
  #size = 0;

  push(item: Item): void {
    this.items.push(item);
    this.#size++;
  }
}
