import type { Holder } from '../cache/holder';

export function evict(holder: Holder): void {
  holder.store.delete('stale');
  holder.hit();
}
