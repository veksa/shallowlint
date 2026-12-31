import { cache, clock, either, headers, labels, queue, seen, sizes } from './shared';

export async function first() {
  await queue.add('one');
  cache.set('a', 1);
  clock.set(1);
  sizes.set('a', 1);
  seen.add('a');
  labels.add('a');
  either.set('a', 1);
  headers.set('a', '1');
}
