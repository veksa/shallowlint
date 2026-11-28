import { schedule, tick } from './timers';

export const pending: number[] = [];

export function start(): void {
  schedule(0);
}

export function stop(): void {
  pending.length = 0;
  tick();
}
