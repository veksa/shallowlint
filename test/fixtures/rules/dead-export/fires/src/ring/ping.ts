import { pong } from './pong';

// Ping and pong use only each other: nothing alive reaches the ring, so it is one thing to delete.
export function ping(count: number): number {
  return count > 0 ? pong(count - 1) : 0;
}
