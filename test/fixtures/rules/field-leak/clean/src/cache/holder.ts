import { Store } from './store';

export class Holder {
  readonly store = new Store();
  #hits = 0;

  hit(): number {
    return ++this.#hits;
  }
}
