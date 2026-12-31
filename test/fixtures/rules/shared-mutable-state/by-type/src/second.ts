import { cache, clock, either, headers, labels, queue, seen, sizes } from './shared';

export async function second() {
  await queue.add('two');
  cache.set('b', 2);
  clock.set(2);
  return [cache.get('a'), clock.get(), sizes.get('a'), seen.has('a'), labels.joined(), either.get('a'), headers.get('a')];
}
