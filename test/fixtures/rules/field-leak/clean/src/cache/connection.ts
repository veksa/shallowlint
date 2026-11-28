type Listener = (up: boolean) => void;

export class Connection {
  readonly connect$ = { subscribe: (listener: Listener): void => this.#listeners.push(listener) };
  readonly #listeners: Listener[] = [];

  open(): void {
    for (const listener of this.#listeners) listener(true);
  }
}
