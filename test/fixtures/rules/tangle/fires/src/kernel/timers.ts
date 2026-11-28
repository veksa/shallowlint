import { pending, start, stop } from '.';

export function schedule(at: number): void {
  pending.push(at);
  if (pending.length > 9) stop();
}

export function tick(): void {
  if (pending.length === 0) start();
}
