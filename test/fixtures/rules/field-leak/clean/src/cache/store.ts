export class Store {
  #entries = new Map<string, string>();

  delete(key: string): void {
    this.#entries.delete(key);
  }
}
