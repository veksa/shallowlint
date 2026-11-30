export class Store {
  readonly #rows = new Map<string, number>();

  read(key: string): number | undefined {
    return this.#rows.get(key);
  }

  write(key: string, value: number): void {
    this.#rows.set(key, value);
  }

  compact(): void {
    this.#rows.clear();
  }

  dump(): string {
    return [...this.#rows.keys()].join(',');
  }
}
