import { schedule, tick } from './timers';

const pending: number[] = [];

export function start(): void {
  schedule(pending, 0, stop);
}

export function stop(): void {
  pending.length = 0;
  tick(pending, start);
}
