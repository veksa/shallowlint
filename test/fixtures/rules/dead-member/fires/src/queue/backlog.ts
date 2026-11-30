export class Backlog {
  readonly #items: string[] = [];

  add(item: string): void {
    this.#items.push(item);
  }

  peek(): string | undefined {
    return this.#items[0];
  }
}
