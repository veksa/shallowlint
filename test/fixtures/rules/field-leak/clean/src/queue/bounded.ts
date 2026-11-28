import { RunQueue } from './ring';

export class BoundedQueue extends RunQueue {
  shrink(): void {
    this.limit = 5;
  }
}
