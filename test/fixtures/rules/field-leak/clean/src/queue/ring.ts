export class RunQueue {
  #items: number[] = [];
  protected limit = 10;
  label = 'run';

  push(item: number): void {
    if (this.#items.length < this.limit) this.#items.push(item);
  }

  get size(): number {
    return this.#items.length;
  }
}

export class Point {
  x = 0;
  y = 0;
}
