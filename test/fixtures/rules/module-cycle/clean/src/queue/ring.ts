import { makeItem } from './item';

const seed = makeItem(0);

export class Ring {
  readonly first = seed;
}
